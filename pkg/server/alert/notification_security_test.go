package alert

import (
	"context"
	"github.com/ca-risken/common/pkg/logging"
	"github.com/ca-risken/core/pkg/db/mocks"
	"github.com/ca-risken/core/proto/alert"
	"testing"
)

func TestRejectUnsupportedNotificationType(t *testing.T) {
	cases := []struct {
		name, kind string
		id         uint32
	}{
		{"create unknown type", "email", 0},
		{"change existing notification type", "email", 1},
		{"empty type", "", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repository := mocks.NewAlertRepository(t)
			service := AlertService{repository: repository, logger: logging.NewLogger()}
			_, err := service.PutNotification(context.Background(), &alert.PutNotificationRequest{ProjectId: 1, Notification: &alert.NotificationForUpsert{ProjectId: 1, NotificationId: c.id, Name: "test", Type: c.kind, NotifySetting: `{"webhook_url":"https://example.com/hook"}`}})
			if err == nil {
				t.Fatal("unsupported type accepted")
			}
		})
	}
}
