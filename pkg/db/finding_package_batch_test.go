package db

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/require"
	"regexp"
	"testing"
)

func TestPackageBatchKeyset(t *testing.T) {
	cases := []struct {
		name, sort, direction, condition string
		after                            *model.Finding
	}{
		{"first page", "finding_id", "asc", "LIMIT 100", nil},
		{"next ID", "finding_id", "asc", `finding\.finding_id >`, &model.Finding{FindingID: 100}},
		{"score ties", "score", "desc", `finding\.score < .*finding\.finding_id <`, &model.Finding{FindingID: 100, Score: .9}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, m, err := newMockClient()
			require.NoError(t, err)
			q := `SELECT detail.finding_id,detail.data_source,detail.data,detail.description,detail.resource_name,detail.score,detail.updated_at FROM (`
			m.ExpectQuery(regexp.QuoteMeta(q) + ".*" + c.condition).WillReturnRows(sqlmock.NewRows([]string{"finding_id", "data"}).AddRow(101, `{}`))
			rows, err := client.ListFindingPackageBatch(context.Background(), &finding.ListFindingRequest{ProjectId: 1, AssetProjectId: 1, AssetType: "VM", AssetKey: "key", Sort: c.sort, Direction: c.direction, ToScore: 1}, 0, c.after, 100)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.NoError(t, m.ExpectationsWereMet())
		})
	}
}
