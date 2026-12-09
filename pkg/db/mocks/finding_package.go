package mocks

import (
	"context"
	"github.com/ca-risken/core/pkg/db"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
)

func (m *FindingRepository) ListFindingPackageBatch(ctx context.Context, req *finding.ListFindingRequest, org uint32, after *model.Finding, limit int) ([]model.Finding, error) {
	r := m.Called(ctx, req, org, after, limit)
	var rows []model.Finding
	if r.Get(0) != nil {
		rows = r.Get(0).([]model.Finding)
	}
	return rows, r.Error(1)
}
func (m *FindingRepository) ListFindingForOrgByIDs(ctx context.Context, req *finding.ListFindingForOrgRequest, ids []uint64) (*[]db.FindingWithPend, error) {
	r := m.Called(ctx, req, ids)
	var rows *[]db.FindingWithPend
	if r.Get(0) != nil {
		rows = r.Get(0).(*[]db.FindingWithPend)
	}
	return rows, r.Error(1)
}
