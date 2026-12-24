package db

import (
	"strings"

	"github.com/ca-risken/core/pkg/findingrisk"
	"github.com/ca-risken/core/pkg/model"
	"gorm.io/gorm"
)

func findingRiskTagScope(data []*model.Finding) (string, []any) {
	type key struct {
		project    uint32
		source, id string
	}
	last := map[key]int{}
	for i, f := range data {
		last[key{f.ProjectID, f.DataSource, f.DataSourceID}] = i
	}
	var rows []string
	var args []any
	for i, f := range data {
		if last[key{f.ProjectID, f.DataSource, f.DataSourceID}] != i {
			continue
		}
		tags, managed := findingrisk.Extract(f.DataSource, f.Data)
		if !managed {
			continue
		}
		rows = append(rows, "SELECT ? AS project_id, ? AS data_source, ? AS data_source_id, ? AS has_kev, ? AS public_poc, ? AS automatable")
		args = append(args, f.ProjectID, f.DataSource, f.DataSourceID, tags.KEV, tags.PublicPOC, tags.Automatable)
	}
	return strings.Join(rows, " UNION ALL "), args
}

func syncFindingRiskTags(tx *gorm.DB, scope string, args []any) error {
	join := " FROM finding f INNER JOIN (" + scope + ") source ON f.project_id=source.project_id AND f.data_source=source.data_source AND f.data_source_id=source.data_source_id"
	remove := "DELETE ft" + join + " INNER JOIN finding_tag ft ON ft.finding_id=f.finding_id AND ft.project_id=f.project_id WHERE (ft.tag='kev' AND source.has_kev=0) OR (ft.tag='public-poc' AND source.public_poc=0) OR (ft.tag='automatable' AND source.automatable=0)"
	if err := tx.Exec(remove, args...).Error; err != nil {
		return err
	}
	insert := "INSERT INTO finding_tag (finding_id, project_id, tag) SELECT f.finding_id, f.project_id, risk.tag" + join + " INNER JOIN (SELECT 'kev' AS tag UNION ALL SELECT 'public-poc' UNION ALL SELECT 'automatable') risk ON (risk.tag='kev' AND source.has_kev=1) OR (risk.tag='public-poc' AND source.public_poc=1) OR (risk.tag='automatable' AND source.automatable=1) WHERE 1=1 ON DUPLICATE KEY UPDATE tag=VALUES(tag)"
	return tx.Exec(insert, args...).Error
}
