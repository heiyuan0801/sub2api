package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

type ticketEmailTestUsers struct {
	UserRepository
	admin *User
	owner *User
}

func (u ticketEmailTestUsers) GetFirstAdmin(context.Context) (*User, error) {
	return u.admin, nil
}

func (u ticketEmailTestUsers) GetByID(context.Context, int64) (*User, error) {
	return u.owner, nil
}

type ticketEmailTestSender func(context.Context, string, string, string) error

func (s ticketEmailTestSender) SendEmail(ctx context.Context, to, subject, body string) error {
	return s(ctx, to, subject, body)
}

func expectTicketEmailClaim(mock sqlmock.Sqlmock, event, sent string, attempt int) {
	mock.ExpectQuery("WITH candidate AS .*FOR UPDATE SKIP LOCKED").WillReturnRows(sqlmock.NewRows(
		[]string{"message_id", "event", "attempts", "sent_recipients", "ticket_id", "user_id"}).
		AddRow(int64(41), event, attempt, sent, int64(17), int64(14)))
}

func TestSupportTicketEmailsUseConfiguredSMTP(t *testing.T) {
	ctx := context.Background()
	server := startNotificationEmailTestSMTPServer(t)
	settingsRepo := newNotificationEmailMemorySettingRepo()
	require.NoError(t, settingsRepo.SetMultiple(ctx, server.settings()))
	require.NoError(t, settingsRepo.Set(ctx, SettingKeyFrontendURL, "https://portal.example.invalid/base/?private=value"))
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	worker := SupportTicketEmailWorker{
		db:       db,
		mailer:   NewEmailService(settingsRepo, nil),
		settings: &SettingService{settingRepo: settingsRepo},
		users:    ticketEmailTestUsers{owner: &User{ID: 14, Status: StatusActive, Email: "customer@example.invalid"}},
	}
	expectTicketEmailClaim(mock, SupportTicketEmailStaffReply, "{}", 1)
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*array_append`).WithArgs(int64(41), 1,
		notificationEmailHash("customer@example.invalid")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*finished_at`).WithArgs(int64(41), 1, "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	claimed, err := worker.deliverNext(ctx)
	require.NoError(t, err)
	require.True(t, claimed)
	require.NoError(t, mock.ExpectationsWereMet())
	require.EqualValues(t, 1, server.messageCount())
	msg, err := mail.ReadMessage(strings.NewReader(server.lastMessage()))
	require.NoError(t, err)
	require.Contains(t, msg.Header.Get("To"), "customer@example.invalid")
	body := server.lastMessageBody(t)
	require.Contains(t, body, "https://portal.example.invalid/base/tickets")
	require.Contains(t, body, "#17")
	require.NotContains(t, body, "private=value")
}

func TestSupportTicketEmailPartialRetry(t *testing.T) {
	ctx := context.Background()
	settings := newNotificationEmailMemorySettingRepo()
	require.NoError(t, settings.Set(ctx, SettingKeyOpsEmailNotificationConfig,
		`{"alert":{"enabled":true,"recipients":["ops@example.invalid","OPS@example.invalid","oncall@example.invalid"]}}`))
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	var calls []string
	worker := SupportTicketEmailWorker{
		db:  db,
		ops: &OpsService{settingRepo: settings},
		mailer: ticketEmailTestSender(func(_ context.Context, recipient, subject, _ string) error {
			calls = append(calls, recipient)
			require.Equal(t, "New support ticket #17", subject)
			if recipient == "oncall@example.invalid" && len(calls) == 2 {
				return errors.New("temporary SMTP failure")
			}
			return nil
		}),
	}
	first := notificationEmailHash("ops@example.invalid")
	expectTicketEmailClaim(mock, SupportTicketEmailCreated, "{}", 1)
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*array_append`).WithArgs(int64(41), 1, first).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*next_attempt_at`).WithArgs(int64(41), 1, "smtp_failed", int64(60)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectTicketEmailClaim(mock, SupportTicketEmailCreated, "{"+first+"}", 2)
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*array_append`).WithArgs(int64(41), 2,
		notificationEmailHash("oncall@example.invalid")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE support_ticket_email_outbox .*finished_at`).WithArgs(int64(41), 2, "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	for i := 0; i < 2; i++ {
		claimed, err := worker.deliverNext(ctx)
		require.NoError(t, err)
		require.True(t, claimed)
	}
	require.NoError(t, mock.ExpectationsWereMet())
	require.Equal(t, []string{"ops@example.invalid", "oncall@example.invalid", "oncall@example.invalid"}, calls)
}

func TestSupportTicketEmailFallbackAndMissingRecipient(t *testing.T) {
	ctx := context.Background()
	worker := SupportTicketEmailWorker{
		users: ticketEmailTestUsers{
			admin: &User{ID: 2, Status: StatusActive, Email: "admin@example.invalid"},
			owner: &User{ID: 4, Status: StatusActive, Email: "oidc" + OIDCConnectSyntheticEmailDomain},
		},
	}
	recipients, err := worker.resolveRecipients(ctx, supportTicketEmailJob{event: SupportTicketEmailUserReply})
	require.NoError(t, err)
	require.Equal(t, []supportTicketEmailRecipient{{address: "admin@example.invalid", userID: 2}}, recipients)
	recipients, err = worker.resolveRecipients(ctx, supportTicketEmailJob{event: SupportTicketEmailStaffReply})
	require.NoError(t, err)
	require.Empty(t, recipients)
	_, body := supportTicketEmailContent(supportTicketEmailJob{event: SupportTicketEmailUserReply, ticketID: 17}, "zh", "javascript:alert(1)")
	require.Contains(t, body, "工单管理")
	require.NotContains(t, body, "href")
}
