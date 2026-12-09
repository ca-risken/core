package db

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestListFindingPackages(t *testing.T) {
	cases := []struct {
		name  string
		org   uint32
		empty bool
	}{{"project", 0, false}, {"organization", 7, false}, {"empty", 0, true}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, m, err := newMockClient()
			require.NoError(t, err)
			rows := sqlmock.NewRows([]string{"data_source", "method", "finding_count"})
			if !c.empty {
				rows.AddRow("aws:access-analyzer", "access_policy", 2).AddRow("aws:cloudsploit", "access_policy", 3).AddRow("google:scc", "review", 1)
			}
			m.ExpectQuery("SELECT data_source,method,COUNT").WillReturnRows(rows)
			groups, err := client.ListFindingPackages(context.Background(), &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "Image", AssetKey: "key", ToScore: 1}, c.org)
			require.NoError(t, err)
			if c.empty {
				require.Empty(t, groups)
			} else {
				require.Len(t, groups, 2)
				require.Equal(t, "access_policy", groups[0].WorkType)
				require.Equal(t, uint64(5), groups[0].FindingCount)
				require.Equal(t, []string{"aws:access-analyzer", "aws:cloudsploit"}, groups[0].DataSources)
			}
			require.NoError(t, m.ExpectationsWereMet())
		})
	}
}
