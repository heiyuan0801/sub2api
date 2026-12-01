package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
)

const stripeDisputeAlertEmailEnv = "PAYMENT_DISPUTE_ALERT_EMAIL"

func (s *PaymentService) retryStripeDisputeWork(ctx context.Context) error {
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	if err := s.reconcileStripeDisputeMatches(ctx, db); err != nil {
		slog.Warn("Stripe dispute match reconciliation failed", "error", err)
	}
	for i := 0; i < 8 && ctx.Err() == nil; i++ {
		hadWork, err := s.deliverStripeDisputeAlert(ctx, db)
		if err != nil || !hadWork {
			return err
		}
	}
	return nil
}

func (s *PaymentService) reconcileStripeDisputeMatches(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "SELECT "+stripeDisputeColumns+` FROM payment_stripe_disputes
		WHERE order_id IS NULL AND stripe_account = '' AND match_next_at <= NOW()
		ORDER BY match_next_at, id LIMIT 4`)
	if err != nil {
		return err
	}
	disputes, err := collectStripeDisputes(rows)
	if err != nil {
		return err
	}
	for _, d := range disputes {
		// Claim the next attempt before any Stripe call. Admin rematch can run independently.
		result, err := db.ExecContext(ctx, `UPDATE payment_stripe_disputes SET match_next_at=NOW()+INTERVAL '30 minutes'
			WHERE id=$1 AND order_id IS NULL AND match_next_at<=NOW()`, d.ID)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		a, err := s.findStripeDisputeAssociation(ctx, d)
		if err != nil {
			slog.Warn("Stripe dispute match deferred", "dispute_id", d.ID, "error", err)
			continue
		}
		if a.order != nil {
			if err := recordReconciledStripeDispute(ctx, db, d, a); err != nil {
				return err
			}
		}
	}
	return nil
}

