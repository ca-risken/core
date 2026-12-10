package finding

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/ca-risken/core/pkg/findingremediation"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const packageBatchSize = 100
const packageScanTimeout = 30 * time.Second

func (f *FindingService) scanPackageFindings(ctx context.Context, r *finding.ListFindingRequest, org uint32, visit func(model.Finding) error) (err error) {
	ctx, cancel := context.WithTimeout(ctx, packageScanTimeout)
	defer cancel()
	defer func() {
		contextErr := ctx.Err()
		if contextErr == nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
			contextErr = err
		}
		if errors.Is(contextErr, context.DeadlineExceeded) {
			err = status.Error(codes.DeadlineExceeded, "Package aggregation timed out. Narrow the score or tag filters and retry.")
		} else if contextErr != nil {
			err = status.FromContextError(contextErr).Err()
		}
	}()

	var after *model.Finding
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch, err := f.repository.ListFindingPackageBatch(ctx, r, org, after, packageBatchSize)
		if err != nil {
			return err
		}
		for _, row := range batch {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := visit(row); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(batch) < packageBatchSize {
			return nil
		}
		last := batch[len(batch)-1]
		last.Data = ""
		after = &last
	}
}
func (f *FindingService) packageBreakdown(ctx context.Context, r *finding.ListFindingRequest, org uint32) ([]*finding.FindingPackage, error) {
	if _, ok := findingremediation.MethodFromKey(r.PackageKey); !ok {
		return nil, fmt.Errorf("invalid remediation key")
	}
	type aggregate struct {
		group    *finding.FindingPackage
		versions map[[2]string]uint64
		sources  map[string]bool
	}
	groups := map[string]*aggregate{}
	err := f.scanPackageFindings(ctx, r, org, func(row model.Finding) error {
		p := findingremediation.ExtractPackage(row.Data)
		method, _ := findingremediation.MethodFromKey(r.PackageKey)
		key := findingremediation.ScopedPackageKey(p.Key(), method)
		g := groups[key]
		if g == nil {
			g = &aggregate{group: &finding.FindingPackage{PackageKey: key, PackageName: p.Name, PackageType: p.Type, Platform: p.Platform, WorkType: p.WorkType, WorkLocation: p.WorkLocation}, versions: map[[2]string]uint64{}, sources: map[string]bool{}}
			groups[key] = g
		}
		g.group.FindingCount++
		g.versions[[2]string{p.CurrentVersion, p.FixedVersion}]++
		g.sources[row.DataSource] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]*finding.FindingPackage, 0, len(groups))
	for _, g := range groups {
		for v, n := range g.versions {
			g.group.Versions = append(g.group.Versions, &finding.FindingPackageVersion{CurrentVersion: v[0], FixedVersion: v[1], FindingCount: n})
		}
		sort.Slice(g.group.Versions, func(i, j int) bool {
			a, b := g.group.Versions[i], g.group.Versions[j]
			if a.CurrentVersion != b.CurrentVersion {
				return a.CurrentVersion < b.CurrentVersion
			}
			return a.FixedVersion < b.FixedVersion
		})
		for source := range g.sources {
			g.group.DataSources = append(g.group.DataSources, source)
		}
		sort.Strings(g.group.DataSources)
		out = append(out, g.group)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FindingCount != out[j].FindingCount {
			return out[i].FindingCount > out[j].FindingCount
		}
		return out[i].PackageKey < out[j].PackageKey
	})
	return out, nil
}
func (f *FindingService) packageFindingIDs(ctx context.Context, r *finding.ListFindingRequest, org uint32) ([]uint64, int64, error) {
	_, ok := findingremediation.ParseKey(r.PackageKey)
	target, method, scoped := findingremediation.PackageSelection(r.PackageKey)
	if !ok {
		return nil, 0, fmt.Errorf("invalid package key")
	}
	req := proto.Clone(r).(*finding.ListFindingRequest)
	req.PackageKey = ""
	if scoped {
		req.PackageKey = findingremediation.MethodKey(method)
	}
	ids := []uint64{}
	var total int64
	err := f.scanPackageFindings(ctx, req, org, func(row model.Finding) error {
		got, _ := findingremediation.ParseKey(findingremediation.ExtractPackage(row.Data).Key())
		if got != target {
			return nil
		}
		if total >= int64(r.Offset) && int64(len(ids)) < int64(r.Limit) {
			ids = append(ids, row.FindingID)
		}
		total++
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return ids, total, nil
}
