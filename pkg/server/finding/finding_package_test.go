package finding

import (
	"context"
	"github.com/ca-risken/core/pkg/db/mocks"
	"github.com/ca-risken/core/pkg/findingremediation"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestListFindingPackagesPagination(t *testing.T) {
	cases := []struct {
		name          string
		offset, limit int32
		want          int
	}{{"first", 0, 1, 1}, {"next", 1, 1, 1}, {"outside", 5, 1, 0}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := mocks.NewFindingRepository(t)
			repo.On("ListFindingPackages", mock.Anything, mock.Anything, uint32(0)).Return([]*finding.FindingPackage{{WorkType: "access_policy", FindingCount: 5}, {WorkType: "review", FindingCount: 1}}, nil).Once()
			svc := &FindingService{repository: repo}
			g, total, count, err := svc.listFindingPackages(context.Background(), &finding.ListFindingRequest{Offset: c.offset, Limit: c.limit}, 0)
			require.NoError(t, err)
			require.Len(t, g, c.want)
			require.Equal(t, uint32(2), total)
			require.Equal(t, uint64(6), count)
		})
	}
}
func TestPackageBreakdownBatches(t *testing.T) {
	cases := []struct {
		name string
		n    int
		org  uint32
	}{{"boundary", 100, 0}, {"multiple batches", 205, 7}, {"empty", 0, 7}}
	raw := `{"finding":{"files":[{"path":"/app/a"}],"vulnerability":{"offending_package":{"package_name":"next","package_type":"NPM","package_version":"1"},"fixed_package":{"package_version":"2"}}}}`
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := mocks.NewFindingRepository(t)
			for start := 0; start <= c.n; start += packageBatchSize {
				rows := []model.Finding{}
				for i := start; i < min(start+packageBatchSize, c.n); i++ {
					rows = append(rows, model.Finding{FindingID: uint64(i + 1), DataSource: "google:scc", Data: raw})
				}
				repo.On("ListFindingPackageBatch", mock.Anything, mock.Anything, c.org, mock.MatchedBy(func(after *model.Finding) bool {
					if start == 0 {
						return after == nil
					}
					return after != nil && after.FindingID == uint64(start) && after.Data == ""
				}), packageBatchSize).Return(rows, nil).Once()
				if len(rows) < packageBatchSize {
					break
				}
			}
			svc := &FindingService{repository: repo}
			groups, err := svc.packageBreakdown(context.Background(), &finding.ListFindingRequest{PackageKey: findingremediation.MethodKey("app_dependency_update")}, c.org)
			require.NoError(t, err)
			if c.n == 0 {
				require.Empty(t, groups)
			} else {
				require.Len(t, groups, 1)
				require.Equal(t, uint64(c.n), groups[0].FindingCount)
				require.Equal(t, "next", groups[0].PackageName)
				require.Equal(t, "2", groups[0].Versions[0].FixedVersion)
			}
		})
	}
}
