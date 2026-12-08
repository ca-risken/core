package db

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/ca-risken/core/pkg/model"
	"github.com/stretchr/testify/require"
	"regexp"
	"testing"
)

func TestReportUpdateScopedToProject(t *testing.T) {
	cases := []struct {
		name  string
		found bool
	}{{"owned", true}, {"foreign or missing", false}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			c, m, err := newMockClient()
			require.NoError(t, err)
			m.ExpectExec(regexp.QuoteMeta("UPDATE report SET name = ?, type = ?, status = ?, content = ? WHERE project_id = ? AND report_id = ?")).WithArgs("n", "Markdown", "OK", "body", uint32(1), uint32(2)).WillReturnResult(sqlmock.NewResult(0, 0))
			rows := sqlmock.NewRows([]string{"report_id", "project_id", "name"})
			if tt.found {
				rows.AddRow(2, 1, "n")
			}
			m.ExpectQuery(regexp.QuoteMeta(selectGetReport)).WithArgs(uint32(1), uint32(2)).WillReturnRows(rows)
			_, err = c.PutReport(context.Background(), &model.Report{ReportID: 2, ProjectID: 1, Name: "n", Type: "Markdown", Status: "OK", Content: "body"})
			require.Equal(t, !tt.found, err != nil)
			require.NoError(t, m.ExpectationsWereMet())
		})
	}
}
