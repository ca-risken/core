package db

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/ca-risken/core/pkg/findingremediation"
	"os"
	"testing"

	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
)

func TestFindingPackagesMySQL(t *testing.T) {
	if os.Getenv("REMEDIATION_TEST_SCHEMA") == "" {
		t.Skip("dedicated MySQL fixture not configured")
	}
	client, err := NewClient(&Config{MasterHost: "db.middleware.svc.cluster.local", SlaveHost: "db.middleware.svc.cluster.local", MasterUser: "root", SlaveUser: "root", Schema: os.Getenv("REMEDIATION_TEST_SCHEMA") + "_db", Port: 3306}, logging.NewLogger())
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, client.Master.Exec("INSERT IGNORE INTO organization_project(organization_id,project_id) VALUES(7,1),(8,2)").Error)
	sum := sha256.Sum256([]byte("package-integration"))
	key := base64.RawURLEncoding.EncodeToString(sum[:])
	type pkg struct {
		PackageName    string `json:"package_name"`
		PackageType    string `json:"package_type"`
		PackageVersion string `json:"package_version"`
		CPE            string `json:"cpe_uri"`
	}
	records := []struct{ typ, name, platform, current, fixed, raw string }{
		{"NPM", "next", "alpine", "1", "3", ""}, {"NPM", "next", "debian", "2", "4", ""},
		{"OS", "next", "alpine", "1", "", ""}, {"OS", "next", "debian", "1", "2", ""},
		{raw: `{}`}, {raw: `"invalid json"`},
	}
	cleanup := func() {
		client.Master.Exec("DELETE FROM finding_tag WHERE finding_id BETWEEN 90001 AND 90006")
		client.Master.Exec("DELETE FROM pend_finding WHERE finding_id BETWEEN 90001 AND 90006")
		client.Master.Exec("DELETE FROM recommend_finding WHERE finding_id BETWEEN 90001 AND 90006")
		client.Master.Exec("DELETE FROM recommend WHERE recommend_id BETWEEN 90001 AND 90006")
		client.Master.Exec("DELETE FROM finding WHERE finding_id BETWEEN 90001 AND 90006")
	}
	cleanup()
	defer cleanup()
	for i, r := range records {
		raw := r.raw
		if raw == "" {
			data, err := json.Marshal(map[string]any{"finding": map[string]any{"vulnerability": map[string]any{"offending_package": pkg{r.name, r.typ, r.current, r.platform}, "fixed_package": pkg{r.name, r.typ, r.fixed, r.platform}}}})
			require.NoError(t, err)
			raw = string(data)
		}
		require.NoError(t, client.BulkUpsertFinding(ctx, []*model.Finding{{FindingID: uint64(90001 + i), ProjectID: 1, DataSource: "google:scc", DataSourceID: string(rune('a' + i)), ResourceName: "fixture", Score: 0.9, Data: raw, AssetType: "Image", AssetKey: key, AssetName: "fixture"}}))
		rec, err := client.UpsertRecommend(ctx, &model.Recommend{RecommendID: uint32(90001 + i), DataSource: "google:scc", Type: "package-fixture-" + string(rune('a'+i)), RemediationType: findingremediation.Classify("google:scc", "", "", raw)})
		require.NoError(t, err)
		_, err = client.UpsertRecommendFinding(ctx, &model.RecommendFinding{FindingID: uint64(90001 + i), RecommendID: rec.RecommendID, ProjectID: 1})
		require.NoError(t, err)
	}

	require.NoError(t, client.Master.Exec("INSERT INTO finding_tag(finding_tag_id,finding_id,project_id,tag) VALUES(90001,90001,1,'package-a'),(90002,90001,1,'package-b')").Error)
	require.NoError(t, client.Master.Exec("INSERT INTO pend_finding(finding_id,project_id) VALUES(90002,1)").Error)
	for _, filter := range []struct {
		name   string
		tags   []string
		status finding.FindingStatus
		from   float32
		want   uint64
	}{
		{name: "duplicate tag matches", tags: []string{"package-a", "package-b"}, want: 1},
		{name: "active", status: finding.FindingStatus_FINDING_ACTIVE, want: 5},
		{name: "pending", status: finding.FindingStatus_FINDING_PENDING, want: 1},
		{name: "score", from: 0.95, want: 0},
	} {
		t.Run(filter.name, func(t *testing.T) {
			groups, err := client.ListFindingPackages(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "Image", AssetKey: key, ToScore: 1, FromScore: filter.from, Tag: filter.tags, Status: filter.status}, 0)
			require.NoError(t, err)
			var count uint64
			for _, g := range groups {
				count += g.FindingCount
			}
			require.Equal(t, filter.want, count)
		})
	}
	cases := []struct {
		name    string
		org     uint32
		project uint32
		groups  int
		count   uint64
	}{
		{"project", 0, 1, 3, 6}, {"organization", 7, 1, 3, 6}, {"other project", 0, 2, 0, 0}, {"outside organization", 8, 1, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := &finding.ListFindingRequest{ProjectId: c.project, AssetProjectId: c.project, AssetType: "Image", AssetKey: key, ToScore: 1, Limit: 20, Sort: "finding_id", Direction: "asc"}
			groups, err := client.ListFindingPackages(ctx, req, c.org)
			require.NoError(t, err)
			require.Len(t, groups, c.groups)
			var count uint64
			for _, g := range groups {
				count += g.FindingCount
				req.PackageKey = g.PackageKey
				if c.org == 0 {
					items, err := client.ListFinding(ctx, req)
					require.NoError(t, err)
					require.Len(t, *items, int(g.FindingCount))
				} else {
					items, err := client.ListFindingForOrg(ctx, &finding.ListFindingForOrgRequest{OrganizationId: c.org, AssetProjectId: c.project, AssetType: "Image", AssetKey: key, PackageKey: g.PackageKey, ToScore: 1, Limit: 20, Sort: "finding_id", Direction: "asc"})
					require.NoError(t, err)
					require.Len(t, *items, int(g.FindingCount))
				}
			}
			require.Equal(t, c.count, count)
		})
	}
}

