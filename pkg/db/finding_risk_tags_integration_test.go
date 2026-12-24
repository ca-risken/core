package db

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestFindingRiskTagsMySQL(t *testing.T) {
	dsn := os.Getenv("FINDING_RISK_TAG_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated risk tag MySQL fixture not configured")
	}
	require.Contains(t, dsn, "/risk_tags_")
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	for _, q := range []string{
		"DROP TABLE IF EXISTS finding_tag, pend_finding, organization_project, finding, project",
		`CREATE TABLE project(project_id INT UNSIGNED PRIMARY KEY,name VARCHAR(255))`,
		`INSERT INTO project VALUES(1,'neutral'),(2,'neutral'),(3,'neutral')`,
		`CREATE TABLE finding (finding_id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT, description TEXT, provider VARCHAR(32),provider_target VARCHAR(255),data_source VARCHAR(64),data_source_id VARCHAR(255),resource_name VARCHAR(255),project_id INT UNSIGNED, original_score FLOAT,score FLOAT,data JSON,asset_type VARCHAR(255),asset_key VARCHAR(43),asset_name VARCHAR(255),created_at DATETIME DEFAULT CURRENT_TIMESTAMP,updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, UNIQUE KEY source_key(project_id,data_source,data_source_id),INDEX asset_key(project_id,asset_type,asset_key))`,
		`CREATE TABLE finding_tag(finding_tag_id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,finding_id BIGINT UNSIGNED,project_id INT UNSIGNED,tag VARCHAR(64),updated_at DATETIME DEFAULT CURRENT_TIMESTAMP, UNIQUE KEY tag_key(finding_id,tag),INDEX tag_search(project_id,tag))`,
		`CREATE TABLE pend_finding(finding_id BIGINT UNSIGNED PRIMARY KEY,project_id INT UNSIGNED,expired_at DATETIME)`,
		`CREATE TABLE organization_project(organization_id INT UNSIGNED,project_id INT UNSIGNED)`,
		`INSERT INTO organization_project VALUES(7,1),(7,2)`,
	} {
		require.NoError(t, db.Exec(q).Error)
	}
	c := &Client{Master: db, Slave: db, logger: logging.NewLogger()}
	ctx := context.Background()
	mk := func(source, id string, project uint32, key string, score float32, data string) *model.Finding {
		return &model.Finding{ProjectID: project, DataSource: source, DataSourceID: id, ResourceName: "resource-" + id, AssetType: "Resource", AssetKey: key, AssetName: key, Score: score, OriginalScore: score, Data: data}
	}
	both := `{"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true}}}}`
	tags := func(id uint64) []string {
		var got []string
		require.NoError(t, db.Raw("SELECT tag FROM finding_tag WHERE finding_id=? ORDER BY tag", id).Scan(&got).Error)
		return got
	}
	t.Run("single ingestion, idempotence, deletion, and other tags", func(t *testing.T) {
		f := mk("google:scc", "single", 1, "single", .9, both)
		stored, err := c.upsertFinding(ctx, f)
		require.NoError(t, err)
		require.Equal(t, []string{"kev", "public-poc"}, tags(stored.FindingID))
		_, err = c.upsertFinding(ctx, f)
		require.NoError(t, err)
		require.Len(t, tags(stored.FindingID), 2)
		require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) VALUES(?,1,'public-facing'),(?,1,'manual')", stored.FindingID, stored.FindingID).Error)
		f.Data = `{}`
		_, err = c.upsertFinding(ctx, f)
		require.NoError(t, err)
		require.Equal(t, []string{"manual", "public-facing"}, tags(stored.FindingID))
	})
	t.Run("batch ingestion and same source ID last write", func(t *testing.T) {
		require.NoError(t, c.bulkUpsertFinding(ctx, []*model.Finding{mk("google:scc", "batch", 1, "batch", .9, both), mk("code:dependency", "dependency", 1, "batch", .9, both)}))
		var count int64
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM finding_tag WHERE tag IN ('kev','public-poc')").Scan(&count).Error)
		require.Equal(t, int64(4), count)
		require.NoError(t, c.bulkUpsertFinding(ctx, []*model.Finding{mk("google:scc", "batch", 1, "batch", .9, both), mk("google:scc", "batch", 1, "batch", .9, `{}`)}))
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM finding_tag WHERE tag IN ('kev','public-poc')").Scan(&count).Error)
		require.Equal(t, int64(2), count)
	})
	t.Run("tag failure rolls back finding", func(t *testing.T) {
		require.NoError(t, db.Exec("CREATE TRIGGER reject_test_tag BEFORE INSERT ON finding_tag FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test tag failure'").Error)
		err := c.bulkUpsertFinding(ctx, []*model.Finding{mk("google:scc", "rollback", 1, "rollback", .9, both)})
		require.Error(t, err)
		require.NoError(t, db.Exec("DROP TRIGGER reject_test_tag").Error)
		var n int64
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM finding WHERE data_source_id='rollback'").Scan(&n).Error)
		require.Zero(t, n)
	})
	t.Run("automation coexists with other tags and is refreshed", func(t *testing.T) {
		cases := []struct {
			name, utility string
			want          bool
		}{
			{"YES", `,"utility":{"automatable":"YES"}`, true},
			{"NO", `,"utility":{"automatable":"NO"}`, false},
			{"UNKNOWN", `,"utility":{"automatable":"UNKNOWN"}`, false},
			{"missing", "", false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				data := `{"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true}` + tc.utility + `}}}`
				f := mk("google:scc", "single", 1, "single", .9, data)
				require.NoError(t, c.bulkUpsertFinding(ctx, []*model.Finding{f}))
				stored, err := c.GetFindingByDataSource(ctx, 1, "google:scc", "single")
				require.NoError(t, err)
				expected := []string{"kev", "manual", "public-facing", "public-poc"}
				markers := 3
				if tc.want {
					expected = append([]string{"automatable"}, expected...)
					markers = 4
				}
				require.Equal(t, expected, tags(stored.FindingID))
				assets, _, _, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetView: true, AssetKey: "single", ToScore: 1, Limit: 20}, 0)
				require.NoError(t, err)
				require.Len(t, assets, 1)
				require.Len(t, assets[0].RiskInformation, markers)
			})
		}
	})
	t.Run("environment refresh and project fallback", func(t *testing.T) {
		defer db.Exec("UPDATE project SET name='neutral' WHERE project_id=1")
		cases := []struct{ name, resource, project, want string }{
			{"production", "bucket-PROD", "project-dev", "prod"}, {"staging", "bucket-stg", "project-prod", "stg"}, {"development", "bucket-dev", "project-prod", "dev"}, {"test", "bucket-test", "neutral", "test"}, {"project fallback", "bucket", "project-stg", "stg"}, {"word boundary", "product", "neutral", ""}, {"unknown clears", "bucket", "neutral", ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				require.NoError(t, db.Exec("UPDATE project SET name=? WHERE project_id=1", tc.project).Error)
				f := mk("aws:cloudsploit", "env-fixture", 1, "environment", .9, `{}`)
				f.ResourceName = tc.resource
				require.NoError(t, c.bulkUpsertFinding(ctx, []*model.Finding{f}))
				stored, err := c.GetFindingByDataSource(ctx, 1, "aws:cloudsploit", "env-fixture")
				require.NoError(t, err)
				if tc.want == "" {
					require.Empty(t, tags(stored.FindingID))
				} else {
					require.Equal(t, []string{"environment:" + tc.want}, tags(stored.FindingID))
				}
				assets, _, _, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetView: true, AssetKey: "environment", ToScore: 1, Limit: 20}, 0)
				require.NoError(t, err)
				require.Len(t, assets, 1)
				if tc.want == "" {
					require.Empty(t, assets[0].RiskInformation)
				} else {
					require.Len(t, assets[0].RiskInformation, 1)
					require.Equal(t, "environment", assets[0].RiskInformation[0].Kind)
					require.Equal(t, tc.want, assets[0].RiskInformation[0].Detail)
				}
			})
		}
	})
	t.Run("inactive SCC update removes risk tags", func(t *testing.T) {
		cases := []struct{ name, state string }{{"numeric", "2"}, {"string", `"INACTIVE"`}}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				f := mk("google:scc", "inactive-"+tc.name, 1, "inactive", .9, both)
				stored, err := c.upsertFinding(ctx, f)
				require.NoError(t, err)
				require.Equal(t, []string{"kev", "public-poc"}, tags(stored.FindingID))
				f.Data = `{"finding":{"state":` + tc.state + `},"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true}}}}`
				_, err = c.upsertFinding(ctx, f)
				require.NoError(t, err)
				require.Empty(t, tags(stored.FindingID))
			})
		}
	})
	t.Run("scoped page tag presence", func(t *testing.T) {
		require.NoError(t, db.Exec("DELETE FROM finding_tag").Error)
		require.NoError(t, db.Exec("DELETE FROM finding").Error)
		entries := []*model.Finding{mk("google:scc", "a", 1, "shared", .9, both), mk("google:scc", "low", 1, "shared", .2, `{}`), mk("aws:cloudsploit", "aws", 1, "shared", .8, `{}`), mk("google:scc", "p2", 2, "shared", .9, both), mk("google:scc", "outside", 3, "shared", .9, both), mk("google:scc", "unknown-a", 1, "", .9, both), mk("google:scc", "unknown-b", 1, "", .9, `{}`)}
		entries[5].AssetType = "Unknown"
		entries[6].AssetType = "Unknown"
		require.NoError(t, c.bulkUpsertFinding(ctx, entries))
		require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) SELECT finding_id,project_id,'public-facing' FROM finding WHERE data_source_id='low'").Error)
		require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) SELECT finding_id,project_id,'selected' FROM finding WHERE data_source_id IN ('a','low','p2')").Error)
		require.NoError(t, db.Exec("INSERT INTO pend_finding SELECT finding_id,project_id,NULL FROM finding WHERE data_source_id='a'").Error)
		cases := []struct {
			name    string
			org     uint32
			project uint32
			min     float32
			source  []string
			filter  []string
			status  finding.FindingStatus
			typ     string
			limit   int32
			want    map[string]int
		}{
			{name: "score filters public tag", project: 1, min: .8, source: []string{"google:"}, typ: "Resource", want: map[string]int{"shared": 2}},
			{name: "other source excludes SCC", project: 1, min: .8, source: []string{"aws:"}, typ: "Resource", want: map[string]int{"shared": 0}},
			{name: "tag filter and lower score", project: 1, filter: []string{"selected"}, typ: "Resource", want: map[string]int{"shared": 3}},
			{name: "active excludes pending KEV", project: 1, min: .8, typ: "Resource", status: finding.FindingStatus_FINDING_ACTIVE, want: map[string]int{"shared": 0}},
			{name: "organization separates projects", org: 7, min: .8, typ: "Resource", want: map[string]int{"1:shared": 2, "2:shared": 2}},
			{name: "unknown separated by finding ID", project: 1, min: .8, typ: "Unknown", want: map[string]int{"unknown-a": 2, "unknown-b": 0}},
			{name: "page is bounded", org: 7, min: .8, typ: "Resource", limit: 1, want: map[string]int{"1:shared": 2}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				limit := tc.limit
				if limit == 0 {
					limit = 20
				}
				assets, _, _, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{AssetView: true, ProjectId: tc.project, FromScore: tc.min, ToScore: 1, DataSource: tc.source, Tag: tc.filter, Status: tc.status, AssetType: tc.typ, Limit: limit, Sort: "project_id", Direction: "asc"}, tc.org)
				require.NoError(t, err)
				require.Len(t, assets, len(tc.want))
				for _, a := range assets {
					key := a.AssetKey
					if tc.org != 0 {
						if a.ProjectId == 1 {
							key = "1:" + key
						} else {
							key = "2:" + key
						}
					}
					if a.AssetType == "Unknown" {
						var name string
						require.NoError(t, db.Raw("SELECT data_source_id FROM finding WHERE finding_id=?", a.AssetKey).Scan(&name).Error)
						key = name
					}
					want, ok := tc.want[key]
					require.True(t, ok, key)
					require.Len(t, a.RiskInformation, want)
					for _, r := range a.RiskInformation {
						require.Zero(t, r.FindingId)
						require.NotEmpty(t, r.Detail)
					}
				}
			})
		}
		var many []*model.Finding
		for i := 0; i < 250; i++ {
			f := mk("google:scc", "many-"+strconv.Itoa(i), 1, "shared", .9, both)
			many = append(many, f)
		}
		require.NoError(t, c.bulkUpsertFinding(ctx, many))
		assets, _, _, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{AssetView: true, ProjectId: 1, ToScore: 1, AssetType: "Resource", Limit: 20}, 0)
		require.NoError(t, err)
		require.Len(t, assets, 1)
		require.Len(t, assets[0].RiskInformation, 3)
	})
	t.Run("assessment sort priority and filtered paging", func(t *testing.T) {
		require.NoError(t, db.Exec("DELETE FROM finding_tag").Error)
		require.NoError(t, db.Exec("DELETE FROM pend_finding").Error)
		require.NoError(t, db.Exec("DELETE FROM finding").Error)
		for _, tc := range []struct {
			id   string
			tags []string
		}{
			{"a-none", nil}, {"b-public", []string{"public-facing"}},
			{"c-poc", []string{"public-poc"}}, {"d-poc-public", []string{"public-poc", "public-facing"}},
			{"e-kev", []string{"kev"}}, {"f-kev-public", []string{"kev", "public-facing"}},
		} {
			f, err := c.upsertFinding(ctx, mk("google:scc", tc.id, 1, tc.id, .9, `{}`))
			require.NoError(t, err)
			for _, tag := range tc.tags {
				require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) VALUES(?,1,?)", f.FindingID, tag).Error)
			}
		}
		cases := []struct {
			name, direction string
			offset, limit   int32
			want            []string
		}{
			{"descending", "desc", 0, 20, []string{"f-kev-public", "d-poc-public", "b-public", "e-kev", "c-poc", "a-none"}},
			{"ascending", "asc", 0, 20, []string{"a-none", "c-poc", "e-kev", "b-public", "d-poc-public", "f-kev-public"}},
			{"next page", "desc", 2, 2, []string{"b-public", "e-kev"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rows, total, n, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetView: true, ToScore: 1, Limit: tc.limit, Offset: tc.offset, Status: finding.FindingStatus_FINDING_ACTIVE, Sort: "risk_information", Direction: tc.direction}, 0)
				require.NoError(t, err)
				require.EqualValues(t, 6, total)
				require.EqualValues(t, 6, n)
				var keys []string
				for _, a := range rows {
					keys = append(keys, a.AssetKey)
					require.EqualValues(t, 1, a.FindingCount)
				}
				require.Equal(t, tc.want, keys)
			})
		}
		t.Run("assessment uses only filtered findings and deduplicates tag matches", func(t *testing.T) {
			f, err := c.upsertFinding(ctx, mk("google:scc", "e-low-public", 1, "e-kev", .2, `{}`))
			require.NoError(t, err)
			require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) VALUES(?,1,'public-facing'),(?,1,'selected')", f.FindingID, f.FindingID).Error)
			require.NoError(t, db.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) SELECT finding_id,project_id,'selected' FROM finding WHERE data_source_id='e-kev'").Error)
			for _, tc := range []struct {
				name  string
				min   float32
				tags  []string
				want  []string
				count uint64
			}{
				{"score removes public evidence", .5, nil, []string{"f-kev-public", "d-poc-public", "b-public", "e-kev", "c-poc", "a-none"}, 6},
				{"tags do not multiply findings", 0, []string{"kev", "selected"}, []string{"e-kev", "f-kev-public"}, 3},
			} {
				t.Run(tc.name, func(t *testing.T) {
					rows, _, n, err := c.ListFindingAssets(ctx, &finding.ListFindingRequest{ProjectId: 1, AssetView: true, FromScore: tc.min, ToScore: 1, Tag: tc.tags, Sort: "risk_information", Direction: "desc", Limit: 20, Status: finding.FindingStatus_FINDING_ACTIVE}, 0)
					require.NoError(t, err)
					require.Equal(t, tc.count, n)
					var keys []string
					for _, a := range rows {
						keys = append(keys, a.AssetKey)
					}
					require.Equal(t, tc.want, keys)
				})
			}
		})

	})

}
