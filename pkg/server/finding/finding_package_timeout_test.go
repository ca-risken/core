package finding

import (
	"context"
	"testing"
	"time"

	"github.com/ca-risken/core/pkg/db/mocks"
	"github.com/ca-risken/core/pkg/findingremediation"
	"github.com/ca-risken/core/pkg/model"
	"github.com/ca-risken/core/proto/finding"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPackageScanDeadline(t *testing.T) {
	cases := []struct {
		name             string
		cancelDuringRead bool
		want             codes.Code
	}{
		{"server deadline propagated", false, codes.OK},
		{"client cancellation during read", true, codes.Canceled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			repo := mocks.NewFindingRepository(t)
			repo.On("ListFindingPackageBatch", mock.Anything, mock.Anything, uint32(0), (*model.Finding)(nil), packageBatchSize).Run(func(args mock.Arguments) {
				deadline, ok := args.Get(0).(context.Context).Deadline()
				require.True(t, ok)
				require.WithinDuration(t, time.Now().Add(30*time.Second), deadline, time.Second)
				if c.cancelDuringRead {
					cancel()
				}
			}).Return([]model.Finding{}, nil).Once()
			svc := &FindingService{repository: repo}
			err := svc.scanPackageFindings(ctx, &finding.ListFindingRequest{}, 0, func(model.Finding) error { return nil })
			require.Equal(t, c.want, status.Code(err))
		})
	}
}

func TestPackageScanReturnsNoPartialResults(t *testing.T) {
	cases := []struct {
		name string
		ids  bool
		org  uint32
	}{
		{"project breakdown", false, 0}, {"organization breakdown", false, 7},
		{"project finding IDs", true, 0}, {"organization finding IDs", true, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := mocks.NewFindingRepository(t)
			rows := make([]model.Finding, packageBatchSize)
			raw := `{"finding":{"vulnerability":{"offending_package":{"package_name":"next","package_type":"NPM"}}}}`
			for i := range rows {
				rows[i] = model.Finding{FindingID: uint64(i + 1), Data: raw}
			}
			repo.On("ListFindingPackageBatch", mock.Anything, mock.Anything, c.org, (*model.Finding)(nil), packageBatchSize).Return(rows, nil).Once()
			repo.On("ListFindingPackageBatch", mock.Anything, mock.Anything, c.org, mock.MatchedBy(func(a *model.Finding) bool { return a != nil }), packageBatchSize).Return(nil, context.DeadlineExceeded).Once()
			svc := &FindingService{repository: repo}
			r := &finding.ListFindingRequest{PackageKey: findingremediation.MethodKey("review"), Limit: 20}
			if c.ids {
				r.PackageKey = findingremediation.ExtractPackage(raw).Key()
				ids, total, err := svc.packageFindingIDs(context.Background(), r, c.org)
				require.Equal(t, codes.DeadlineExceeded, status.Code(err))
				require.Nil(t, ids)
				require.Zero(t, total)
			} else {
				groups, err := svc.packageBreakdown(context.Background(), r, c.org)
				require.Equal(t, codes.DeadlineExceeded, status.Code(err))
				require.Nil(t, groups)
			}
		})
	}
}

func TestPackageScanExpiredContext(t *testing.T) {
	cases := []struct {
		name     string
		deadline time.Time
	}{{"already expired", time.Now().Add(-time.Second)}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithDeadline(context.Background(), c.deadline)
			defer cancel()
			repo := mocks.NewFindingRepository(t)
			svc := &FindingService{repository: repo}
			err := svc.scanPackageFindings(ctx, &finding.ListFindingRequest{}, 0, func(model.Finding) error { t.Fatal("must not visit"); return nil })
			require.Equal(t, codes.DeadlineExceeded, status.Code(err))
		})
	}
}
