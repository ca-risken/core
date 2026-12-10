package db

import (
	"context"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"regexp"
	"testing"
)

func TestDeleteOwnerIAMFailureRollsBack(t *testing.T) {
	cases := []struct {
		name, relation string
		queries        []string
		remove         func(*Client) error
	}{
		{"project", deleteOrgAlertCondNotificationByProject, deleteProjectIAM, func(c *Client) error { return c.DeleteProject(context.Background(), 1) }},
		{"organization", deleteOrgAlertCondNotificationByOrganization, deleteOrganizationIAM, func(c *Client) error { return c.DeleteOrganization(context.Background(), 1) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for failed, query := range c.queries {
				t.Run(query, func(t *testing.T) {
					client, mock, err := newMockClient()
					if err != nil {
						t.Fatal(err)
					}
					mock.ExpectBegin()
					mock.ExpectExec(regexp.QuoteMeta(c.relation)).WithArgs(uint32(1)).WillReturnResult(sqlmock.NewResult(0, 1))
					for _, prior := range c.queries[:failed] {
						mock.ExpectExec(regexp.QuoteMeta(prior)).WithArgs(uint32(1)).WillReturnResult(sqlmock.NewResult(0, 1))
					}
					mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(uint32(1)).WillReturnError(errors.New("IAM deletion failed"))
					mock.ExpectRollback()
					if err := c.remove(client); err == nil {
						t.Fatal("deletion reported success after IAM failure")
					}
					if err := mock.ExpectationsWereMet(); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}
