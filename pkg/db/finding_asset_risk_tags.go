package db

import (
	"context"
	"strings"

	"github.com/ca-risken/core/proto/finding"
)

func (c *Client) loadAssetRiskTags(ctx context.Context, req *finding.ListFindingRequest, orgID uint32, assets []*finding.FindingAsset) error {
	if len(assets) == 0 {
		return nil
	}
	var cond string
	var scopeArgs []any
	if orgID == 0 {
		cond, scopeArgs = generateProjectFindingQuery(req.ProjectId, req.AlertId, req.FromScore, req.ToScore, req.FindingId, req.DataSource, req.ResourceName, req.Tag, req.Status)
	} else {
		cond, scopeArgs = generateOrganizationFindingQuery(orgID, 0, req.FromScore, req.ToScore, req.FindingId, req.DataSource, req.ResourceName, req.Tag, req.Status)
	}
	cond = strings.ReplaceAll(cond, "join pend_finding pf using(finding_id)", "join pend_finding pf ON pf.finding_id=finding.finding_id AND pf.project_id=finding.project_id")
	cond = strings.ReplaceAll(cond, "join finding_tag ft using(finding_id)", "join finding_tag ft ON ft.finding_id=finding.finding_id AND ft.project_id=finding.project_id")
	extra, extraArgs := assetConditions(req)
	cond += extra
	scopeArgs = append(scopeArgs, extraArgs...)
	var page []string
	var args []any
	for i, a := range assets {
		page = append(page, "SELECT ? AS asset_index, ? AS project_id, ? AS asset_type, ? AS asset_key")
		args = append(args, i, a.ProjectId, a.AssetType, a.AssetKey)
	}
	args = append(args, scopeArgs...)
	identity := "((page.asset_type='Unknown' AND finding.finding_id=CAST(page.asset_key AS UNSIGNED)) OR (page.asset_type<>'Unknown' AND finding.asset_type=page.asset_type AND finding.asset_key=page.asset_key))"
	query := "SELECT page.asset_index, risk_tag.tag FROM finding INNER JOIN (" + strings.Join(page, " UNION ALL ") + ") page ON finding.project_id=page.project_id AND " + identity + " INNER JOIN finding_tag risk_tag ON risk_tag.finding_id=finding.finding_id AND risk_tag.project_id=finding.project_id AND risk_tag.tag IN ('public-facing','kev','public-poc','automatable','environment:prod','environment:stg','environment:dev','environment:test')" + cond + " GROUP BY page.asset_index, risk_tag.tag"
	var rows []struct {
		AssetIndex int
		Tag        string
	}
	if err := c.Slave.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		kind, detail := "exploit", "PUBLIC_POC"
		switch row.Tag {
		case "public-facing":
			kind, detail = "internet", "public-facing"
		case "environment:prod", "environment:stg", "environment:dev", "environment:test":
			kind, detail = "environment", strings.TrimPrefix(row.Tag, "environment:")
		case "automatable":
			kind, detail = "automatable", "automatable"
		case "kev":
			detail = "KEV"
		}
		assets[row.AssetIndex].RiskInformation = append(assets[row.AssetIndex].RiskInformation, &finding.FindingAssetRisk{Kind: kind, Detail: detail})
	}
	return nil
}
