package finding

import (
	"context"
	"github.com/ca-risken/core/pkg/findingremediation"

	"github.com/ca-risken/core/proto/finding"
)

func orgAssetRequest(r *finding.ListFindingForOrgRequest) *finding.ListFindingRequest {
	return &finding.ListFindingRequest{DataSource: r.DataSource, ResourceName: r.ResourceName, FromScore: r.FromScore, ToScore: r.ToScore, Tag: r.Tag, Sort: r.Sort, Direction: r.Direction, Offset: r.Offset, Limit: r.Limit, Status: r.Status, FindingId: r.FindingId, AssetView: r.AssetView, AssetType: r.AssetType, AssetKey: r.AssetKey, AssetProjectId: r.AssetProjectId, PackageView: r.PackageView, PackageKey: r.PackageKey, AssetName: r.AssetName}
}
func (f *FindingService) listFindingAssetView(ctx context.Context, r *finding.ListFindingRequest) (*finding.ListFindingResponse, error) {
	if r.PackageView {
		packages, total, count, err := f.listFindingPackages(ctx, r, 0)
		return &finding.ListFindingResponse{Packages: packages, Total: total, Count: uint32(len(packages)), TotalFindingCount: count}, err
	}
	if r.PackageKey != "" {
		if _, method := findingremediation.MethodFromKey(r.PackageKey); !method {
			ids, total, err := f.packageFindingIDs(ctx, r, 0)
			return &finding.ListFindingResponse{FindingId: ids, Total: convertToUint32(total), Count: uint32(len(ids))}, err
		}
	}
	assets, total, totalFindings, err := f.repository.ListFindingAssets(ctx, r, 0)
	if err != nil {
		return nil, err
	}
	if r.AssetView {
		return &finding.ListFindingResponse{Assets: assets, Count: uint32(len(assets)), Total: convertToUint32(total), TotalFindingCount: totalFindings}, nil
	}
	list, err := f.repository.ListFinding(ctx, r)
	if err != nil {
		return nil, err
	}
	ids := []uint64{}
	for _, d := range *list {
		ids = append(ids, d.FindingID)
	}
	return &finding.ListFindingResponse{FindingId: ids, Count: uint32(len(ids)), Total: convertToUint32(total)}, nil
}

func (f *FindingService) listFindingPackages(ctx context.Context, r *finding.ListFindingRequest, orgID uint32) ([]*finding.FindingPackage, uint32, uint64, error) {
	var groups []*finding.FindingPackage
	var err error
	if r.PackageKey == "" {
		groups, err = f.repository.ListFindingPackages(ctx, r, orgID)
	} else {
		groups, err = f.packageBreakdown(ctx, r, orgID)
	}
	if err != nil {
		return nil, 0, 0, err
	}
	var count uint64
	for _, g := range groups {
		count += g.FindingCount
	}
	total := len(groups)
	start := min(int(r.Offset), total)
	end := min(start+int(r.Limit), total)
	return groups[start:end], uint32(total), count, nil
}