func recordReconciledStripeDispute(ctx context.Context, db *sql.DB, dispute StripeDisputeRecord, association stripeDisputeAssociation) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockStripeDisputeIdentity(ctx, tx, dispute.StripeAccount, dispute.Livemode, dispute.StripeDisputeID); err != nil {
		return err
	}
	id := dispute.ID
	d, err := scanStripeDispute(tx.QueryRowContext(ctx, "SELECT "+stripeDisputeColumns+" FROM payment_stripe_disputes WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return err
	}
	before := d.Restricted
	matched, err := association.apply(ctx, tx, &d)
	if err != nil {
		return err
	}
	if !matched {
		return tx.Commit()
	}
	if err := updateStripeDisputeState(ctx, tx, &d); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO payment_stripe_dispute_actions
		(dispute_id, actor_id, action, reason, restricted_before, restricted_after)
		VALUES ($1,0,'rematch','Background Stripe charge reconciliation',$2,$3)`, id, before, d.Restricted); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PaymentService) deliverStripeDisputeAlert(ctx context.Context, db *sql.DB) (bool, error) {
	var id int64
	var generation, attempt int
	var sent []string
	err := db.QueryRowContext(ctx, `
		WITH next_alert AS (
			SELECT id FROM payment_stripe_disputes WHERE alert_status <> 'sent'
			AND alert_next_at <= NOW() AND (alert_lease_until IS NULL OR alert_lease_until <= NOW())
			ORDER BY alert_next_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE payment_stripe_disputes d SET alert_attempts=alert_attempts+1,
			alert_lease_until=NOW()+INTERVAL '5 minutes', updated_at=NOW()
		FROM next_alert WHERE d.id=next_alert.id
		RETURNING d.id,d.alert_generation,d.alert_attempts,d.alert_sent_recipients`).Scan(&id, &generation, &attempt, pq.Array(&sent))
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	d, err := scanStripeDispute(db.QueryRowContext(ctx, "SELECT "+stripeDisputeColumns+" FROM payment_stripe_disputes WHERE id=$1", id))
	if err != nil {
		return true, err
	}
	recipients, statusErr := s.stripeDisputeAlertRecipients(ctx)
	for _, recipient := range recipients {
		if ctx.Err() != nil {
			statusErr = errors.Join(statusErr, ctx.Err())
			break
		}
		alreadySent := false
		for _, previous := range sent {
			if strings.EqualFold(previous, recipient) {
				alreadySent = true
				break
			}
		}
		if alreadySent {
			continue
		}
		if err := s.sendStripeDisputeEmail(ctx, recipient, d); err != nil {
			statusErr = errors.Join(statusErr, errors.New("SMTP delivery failed"))
			slog.Warn("Stripe dispute alert email failed", "dispute_id", id, "attempt", attempt)
			continue
		}
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_, err := db.ExecContext(saveCtx, `UPDATE payment_stripe_disputes
			SET alert_sent_recipients=array_append(alert_sent_recipients,$4), alert_lease_until=NOW()+INTERVAL '5 minutes'
			WHERE id=$1 AND alert_attempts=$2 AND alert_generation=$3`, id, attempt, generation, recipient)
		cancel()
		if err != nil {
			return true, err
		}
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if statusErr == nil {
		_, err = db.ExecContext(saveCtx, `UPDATE payment_stripe_disputes SET alert_status='sent',
			alert_lease_until=NULL, alert_error='', updated_at=NOW() WHERE id=$1 AND alert_attempts=$2 AND alert_generation=$3`, id, attempt, generation)
		return true, err
	}

	delay := time.Minute << min(attempt-1, 8)
	_, err = db.ExecContext(saveCtx, `UPDATE payment_stripe_disputes SET alert_status='failed',
		alert_lease_until=NULL, alert_error=$4, alert_next_at=NOW()+$5*INTERVAL '1 second', updated_at=NOW()
		WHERE id=$1 AND alert_attempts=$2 AND alert_generation=$3`, id, attempt, generation, statusErr.Error(), int64(delay/time.Second))
	return true, err
}

func (s *PaymentService) stripeDisputeAlertRecipients(ctx context.Context) ([]string, error) {
	if override := strings.TrimSpace(os.Getenv(stripeDisputeAlertEmailEnv)); override != "" {
		return stripeDisputeEmailAddresses(strings.Split(override, ","))
	}
	if s.notificationEmailService != nil && s.notificationEmailService.settingRepo != nil {
		ops := &OpsService{settingRepo: s.notificationEmailService.settingRepo}
		cfg, err := ops.GetEmailNotificationConfig(ctx)
		if err != nil {
			return nil, errors.New("unable to load Ops alert email settings")
		}
		if cfg.Alert.Enabled && len(cfg.Alert.Recipients) != 0 {
			return stripeDisputeEmailAddresses(cfg.Alert.Recipients)
		}
	}
	if s.userRepo != nil {
		admin, err := s.userRepo.GetFirstAdmin(ctx)
		if err == nil && admin != nil && strings.TrimSpace(admin.Email) != "" {
			return stripeDisputeEmailAddresses([]string{admin.Email})
		}
	}
	return nil, errors.New("no Stripe dispute alert recipient is configured")
}

func stripeDisputeEmailAddresses(values []string) ([]string, error) {
	emails := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		address, err := mail.ParseAddress(strings.TrimSpace(value))
		if err != nil {
			return nil, errors.New("invalid Stripe dispute alert recipient")
		}
		key := strings.ToLower(address.Address)
		if !seen[key] {
			emails = append(emails, address.Address)
			seen[key] = true
		}
	}
	return emails, nil
}

func (s *PaymentService) sendStripeDisputeEmail(ctx context.Context, recipient string, d StripeDisputeRecord) error {
	if s.notificationEmailService == nil || s.notificationEmailService.emailService == nil {
		return errors.New("SMTP delivery unavailable")
	}
	order := d.MatchStatus
	if d.OrderID != nil {
		order = fmt.Sprint(*d.OrderID)
	}
	subject := fmt.Sprintf("Stripe dispute #%d (%s)", d.ID, d.Status)
	body := fmt.Sprintf("<p>Stripe dispute <code>%s</code></p><p>Provider instance %d. Order %s. Status %s. Consumption restricted: %t.</p><p>Review this record in the payment administration panel.</p>",
		html.EscapeString(d.StripeDisputeID), d.ProviderInstanceID, html.EscapeString(order), html.EscapeString(d.Status), d.Restricted)
	return s.notificationEmailService.emailService.SendEmail(ctx, recipient, subject, body)
}
