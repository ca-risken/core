package alert

import (
	"context"
	"errors"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/proto/alert"
	"github.com/ca-risken/core/proto/finding"
	findingmock "github.com/ca-risken/core/proto/finding/mocks"
	projectmock "github.com/ca-risken/core/proto/project/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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

func TestScheduledAnalysisIndependentOfPublicSlots(t *testing.T) {
	cases := []struct {
		name      string
		scheduled bool
	}{{"public request", false}, {"scheduled request", true}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < cap(publicAnalysisSlots); i++ {
				publicAnalysisSlots <- struct{}{}
			}
			defer func() {
				for i := 0; i < cap(publicAnalysisSlots); i++ {
					<-publicAnalysisSlots
				}
			}()
			client := new(projectmock.ProjectServiceClient)
			expected := errors.New("fixture reached project lookup")
			if tt.scheduled {
				client.On("ListProject", mock.Anything, mock.Anything).Return(nil, expected).Once()
			}
			service := &AlertService{projectClient: client}
			req := &alert.AnalyzeAlertRequest{ProjectId: 1}
			var err error
			if tt.scheduled {
				_, err = service.analyzeAlert(context.Background(), req)
				require.ErrorIs(t, err, expected)
			} else {
				_, err = service.AnalyzeAlert(context.Background(), req)
				require.Equal(t, codes.ResourceExhausted, status.Code(err))
			}
			client.AssertExpectations(t)
		})
	}
}
