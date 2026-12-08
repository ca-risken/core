package alert

import (
	"context"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/proto/finding"
	findingmock "github.com/ca-risken/core/proto/finding/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestNotificationFindingDisappeared(t *testing.T) {
	cases := []struct {
		name     string
		response *finding.GetFindingResponse
	}{
		{"nil response", nil}, {"empty response", &finding.GetFindingResponse{}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			client := new(findingmock.FindingServiceClient)
			client.On("GetFinding", mock.Anything, mock.Anything).Return(tt.response, nil).Once()
			service := &AlertService{findingClient: client, logger: logging.NewLogger()}
			ids := []uint64{1}
			result, err := service.getFindingDetailsForNotification(context.Background(), 1, &ids)
			require.NoError(t, err)
			require.Empty(t, result.Exampls)
			client.AssertExpectations(t)
		})
	}
}

func TestIntersectFindingIDs(t *testing.T) {
	cases := []struct {
		name                string
		current, next, want []uint64
	}{
		{"overlap", []uint64{1, 2, 3}, []uint64{3, 2, 4}, []uint64{3, 2}},
		{"disjoint", []uint64{1}, []uint64{2}, nil},
		{"empty", nil, []uint64{1}, nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { require.Equal(t, tt.want, intersectFindingIDs(tt.current, tt.next)) })
	}
}
