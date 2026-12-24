package db

import (
	"github.com/ca-risken/core/pkg/findingrisk"
	"github.com/ca-risken/core/pkg/model"
	"gorm.io/gorm"
	"strings"
)

func syncFindingEnvironmentTags(tx *gorm.DB, data []*model.Finding) error {
	type key struct {
		project    uint32
		source, id string
	}
	latest := map[key]*model.Finding{}
	for _, f := range data {
		if f.AssetType != "" {
			latest[key{f.ProjectID, f.DataSource, f.DataSourceID}] = f
		}
	}
	if len(latest) == 0 {
		return nil
	}
	ids := map[uint32]bool{}
	for _, f := range latest {
		if findingrisk.Environment(f.ResourceName, "") == "" {
			ids[f.ProjectID] = true
		}
	}
	projects := map[uint32]string{}
	if len(ids) > 0 {
		var list []uint32
		for id := range ids {
			list = append(list, id)
		}
		var rows []struct {
			ProjectID uint32
			Name      string
		}
		if err := tx.Raw("SELECT project_id,name FROM project WHERE project_id IN (?)", list).Scan(&rows).Error; err != nil {
			return err
		}
		for _, p := range rows {
			projects[p.ProjectID] = p.Name
		}
	}
	var rows []string
	var args []any
	for _, f := range latest {
		rows = append(rows, "SELECT ? AS project_id, ? AS data_source, ? AS data_source_id, ? AS environment")
		args = append(args, f.ProjectID, f.DataSource, f.DataSourceID, findingrisk.Environment(f.ResourceName, projects[f.ProjectID]))
	}
	join := " FROM finding f INNER JOIN (" + strings.Join(rows, " UNION ALL ") + ") source ON f.project_id=source.project_id AND f.data_source=source.data_source AND f.data_source_id=source.data_source_id"
	if err := tx.Exec("DELETE ft"+join+" INNER JOIN finding_tag ft ON ft.finding_id=f.finding_id AND ft.project_id=f.project_id WHERE ft.tag IN ('environment:prod','environment:stg','environment:dev','environment:test') AND ft.tag<>CONCAT('environment:',source.environment)", args...).Error; err != nil {
		return err
	}
	return tx.Exec("INSERT INTO finding_tag(finding_id,project_id,tag) SELECT f.finding_id,f.project_id,CONCAT('environment:',source.environment)"+join+" WHERE source.environment<>'' ON DUPLICATE KEY UPDATE tag=VALUES(tag)", args...).Error
}
