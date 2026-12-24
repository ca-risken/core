package db

import (
	"context"
	"strings"

	"github.com/ca-risken/core/pkg/findingrisk"
	"github.com/ca-risken/core/pkg/model"
	"gorm.io/gorm"
)

var managedFindingTags = []string{"kev", "public-poc", "automatable", "environment:prod", "environment:stg", "environment:dev", "environment:test"}

// needsFindingTagSync limits synchronization to supported risk payloads and assets.
func needsFindingTagSync(data []*model.Finding) bool {
	for _, f := range data {
		if f.AssetType != "" {
			return true
		}
		if _, managed := findingrisk.Extract(f.DataSource, f.Data); managed {
			return true
		}
	}
	return false
}

// syncFindingManagedTags derives tags from the incoming payload and reuses common tag writes
// in the Finding transaction. Only managed, changed tags are added or removed.
func (c *Client) syncFindingManagedTags(ctx context.Context, tx *gorm.DB, data []*model.Finding) error {
	type key struct {
		project    uint32
		source, id string
	}
	last := map[key]int{}
	for i, f := range data {
		last[key{f.ProjectID, f.DataSource, f.DataSourceID}] = i
	}
	type entry struct {
		finding         *model.Finding
		wanted, managed map[string]bool
		stored          map[string]uint64
		id              uint64
	}
	var entries []entry
	projectIDs := map[uint32]bool{}
	for i, f := range data {
		if last[key{f.ProjectID, f.DataSource, f.DataSourceID}] != i {
			continue
		}
		tags, riskManaged := findingrisk.Extract(f.DataSource, f.Data)
		if !riskManaged && f.AssetType == "" {
			continue
		}
		e := entry{finding: f, wanted: map[string]bool{}, managed: map[string]bool{}, stored: map[string]uint64{}}
		if riskManaged {
			e.managed["kev"], e.managed["public-poc"], e.managed["automatable"] = true, true, true
			e.wanted["kev"], e.wanted["public-poc"], e.wanted["automatable"] = tags.KEV, tags.PublicPOC, tags.Automatable
		}
		if f.AssetType != "" && findingrisk.Environment(f.ResourceName, "") == "" {
			projectIDs[f.ProjectID] = true
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil
	}
	projects := map[uint32]string{}
	if len(projectIDs) > 0 {
		var ids []uint32
		for id := range projectIDs {
			ids = append(ids, id)
		}
		var rows []struct {
			ProjectID uint32
			Name      string
		}
		if err := tx.Raw("SELECT project_id,name FROM project WHERE project_id IN (?)", ids).Scan(&rows).Error; err != nil {
			return err
		}
		for _, p := range rows {
			projects[p.ProjectID] = p.Name
		}
	}
	var scope []string
	var args []any
	for i := range entries {
		e := &entries[i]
		f := e.finding
		if f.AssetType != "" {
			for _, tag := range managedFindingTags[3:] {
				e.managed[tag] = true
			}
			if env := findingrisk.Environment(f.ResourceName, projects[f.ProjectID]); env != "" {
				e.wanted["environment:"+env] = true
			}
		}
		scope = append(scope, "SELECT ? AS item_index, ? AS project_id, ? AS data_source, ? AS data_source_id")
		args = append(args, i, f.ProjectID, f.DataSource, f.DataSourceID)
	}
	args = append(args, managedFindingTags)
	var rows []struct {
		ItemIndex    int
		FindingID    uint64
		FindingTagID *uint64
		Tag          *string
	}
	query := "SELECT source.item_index,f.finding_id,ft.finding_tag_id,ft.tag FROM finding f INNER JOIN (" + strings.Join(scope, " UNION ALL ") + ") source ON f.project_id=source.project_id AND f.data_source=source.data_source AND f.data_source_id=source.data_source_id LEFT JOIN finding_tag ft ON ft.finding_id=f.finding_id AND ft.project_id=f.project_id AND ft.tag IN (?)"
	if err := tx.Raw(query, args...).Scan(&rows).Error; err != nil {
		return err
	}
	remove := map[uint32][]uint64{}
	for _, row := range rows {
		e := &entries[row.ItemIndex]
		e.id = row.FindingID
		if row.Tag == nil || row.FindingTagID == nil {
			continue
		}
		e.stored[*row.Tag] = *row.FindingTagID
		if e.managed[*row.Tag] && !e.wanted[*row.Tag] {
			remove[e.finding.ProjectID] = append(remove[e.finding.ProjectID], *row.FindingTagID)
		}
	}
	var additions []*model.FindingTag
	for _, e := range entries {
		for _, tag := range managedFindingTags {
			if e.wanted[tag] && e.stored[tag] == 0 {
				additions = append(additions, &model.FindingTag{FindingID: e.id, ProjectID: e.finding.ProjectID, Tag: tag})
			}
		}
	}
	client := *c
	client.Master, client.Slave = tx, tx
	for project, ids := range remove {
		if err := client.bulkUntagFinding(ctx, project, ids); err != nil {
			return err
		}
	}
	return client.bulkUpsertFindingTag(ctx, additions)
}
