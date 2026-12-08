package db

import (
	"context"
	"fmt"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestOrgFindingLimitMySQL(t *testing.T) {
	if os.Getenv("BUGMAP_MYSQL_TEST") != "1" {
		t.Skip("dedicated local fixture required")
	}
	c, err := NewClient(&Config{MasterHost: "db.middleware.svc.cluster.local", SlaveHost: "db.middleware.svc.cluster.local", MasterUser: "root", SlaveUser: "root", Schema: "bugmap_20261209", Port: 3306}, logging.NewLogger())
	require.NoError(t, err)
	for _, table := range []string{"finding_tag", "finding", "organization_project", "pend_finding"} {
		require.NoError(t, c.Master.Exec("DELETE FROM "+table).Error)
	}
	require.NoError(t, c.Master.Exec("INSERT INTO organization_project (organization_id,project_id) VALUES(7,1)").Error)
	for i := 1; i <= 201; i++ {
		require.NoError(t, c.Master.Exec("INSERT INTO finding(finding_id,project_id,data_source,data_source_id,resource_name,original_score,score) VALUES(?,1,'fixture',?,'resource',0.9,0.9)", i, fmt.Sprint(i)).Error)
	}
	require.NoError(t, c.Master.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) VALUES(1,1,'test')").Error)
	cases := []struct {
		name  string
		limit int32
		count int
	}{{"normal", 200, 200}, {"default", 0, 200}, {"oversized direct DB call", 2147483647, 200}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			result, err := c.ListFindingForOrg(context.Background(), &finding.ListFindingForOrgRequest{OrganizationId: 7, FromScore: 0, ToScore: 1, Sort: "finding_id", Direction: "asc", Limit: tt.limit})
			require.NoError(t, err)
			require.Len(t, *result, tt.count)
			require.Len(t, (*result)[0].Tags, 1)
			require.Equal(t, "test", (*result)[0].Tags[0].Tag)
		})
	}
}