func TestRemediationJoinIntegrityMySQL(t *testing.T) {
	schema := os.Getenv("REMEDIATION_TEST_SCHEMA")
	if schema == "" {
		t.Skip("dedicated schema not configured")
	}
	client, err := NewClient(&Config{MasterHost: "db.middleware.svc.cluster.local", SlaveHost: "db.middleware.svc.cluster.local", MasterUser: "root", SlaveUser: "root", Schema: schema + "_db", Port: 3306}, logging.NewLogger())
	require.NoError(t, err)
	ctx := context.Background()
	key := "remediation-integrity"
	clean := func() {
		for _, table := range []string{"finding_tag", "pend_finding", "recommend_finding", "finding"} {
			require.NoError(t, client.Master.Exec("DELETE FROM "+table+" WHERE finding_id BETWEEN 90101 AND 90106").Error)
		}
		require.NoError(t, client.Master.Exec("DELETE FROM recommend WHERE recommend_id BETWEEN 90101 AND 90106").Error)
	}
	clean()
	defer clean()
	for i, source := range []string{"aws:access-analyzer", "aws:cloudsploit", "google:scc", "google:scc", "google:scc", "google:scc"} {
		id := uint64(90101 + i)
		require.NoError(t, client.BulkUpsertFinding(ctx, []*model.Finding{{FindingID: id, ProjectID: 1, DataSource: source, DataSourceID: "integrity-" + string(rune('a'+i)), AssetType: "Resource", AssetKey: key, ResourceName: "fixture", Score: .9, Data: `{}`}}))
		if i == 4 {
			continue
		}
		recSource, project, method := source, uint32(1), "access_policy"
		if i == 2 {
			recSource = "aws:access-analyzer"
		}
		if i == 3 {
			project = 2
		}
		if i == 5 {
			method = ""
		}
		require.NoError(t, client.Master.Exec("INSERT INTO recommend(recommend_id,data_source,type,remediation_type) VALUES(?,?,?,?)", id, recSource, "integrity-"+string(rune('a'+i)), method).Error)
		require.NoError(t, client.Master.Exec("INSERT INTO recommend_finding(finding_id,recommend_id,project_id) VALUES(?,?,?)", id, id, project).Error)
	}
	require.NoError(t, client.Master.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) VALUES(90101,1,'integrity-a'),(90101,1,'integrity-b')").Error)
	require.NoError(t, client.Master.Exec("INSERT INTO pend_finding(finding_id,project_id) VALUES(90102,1)").Error)
	cases := []struct {
		name           string
		tags           []string
		status         finding.FindingStatus
		policy, review uint64
	}{{"cross source and invalid relations", nil, 0, 2, 4}, {"duplicate tags", []string{"integrity-a", "integrity-b"}, 0, 1, 0}, {"pending", nil, finding.FindingStatus_FINDING_PENDING, 1, 0}, {"active", nil, finding.FindingStatus_FINDING_ACTIVE, 1, 4}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			groups, err := client.ListFindingPackages(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "Resource", AssetKey: key, ToScore: 1, Tag: c.tags, Status: c.status}, 0)
			require.NoError(t, err)
			counts := map[string]uint64{}
			for _, g := range groups {
				counts[g.WorkType] = g.FindingCount
				if c.name == "cross source and invalid relations" && g.WorkType == "access_policy" {
					require.Equal(t, []string{"aws:access-analyzer", "aws:cloudsploit"}, g.DataSources)
				}
			}
			require.Equal(t, c.policy, counts["access_policy"])
			require.Equal(t, c.review, counts["review"])
		})
	}
}
