package db

import (
	"context"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/pkg/model"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestReportTenantBoundaryMySQL(t *testing.T) {
	if os.Getenv("BUGMAP_MYSQL_TEST") != "1" {
		t.Skip("dedicated local fixture required")
	}
	c, err := NewClient(&Config{MasterHost: "db.middleware.svc.cluster.local", SlaveHost: "db.middleware.svc.cluster.local", MasterUser: "root", SlaveUser: "root", Schema: "bugmap_20261209", Port: 3306}, logging.NewLogger())
	require.NoError(t, err)
	require.NoError(t, c.Master.Exec("DELETE FROM report").Error)
	owner, err := c.PutReport(context.Background(), &model.Report{ProjectID: 2, Name: "fixture", Type: "Markdown", Status: "OK", Content: "original"})
	require.NoError(t, err)
	cases := []struct {
		name    string
		project uint32
		denied  bool
	}{{"foreign", 1, true}, {"owner", 2, false}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := c.PutReport(context.Background(), &model.Report{ReportID: owner.ReportID, ProjectID: tt.project, Name: "fixture", Type: "Markdown", Status: "OK", Content: "changed"})
			require.Equal(t, tt.denied, err != nil)
			saved, err := c.GetReport(context.Background(), 2, owner.ReportID)
			require.NoError(t, err)
			if tt.denied {
				require.Equal(t, "original", saved.Content)
			} else {
				require.Equal(t, "changed", saved.Content)
			}
		})
	}
}
