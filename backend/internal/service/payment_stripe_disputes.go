package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/lib/pq"
)

type StripeDisputeRecord struct {
	ID                  int64     `json:"id"`
	ProviderInstanceID  int64     `json:"provider_instance_id"`
	VerifiedProviderIDs []int64   `json:"verified_provider_ids,omitempty"`
	StripeAccount       string    `json:"stripe_account"`
	Livemode            bool      `json:"livemode"`
	StripeDisputeID     string    `json:"stripe_dispute_id"`
	ChargeID            string    `json:"charge_id"`
	PaymentIntentID     string    `json:"payment_intent_id"`
	OrderID             *int64    `json:"order_id"`
	UserID              *int64    `json:"user_id"`
	Status              string    `json:"status"`
	StatusEventType     string    `json:"status_event_type"`
	MatchStatus         string    `json:"match_status"`
	Restricted          bool      `json:"restricted"`
	RestrictionOverride string    `json:"restriction_override"`
	Amount              int64     `json:"amount"`
	AmountMajor         float64   `json:"amount_major"`
	Currency            string    `json:"currency"`
	Reason              string    `json:"reason"`
	LastEventAt         time.Time `json:"last_event_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	AlertStatus         string    `json:"alert_status"`
	AlertAttempts       int       `json:"alert_attempts"`
	AlertError          string    `json:"alert_error"`
}

type StripeDisputeEventRecord struct {
	StripeEventID   string    `json:"stripe_event_id"`
	EventType       string    `json:"event_type"`
	Status          string    `json:"status"`
	ChargeID        string    `json:"charge_id"`
	PaymentIntentID string    `json:"payment_intent_id"`
	EventAt         time.Time `json:"event_at"`
	ReceivedAt      time.Time `json:"received_at"`
	Applied         bool      `json:"applied"`
}

type StripeDisputeActionRecord struct {
	ID               int64     `json:"id"`
	ActorID          int64     `json:"actor_id"`
	Action           string    `json:"action"`
	Reason           string    `json:"reason"`
	RestrictedBefore bool      `json:"restricted_before"`
	RestrictedAfter  bool      `json:"restricted_after"`
	CreatedAt        time.Time `json:"created_at"`
}

type StripeDisputeDetail struct {
	StripeDisputeRecord
	Events  []StripeDisputeEventRecord  `json:"events"`
	Actions []StripeDisputeActionRecord `json:"actions"`
}

const stripeDisputeColumns = `id, provider_instance_id, verified_provider_ids, stripe_account, livemode, stripe_dispute_id,
	charge_id, payment_intent_id, order_id, user_id, status, status_event_type, restricted, restriction_override,
	amount, currency, reason, last_event_at, updated_at, alert_status, alert_attempts, alert_error`

var errStripeChargeMismatch = errors.New("stripe charge is already bound to another PaymentIntent")

func scanStripeDispute(row interface{ Scan(...any) error }) (StripeDisputeRecord, error) {
	var d StripeDisputeRecord
	err := row.Scan(&d.ID, &d.ProviderInstanceID, pq.Array(&d.VerifiedProviderIDs), &d.StripeAccount, &d.Livemode, &d.StripeDisputeID,
		&d.ChargeID, &d.PaymentIntentID, &d.OrderID, &d.UserID, &d.Status, &d.StatusEventType, &d.Restricted, &d.RestrictionOverride,
		&d.Amount, &d.Currency, &d.Reason, &d.LastEventAt, &d.UpdatedAt, &d.AlertStatus, &d.AlertAttempts, &d.AlertError)
	d.AmountMajor = payment.MinorUnitToAmount(d.Amount, d.Currency)
	d.MatchStatus = "unmatched"
	if d.OrderID != nil {
		d.MatchStatus = "matched"
	}
	return d, err
}

func (s *PaymentService) stripePaymentDB() (*sql.DB, error) {
	if s == nil || s.entClient == nil {
		return nil, errors.New("payment database unavailable")
	}
	driver, ok := s.entClient.Driver().(*entsql.Driver)
	if !ok || driver.Dialect() != "postgres" {
		return nil, errors.New("stripe dispute processing requires the PostgreSQL payment database")
	}
	return driver.DB(), nil
}

// The Stripe lifecycle can progress from an inquiry to a formal chargeback.
// Event IDs dedupe deliveries. State precedence lets late snapshots fill in
// history without moving a dispute back to an earlier phase.
func stripeDisputePhase(status string) int {
	switch status {
	case "warning_needs_response":
		return 1
	case "warning_under_review":
		return 2
	case "warning_closed":
		return 3
	case "needs_response":
		return 4
	case "under_review":
		return 5
	case "won", "lost", "prevented":
		return 6
	}
	return 0
}

func stripeDisputeRestricted(status, override string, matched bool) bool {
	if !matched || override == "release" {
		return false
	}
	if override == "restrict" {
		return true
	}
	switch status {
	case "needs_response", "under_review", "lost":
		return true
	}
	return false
}

func (s *PaymentService) recordStripeDispute(ctx context.Context, providerID int64, event *payment.StripeNotification, order *dbent.PaymentOrder) error {
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	eventAt := time.Unix(event.Created, 0).UTC()
	snapshot := event.Dispute
	if err := lockStripeDisputeIdentity(ctx, tx, event.Account, event.Livemode, snapshot.ID); err != nil {
		return err
	}
	if providerID > 0 && order != nil {
		// Promote the original unmatched record when a signed delivery can be
		// attributed through the checkout PaymentIntent.
		_, err := tx.ExecContext(ctx, `
			UPDATE payment_stripe_disputes SET provider_instance_id=$1
			WHERE provider_instance_id=0 AND stripe_account=$2 AND livemode=$3 AND stripe_dispute_id=$4
			AND $1=ANY(verified_provider_ids) AND charge_id=$5 AND (payment_intent_id='' OR payment_intent_id=$6)
			AND NOT EXISTS (SELECT 1 FROM payment_stripe_disputes
			    WHERE provider_instance_id=$1 AND stripe_account=$2 AND livemode=$3 AND stripe_dispute_id=$4)`,
			providerID, event.Account, event.Livemode, snapshot.ID, event.ChargeID, event.PaymentIntentID)
		if err != nil {
			return err
		}
	} else if providerID == 0 {
		rows, err := tx.QueryContext(ctx, `SELECT provider_instance_id FROM payment_stripe_disputes
			WHERE stripe_account=$1 AND livemode=$2 AND stripe_dispute_id=$3 AND charge_id=$4
			AND ($5='' OR payment_intent_id=$5) AND order_id IS NOT NULL AND provider_instance_id=ANY($6::bigint[])`,
			event.Account, event.Livemode, snapshot.ID, event.ChargeID, event.PaymentIntentID, pq.Array(event.VerifiedProviderIDs))
		if err != nil {
			return err
		}
		var known []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			known = append(known, id)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return err
		}
		if len(known) == 1 {
			providerID = known[0]
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO payment_stripe_disputes
		(provider_instance_id, stripe_account, livemode, stripe_dispute_id, charge_id, payment_intent_id, verified_provider_ids,
		 status, status_event_type, amount, currency, reason, last_event_at)
		VALUES ($1,$2,$3,$4,$5,$6,COALESCE($7::bigint[],'{}'),$8,$9,$10,$11,$12,$13)
		ON CONFLICT (provider_instance_id, stripe_account, livemode, stripe_dispute_id) DO NOTHING`,
		providerID, event.Account, event.Livemode, snapshot.ID, event.ChargeID, event.PaymentIntentID,
		pq.Array(event.VerifiedProviderIDs), snapshot.Status, event.EventType, snapshot.Amount, snapshot.Currency, snapshot.Reason, eventAt)
	if err != nil {
		return err
	}
	d, err := scanStripeDispute(tx.QueryRowContext(ctx, `SELECT `+stripeDisputeColumns+`
		FROM payment_stripe_disputes
		WHERE provider_instance_id=$1 AND stripe_account=$2 AND livemode=$3 AND stripe_dispute_id=$4 FOR UPDATE`,
		providerID, event.Account, event.Livemode, snapshot.ID))
	if err != nil {
		return err
	}
	compatible := d.ChargeID == event.ChargeID &&
		(d.PaymentIntentID == "" || event.PaymentIntentID == "" || d.PaymentIntentID == event.PaymentIntentID)
	nextPhase, currentPhase := stripeDisputePhase(snapshot.Status), stripeDisputePhase(d.Status)
	finalClose := nextPhase == 6 && currentPhase == 6 && event.EventType == "charge.dispute.closed" && d.StatusEventType != "charge.dispute.closed"
	applied := compatible && (nextPhase > currentPhase || finalClose ||
		(snapshot.Status == d.Status && !eventAt.Before(d.LastEventAt)))
	result, err := tx.ExecContext(ctx, `
		INSERT INTO payment_stripe_dispute_events (dispute_id, stripe_event_id, event_type, status, charge_id, payment_intent_id, event_at, applied)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`,
		d.ID, event.EventID, event.EventType, snapshot.Status, event.ChargeID, event.PaymentIntentID, eventAt, applied)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if !compatible {
		return tx.Commit()
	}
	if inserted == 0 {
		if d.OrderID == nil && order != nil {
			d.OrderID, d.UserID, d.PaymentIntentID = &order.ID, &order.UserID, event.PaymentIntentID
			if err := updateStripeDisputeState(ctx, tx, &d); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	if applied {
		if d.Status != snapshot.Status || d.StatusEventType != "charge.dispute.closed" {
			d.StatusEventType = event.EventType
		}
		d.Status, d.Amount, d.Currency, d.Reason = snapshot.Status, snapshot.Amount, snapshot.Currency, snapshot.Reason
	}
	if d.PaymentIntentID == "" {
		d.PaymentIntentID = event.PaymentIntentID
	}
	if d.OrderID == nil && order != nil {
		d.OrderID, d.UserID = &order.ID, &order.UserID
	}
	if eventAt.After(d.LastEventAt) {
		d.LastEventAt = eventAt
	}
	if err := updateStripeDisputeState(ctx, tx, &d); err != nil {
		return err
	}
	return tx.Commit()
}

func updateStripeDisputeState(ctx context.Context, tx *sql.Tx, d *StripeDisputeRecord) error {
	restricted := stripeDisputeRestricted(d.Status, d.RestrictionOverride, d.UserID != nil)
	if d.UserID != nil && d.Restricted != restricted {
		// Serialize transitions with new async balance holds for this user.
		if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE`, d.UserID).Scan(new(int64)); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `
		WITH attention AS (
			SELECT id, (($5 IN ('needs_response','under_review','lost') AND status NOT IN ('needs_response','under_review','lost'))
				OR ($7::boolean AND user_id IS NULL)) AS requeue
			FROM payment_stripe_disputes WHERE id=$1
		)
		UPDATE payment_stripe_disputes d SET payment_intent_id=$2, order_id=$3, user_id=$4, provider_instance_id=$13,
			status=$5, restriction_override=$6, restricted=$7, amount=$8, currency=$9,
			reason=$10, last_event_at=$11, status_event_type=$12, updated_at=NOW(),
			alert_generation=CASE WHEN attention.requeue THEN d.alert_generation+1 ELSE d.alert_generation END,
			alert_status=CASE WHEN attention.requeue THEN 'pending' ELSE d.alert_status END,
			alert_attempts=CASE WHEN attention.requeue THEN 0 ELSE d.alert_attempts END,
			alert_next_at=CASE WHEN attention.requeue THEN NOW() ELSE d.alert_next_at END,
			alert_lease_until=CASE WHEN attention.requeue THEN NULL ELSE d.alert_lease_until END,
			alert_error=CASE WHEN attention.requeue THEN '' ELSE d.alert_error END,
			alert_sent_recipients=CASE WHEN attention.requeue THEN '{}'::text[] ELSE d.alert_sent_recipients END
		FROM attention WHERE d.id=attention.id`, d.ID, d.PaymentIntentID, d.OrderID, d.UserID, d.Status, d.RestrictionOverride,
		restricted, d.Amount, d.Currency, d.Reason, d.LastEventAt, d.StatusEventType, d.ProviderInstanceID)
	d.Restricted = restricted
	return err
}

func lockStripeDisputeIdentity(ctx context.Context, tx *sql.Tx, account string, live bool, disputeID string) error {
	key := fmt.Sprintf("stripe-dispute/%s/%t/%s", account, live, disputeID)
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", key)
	return err
}

func (s *PaymentService) rememberStripeCharge(ctx context.Context, providerID int64, event *payment.StripeNotification) error {
	if event.ChargeID == "" {
		return nil
	}
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	result, err := db.ExecContext(ctx, `
		INSERT INTO payment_stripe_charges (provider_instance_id, livemode, charge_id, payment_intent_id) VALUES ($1,$2,$3,$4)
		ON CONFLICT (provider_instance_id, livemode, charge_id) DO UPDATE
		SET payment_intent_id=EXCLUDED.payment_intent_id
		WHERE payment_stripe_charges.payment_intent_id=EXCLUDED.payment_intent_id`,
		providerID, event.Livemode, event.ChargeID, event.PaymentIntentID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows == 0 {
		return errStripeChargeMismatch
	}
	return err
}

func (s *PaymentService) loadKnownStripeCharge(ctx context.Context, providerID int64, event *payment.StripeNotification) (string, error) {
	db, err := s.stripePaymentDB()
	if err != nil {
		return "", err
	}
	var id string
	err = db.QueryRowContext(ctx, `SELECT payment_intent_id FROM payment_stripe_charges
		WHERE provider_instance_id=$1 AND livemode=$2 AND charge_id=$3`, providerID, event.Livemode, event.ChargeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s *PaymentService) attachStripeDisputesForOrder(ctx context.Context, providerID int64, order *dbent.PaymentOrder, event *payment.StripeNotification) error {
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT `+stripeDisputeColumns+` FROM payment_stripe_disputes
		WHERE provider_instance_id=$1 AND livemode=$2 AND stripe_account='' AND order_id IS NULL
		AND (payment_intent_id=$3 OR (payment_intent_id='' AND charge_id=$4))
		AND NOT EXISTS (
			SELECT 1 FROM payment_stripe_charges c WHERE c.provider_instance_id=$1 AND c.livemode=$2
			AND c.charge_id=payment_stripe_disputes.charge_id AND c.payment_intent_id<>$3
		)
		ORDER BY id FOR UPDATE`, providerID, event.Livemode, event.PaymentIntentID, event.ChargeID)
	if err != nil {
		return err
	}
	disputes, err := collectStripeDisputes(rows)
	if err != nil {
		return err
	}
	for i := range disputes {
		d := &disputes[i]
		d.OrderID, d.UserID, d.PaymentIntentID = &order.ID, &order.UserID, event.PaymentIntentID
		if err := updateStripeDisputeState(ctx, tx, d); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func collectStripeDisputes(rows *sql.Rows) ([]StripeDisputeRecord, error) {
	defer func() { _ = rows.Close() }()
	disputes := make([]StripeDisputeRecord, 0)
	for rows.Next() {
		d, err := scanStripeDispute(rows)
		if err != nil {
			return nil, err
		}
		disputes = append(disputes, d)
	}
	return disputes, rows.Err()
}

func stripeDisputeNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return infraerrors.NotFound("STRIPE_DISPUTE_NOT_FOUND", "Stripe dispute not found")
	}
	return err
}
