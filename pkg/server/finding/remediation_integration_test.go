package finding

import (
	"context"
	"fmt"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/pkg/db"
	"github.com/ca-risken/core/pkg/findingremediation"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestRemediationIngestionAndSearchMySQL(t *testing.T) {
	schema := os.Getenv("REMEDIATION_TEST_SCHEMA")
	if schema == "" {
		t.Skip("dedicated schema not configured")
	}
	repo, err := db.NewClient(&db.Config{MasterHost: "db.middleware.svc.cluster.local", SlaveHost: "db.middleware.svc.cluster.local", MasterUser: "root", SlaveUser: "root", Schema: schema + "_server", Port: 3306}, logging.NewLogger())
	require.NoError(t, err)
	svc := &FindingService{repository: repo, logger: logging.NewLogger()}
	ctx := context.Background()
	require.NoError(t, repo.Master.Exec("INSERT IGNORE INTO organization_project(organization_id,project_id) VALUES(7,1),(8,2)").Error)
	for start := 0; start < 205; start += 50 {
		req := &finding.PutFindingBatchRequest{ProjectId: 1}
		for i := start; i < min(start+50, 205); i++ {
			raw := fmt.Sprintf(`{"asset":{"type":"google.compute.Instance","full_name":"//compute.googleapis.com/projects/test/zones/z/instances/remediation"},"finding":{"files":[{"path":"/app/lib/a"}],"vulnerability":{"offending_package":{"package_name":"example","package_type":"NPM","package_version":"%d"},"fixed_package":{"package_version":"2"}}}}`, i%2)
			req.Finding = append(req.Finding, &finding.FindingBatchForUpsert{Finding: &finding.FindingForUpsert{ProjectId: 1, DataSource: "google:scc", DataSourceId: fmt.Sprintf("remediation-integration-%d", i), ResourceName: "remediation-integration", Description: "fixture", OriginalScore: .9, OriginalMaxScore: 1, Data: raw}, Recommend: &finding.RecommendForBatch{Type: fmt.Sprintf("remediation-integration-%d", i), Risk: "SOFTWARE_VULNERABILITY", Recommendation: "upgrade"}, Tag: []*finding.FindingTagForBatch{{Tag: "remediation-integration"}, {Tag: "remediation-second"}}})
		}
		_, err = svc.PutFindingBatch(ctx, req)
		require.NoError(t, err)
	}
	var first struct {
		AssetKey  string
		FindingID uint64
	}
	require.NoError(t, repo.Master.Raw("SELECT asset_key,finding_id FROM finding WHERE data_source_id='remediation-integration-0'").Scan(&first).Error)
	for _, c := range []struct {
		name string
		org  uint32
		tags []string
		from float32
		want uint64
	}{{"project", 0, nil, 0, 205}, {"organization", 7, nil, 0, 205}, {"outside org", 8, nil, 0, 0}, {"duplicate tags", 0, []string{"remediation-integration", "remediation-second"}, 0, 205}, {"score filtered", 0, nil, .95, 0}} {
		t.Run(c.name, func(t *testing.T) {
			r := &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "VM", AssetKey: first.AssetKey, Limit: 20, Sort: "finding_id", Direction: "asc", ToScore: 1, FromScore: c.from, Tag: c.tags, ResourceName: []string{"remediation-integration"}}
			groups, _, total, err := svc.listFindingPackages(ctx, r, c.org)
			require.NoError(t, err)
			require.Equal(t, c.want, total)
			if c.want == 0 {
				require.Empty(t, groups)
				return
			}
			require.Len(t, groups, 1)
			require.Equal(t, "app_dependency_update", groups[0].WorkType)
			r.PackageKey = groups[0].PackageKey
			inner, _, count, err := svc.listFindingPackages(ctx, r, c.org)
			require.NoError(t, err)
			require.Equal(t, uint64(205), count)
			require.Len(t, inner, 1)
			require.Equal(t, "example", inner[0].PackageName)
			require.Len(t, inner[0].Versions, 2)
			r.PackageView = false
			r.PackageKey = inner[0].PackageKey
			r.Offset = 200
			ids, countAll, err := svc.packageFindingIDs(ctx, r, c.org)
			require.NoError(t, err)
			require.Equal(t, int64(205), countAll)
			require.Len(t, ids, 5)
			if c.org == 7 {
				result, err := svc.ListFindingForOrg(ctx, &finding.ListFindingForOrgRequest{OrganizationId: 7, AssetProjectId: 1, AssetType: "VM", AssetKey: first.AssetKey, PackageKey: r.PackageKey, Offset: 200, Limit: 20, Sort: "finding_id", Direction: "asc", Tag: c.tags, ToScore: 1, ResourceName: []string{"remediation-integration"}})
				require.NoError(t, err)
				require.Len(t, result.Findings, 5)
				require.Equal(t, uint32(205), result.Total)
			}

		})
	}
	require.NoError(t, repo.Master.Exec("UPDATE recommend r JOIN recommend_finding rf USING(recommend_id) SET r.remediation_type='review' WHERE rf.finding_id=?", first.FindingID).Error)
	t.Run("unassessed recommendation retains package details", func(t *testing.T) {
		req := &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "VM", AssetKey: first.AssetKey, PackageKey: findingremediation.MethodKey("review"), Limit: 20, Sort: "finding_id", Direction: "asc", ToScore: 1, ResourceName: []string{"remediation-integration"}}
		inner, _, count, err := svc.listFindingPackages(ctx, req, 0)
		require.NoError(t, err)
		require.Equal(t, uint64(1), count)
		require.Len(t, inner, 1)
		req.PackageKey = inner[0].PackageKey
		ids, total, err := svc.packageFindingIDs(ctx, req, 0)
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Equal(t, []uint64{first.FindingID}, ids)
	})
	t.Run("nullable sort and legacy package key", func(t *testing.T) {
		require.NoError(t, repo.Master.Exec("UPDATE finding SET description=NULL WHERE resource_name='remediation-integration'").Error)
		req := &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "VM", AssetKey: first.AssetKey, PackageKey: `["NPM","example","","app:/app"]`, Limit: 20, Offset: 200, Sort: "description", Direction: "asc", ToScore: 1, ResourceName: []string{"remediation-integration"}}
		ids, total, err := svc.packageFindingIDs(ctx, req, 0)
		require.NoError(t, err)
		require.Equal(t, int64(205), total)
		require.Len(t, ids, 5)
		req.Sort = "score"
		req.Direction = "desc"
		ids, total, err = svc.packageFindingIDs(ctx, req, 0)
		require.NoError(t, err)
		require.Equal(t, int64(205), total)
		require.Len(t, ids, 5)
	})
	_, err = svc.PutRecommend(ctx, &finding.PutRecommendRequest{ProjectId: 1, FindingId: first.FindingID, DataSource: "google:scc", Type: "remediation-integration-new-type", Risk: "SOFTWARE_VULNERABILITY", Recommendation: "upgrade"})
	require.NoError(t, err)
	var method string
	require.NoError(t, repo.Master.Raw("SELECT r.remediation_type FROM recommend r JOIN recommend_finding rf USING(recommend_id) WHERE rf.finding_id=?", first.FindingID).Scan(&method).Error)
	require.Equal(t, "app_dependency_update", method)
}
