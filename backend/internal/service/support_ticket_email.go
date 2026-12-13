package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
)

const (
	SupportTicketEmailCreated    = "ticket_created"
	SupportTicketEmailUserReply  = "user_reply"
	SupportTicketEmailStaffReply = "staff_reply"
	SupportTicketEmailAIReply    = "ai_reply"
)

type supportTicketMailer interface {
	SendEmail(context.Context, string, string, string) error
}

type SupportTicketEmailWorker struct {
	db       *sql.DB
	mailer   supportTicketMailer
	users    UserRepository
	ops      *OpsService
	settings *SettingService
	locales  *NotificationEmailService
	cancel   context.CancelFunc
	done     chan struct{}
}

type supportTicketEmailJob struct {
	messageID int64
	ticketID  int64
	ownerID   int64
	event     string
	attempt   int
	sent      []string
}

type supportTicketEmailRecipient struct {
	address string
	userID  int64
}

func (w *SupportTicketEmailWorker) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			for i := 0; i < 8 && ctx.Err() == nil; i++ {
				ok, err := w.deliverNext(ctx)
				if err != nil && ctx.Err() == nil {
					slog.Warn("Support ticket email outbox failed", "error", err)
				}
				if !ok || err != nil {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (w *SupportTicketEmailWorker) Stop() {
	if w == nil || w.cancel == nil {
		return
	}
	w.cancel()
	<-w.done
}

func (w *SupportTicketEmailWorker) deliverNext(ctx context.Context) (bool, error) {
	var job supportTicketEmailJob
	err := w.db.QueryRowContext(ctx, `WITH candidate AS (
		SELECT message_id FROM support_ticket_email_outbox
		WHERE finished_at IS NULL AND next_attempt_at <= NOW() AND (lease_until IS NULL OR lease_until <= NOW())
		ORDER BY next_attempt_at, message_id LIMIT 1 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE support_ticket_email_outbox o
		SET attempts=o.attempts+1, lease_until=NOW()+INTERVAL '5 minutes'
		FROM candidate WHERE o.message_id=candidate.message_id
		RETURNING o.message_id,o.event,o.attempts,o.sent_recipients
	)
	SELECT c.message_id,c.event,c.attempts,c.sent_recipients,t.id,t.user_id FROM claimed c
	JOIN support_ticket_messages m ON m.id=c.message_id JOIN support_tickets t ON t.id=m.ticket_id`).Scan(
		&job.messageID, &job.event, &job.attempt, pq.Array(&job.sent), &job.ticketID, &job.ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// Keep one attempt shorter than the claim lease even when multiple SMTP recipients fail.
	ctx, cancelAttempt := context.WithTimeout(ctx, 90*time.Second)
	defer cancelAttempt()
	recipients, err := w.resolveRecipients(ctx, job)
	if err != nil {
		return true, w.finish(ctx, job, "recipient_unavailable", true)
	}
	if len(recipients) == 0 {
		return true, w.finish(ctx, job, "recipient_unavailable", false)
	}
	var frontendURL string
	if w.settings != nil {
		frontendURL = w.settings.GetFrontendURL(ctx)
	}
	var failure string
	for _, recipient := range recipients {
		if ctx.Err() != nil {
			failure = "interrupted"
			break
		}
		key := notificationEmailHash(recipient.address)
		if slices.Contains(job.sent, key) {
			continue
		}
		locale := w.locales.ResolveRecipientLocale(ctx, recipient.userID, recipient.address)
		subject, body := supportTicketEmailContent(job, locale, frontendURL)
		if err := w.mailer.SendEmail(ctx, recipient.address, subject, body); err != nil {
			if errors.Is(err, ErrEmailNotConfigured) {
				failure = "smtp_not_configured"
				break
			}
			failure = "smtp_failed"
			continue
		}
		// Save each accepted recipient so a retry after partial success does not resend it.
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		result, err := w.db.ExecContext(saveCtx, `UPDATE support_ticket_email_outbox
			SET sent_recipients=array_append(sent_recipients,$3),lease_until=NOW()+INTERVAL '5 minutes'
			WHERE message_id=$1 AND attempts=$2`, job.messageID, job.attempt, key)
		cancel()
		if err != nil {
			return true, err
		}
		updated, err := result.RowsAffected()
		if err != nil || updated == 0 {
			return true, err
		}
	}
	return true, w.finish(ctx, job, failure, failure != "")
}

func (w *SupportTicketEmailWorker) finish(ctx context.Context, job supportTicketEmailJob, reason string, retry bool) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if retry {
		delay := time.Minute << min(job.attempt-1, 6)
		slog.Warn("Support ticket email deferred", "ticket_id", job.ticketID, "message_id", job.messageID, "attempt", job.attempt, "reason", reason)
		_, err := w.db.ExecContext(saveCtx, `UPDATE support_ticket_email_outbox SET lease_until=NULL,last_error=$3,
			next_attempt_at=NOW()+$4*INTERVAL '1 second' WHERE message_id=$1 AND attempts=$2`, job.messageID, job.attempt, reason, int64(delay/time.Second))
		return err
	}
	_, err := w.db.ExecContext(saveCtx, `UPDATE support_ticket_email_outbox SET lease_until=NULL,last_error=$3,finished_at=NOW()
		WHERE message_id=$1 AND attempts=$2`, job.messageID, job.attempt, reason)
	return err
}

func (w *SupportTicketEmailWorker) resolveRecipients(ctx context.Context, job supportTicketEmailJob) ([]supportTicketEmailRecipient, error) {
	if job.event == SupportTicketEmailStaffReply || job.event == SupportTicketEmailAIReply {
		owner, err := w.users.GetByID(ctx, job.ownerID)
		if err != nil && !errors.Is(err, ErrUserNotFound) {
			return nil, err
		}
		if owner == nil || !owner.IsActive() {
			return nil, nil
		}
		if address := supportTicketEmailAddress(owner.Email); address != "" {
			return []supportTicketEmailRecipient{{address: address, userID: owner.ID}}, nil
		}
		return nil, nil
	}
	cfg, err := w.ops.GetEmailNotificationConfig(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.Alert.Enabled {
		var recipients []supportTicketEmailRecipient
		seen := make(map[string]bool)
		for _, raw := range cfg.Alert.Recipients {
			address := supportTicketEmailAddress(raw)
			key := strings.ToLower(address)
			if address != "" && !seen[key] {
				seen[key] = true
				recipients = append(recipients, supportTicketEmailRecipient{address: address})
			}
		}
		if len(recipients) > 0 {
			return recipients, nil
		}
	}
	admin, err := w.users.GetFirstAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if admin != nil && admin.IsActive() {
		if address := supportTicketEmailAddress(admin.Email); address != "" {
			return []supportTicketEmailRecipient{{address: address, userID: admin.ID}}, nil
		}
	}
	return nil, errors.New("no support ticket alert recipient")
}

func supportTicketEmailAddress(raw string) string {
	address, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil || isReservedEmail(address.Address) {
		return ""
	}
	return address.Address
}

func supportTicketEmailContent(job supportTicketEmailJob, locale, frontendURL string) (string, string) {
	admin := job.event != SupportTicketEmailStaffReply && job.event != SupportTicketEmailAIReply
	section, path := "Online tickets", "tickets"
	if admin {
		section, path = "Ticket management", "admin/tickets"
	}
	var subject, instruction string
	if locale == notificationEmailLocaleChinese {
		switch job.event {
		case SupportTicketEmailCreated:
			subject = "收到新工单"
		case SupportTicketEmailUserReply:
			subject = "工单有用户回复"
		case SupportTicketEmailAIReply:
			subject = "AI 助手已回复工单"
		default:
			subject = "客服已回复工单"
		}
		section = "在线工单"
		if admin {
			section = "工单管理"
		}
		instruction = "请登录后打开「%s」查看。"
	} else {
		switch job.event {
		case SupportTicketEmailCreated:
			subject = "New support ticket"
		case SupportTicketEmailUserReply:
			subject = "New message from the ticket owner"
		case SupportTicketEmailAIReply:
			subject = "The AI assistant replied to your ticket"
		default:
			subject = "Support replied to your ticket"
		}
		instruction = "Sign in and open %s to view the conversation."
	}
	section = html.EscapeString(section)
	if base, err := url.Parse(strings.TrimSpace(frontendURL)); err == nil && base.Hostname() != "" && base.User == nil && (base.Scheme == "http" || base.Scheme == "https") {
		base.RawQuery, base.Fragment, base.RawFragment, base.ForceQuery = "", "", "", false
		section = fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(base.JoinPath(path).String()), section)
	}
	subject = fmt.Sprintf("%s #%d", subject, job.ticketID)
	return subject, "<p>" + html.EscapeString(subject) + "</p><p>" + fmt.Sprintf(instruction, section) + "</p>"
}
