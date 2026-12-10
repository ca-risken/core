package db

import (
	"context"
	"fmt"
	"sort"

	"github.com/ca-risken/core/pkg/findingremediation"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
)

const remediationMethodSQL = "COALESCE(NULLIF(asset_recommend.remediation_type,''),'review')"
const remediationJoinSQL = " LEFT JOIN recommend_finding asset_rf ON asset_rf.finding_id=finding.finding_id AND asset_rf.project_id=finding.project_id LEFT JOIN recommend asset_recommend ON asset_recommend.recommend_id=asset_rf.recommend_id AND asset_recommend.data_source=finding.data_source "

func findingPackageScope(req *finding.ListFindingRequest, org uint32) (string, []any) {
	var cond string
	var args []any
	if org == 0 {
		cond, args = generateProjectFindingQuery(req.ProjectId, req.AlertId, req.FromScore, req.ToScore, req.FindingId, req.DataSource, req.ResourceName, req.Tag, req.Status)
	} else {
		cond, args = generateOrganizationFindingQuery(org, 0, req.FromScore, req.ToScore, req.FindingId, req.DataSource, req.ResourceName, req.Tag, req.Status)
	}
	extra, params := assetConditions(req)
	return cond + extra, append(args, params...)
}
func (c *Client) ListFindingPackages(ctx context.Context, req *finding.ListFindingRequest, org uint32) ([]*finding.FindingPackage, error) {
	cond, args := findingPackageScope(req, org)
	scope := "SELECT DISTINCT finding.finding_id,finding.project_id,finding.data_source FROM finding" + cond
	base := "SELECT finding.finding_id,finding.data_source," + remediationMethodSQL + " AS method FROM (" + scope + ") finding" + remediationJoinSQL
	var rows []struct {
		DataSource, Method string
		FindingCount       uint64
	}
	q := "SELECT data_source,method,COUNT(*) AS finding_count FROM (" + base + ") scoped GROUP BY data_source,method"
	if err := c.Slave.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	byMethod := map[string]*finding.FindingPackage{}
	for _, r := range rows {
		g := byMethod[r.Method]
		if g == nil {
			g = &finding.FindingPackage{PackageKey: findingremediation.MethodKey(r.Method), WorkType: r.Method}
			byMethod[r.Method] = g
		}
		g.FindingCount += r.FindingCount
		g.DataSources = append(g.DataSources, r.DataSource)
	}
	groups := make([]*finding.FindingPackage, 0, len(byMethod))
	for _, g := range byMethod {
		sort.Strings(g.DataSources)
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if (groups[i].WorkType == "review") != (groups[j].WorkType == "review") {
			return groups[j].WorkType == "review"
		}
		if groups[i].FindingCount != groups[j].FindingCount {
			return groups[i].FindingCount > groups[j].FindingCount
		}
		return groups[i].WorkType < groups[j].WorkType
	})
	return groups, nil
}

func packageSortValue(f *model.Finding, sort string) any {
	switch sort {
	case "description":
		return f.Description
	case "data_source":
		return f.DataSource
	case "resource_name":
		return f.ResourceName
	case "score":
		return f.Score
	case "updated_at":
		return f.UpdatedAt
	default:
		return f.FindingID
	}
}
func (c *Client) ListFindingPackageBatch(ctx context.Context, req *finding.ListFindingRequest, org uint32, after *model.Finding, limit int) ([]model.Finding, error) {
	cond, args := findingPackageScope(req, org)
	column := req.Sort
	switch column {
	case "description", "data_source", "resource_name", "score", "updated_at", "finding_id":
	default:
		column = "finding_id"
	}
	expression := "finding." + column
	if column == "description" || column == "resource_name" {
		expression = "COALESCE(" + expression + ",'')"
	}
	direction, op := "ASC", ">"
	if req.Direction == "desc" {
		direction, op = "DESC", "<"
	}
	if after != nil {
		if column == "finding_id" {
			cond += " AND finding.finding_id " + op + " ?"
			args = append(args, after.FindingID)
		} else {
			cond += " AND (" + expression + " " + op + " ? OR (" + expression + " = ? AND finding.finding_id " + op + " ?))"
			v := packageSortValue(after, column)
			args = append(args, v, v, after.FindingID)
		}
	}
	scope := "SELECT DISTINCT finding.finding_id," + expression + " AS page_sort FROM finding" + cond + fmt.Sprintf(" ORDER BY page_sort %s,finding.finding_id %s LIMIT %d", direction, direction, limit)
	q := "SELECT detail.finding_id,detail.data_source,detail.data,detail.description,detail.resource_name,detail.score,detail.updated_at FROM (" + scope + ") page JOIN finding detail ON detail.finding_id=page.finding_id" + fmt.Sprintf(" ORDER BY page.page_sort %s,page.finding_id %s", direction, direction)
	var rows []model.Finding
	err := c.Slave.WithContext(ctx).Raw(q, args...).Scan(&rows).Error
	return rows, err
}
