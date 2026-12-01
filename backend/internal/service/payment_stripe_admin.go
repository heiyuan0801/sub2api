package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type StripeDisputeFilter struct {
	Status      string
	MatchStatus string
	Restricted  *bool
}

func (s *PaymentService) ListStripeDisputes(ctx context.Context, page, pageSize int, filter StripeDisputeFilter) ([]StripeDisputeRecord, int64, error) {
	db, err := s.stripePaymentDB()
	if err != nil {
		return nil, 0, err
	}
	const conditions = ` FROM payment_stripe_disputes
		WHERE ($1='' OR status=$1)
		AND ($2='' OR ($2='matched' AND order_id IS NOT NULL) OR ($2='unmatched' AND order_id IS NULL))
		AND ($3::boolean IS NULL OR restricted=$3)`
	args := []any{filter.Status, filter.MatchStatus, filter.Restricted}
	var total int64
	if err := db.QueryRowContext(ctx, "SELECT count(*)"+conditions, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.QueryContext(ctx, "SELECT "+stripeDisputeColumns+conditions+" ORDER BY id DESC LIMIT $4 OFFSET $5",
		append(args, pageSize, (int64(page)-1)*int64(pageSize))...)
	if err != nil {
		return nil, 0, err
	}
	items, err := collectStripeDisputes(rows)
	return items, total, err
}

func (s *PaymentService) StripeDisputeDetail(ctx context.Context, id int64) (*StripeDisputeDetail, error) {
	db, err := s.stripePaymentDB()
	if err != nil {
		return nil, err
	}
	d, err := scanStripeDispute(db.QueryRowContext(ctx, "SELECT "+stripeDisputeColumns+" FROM payment_stripe_disputes WHERE id=$1", id))
	if err != nil {
		return nil, stripeDisputeNotFound(err)
	}
	detail := &StripeDisputeDetail{StripeDisputeRecord: d, Events: make([]StripeDisputeEventRecord, 0), Actions: make([]StripeDisputeActionRecord, 0)}
	events, err := db.QueryContext(ctx, `SELECT stripe_event_id, event_type, status, charge_id, payment_intent_id, event_at, received_at, applied
		FROM payment_stripe_dispute_events WHERE dispute_id=$1 ORDER BY received_at DESC, stripe_event_id`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = events.Close() }()
	for events.Next() {
		var e StripeDisputeEventRecord
		if err := events.Scan(&e.StripeEventID, &e.EventType, &e.Status, &e.ChargeID, &e.PaymentIntentID, &e.EventAt, &e.ReceivedAt, &e.Applied); err != nil {
			return nil, err
		}
		detail.Events = append(detail.Events, e)
	}
	if err := events.Err(); err != nil {
		return nil, err
	}
	actions, err := db.QueryContext(ctx, `SELECT id, actor_id, action, reason, restricted_before, restricted_after, created_at
		FROM payment_stripe_dispute_actions WHERE dispute_id=$1 ORDER BY id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = actions.Close() }()
	for actions.Next() {
		var a StripeDisputeActionRecord
		if err := actions.Scan(&a.ID, &a.ActorID, &a.Action, &a.Reason, &a.RestrictedBefore, &a.RestrictedAfter, &a.CreatedAt); err != nil {
			return nil, err
		}
		detail.Actions = append(detail.Actions, a)
	}
	return detail, actions.Err()
}

func (s *PaymentService) ResolveStripeDispute(ctx context.Context, id, actorID int64, action, reason string) (*StripeDisputeDetail, error) {
	reason = strings.TrimSpace(reason)
	if actorID <= 0 || reason == "" || len(reason) > 2000 {
		return nil, infraerrors.BadRequest("INVALID_STRIPE_DISPUTE_ACTION", "An administrator and a reason of up to 2000 bytes are required")
	}
	switch action {
	case "release", "restrict", "retry_alert", "rematch":
	default:
		return nil, infraerrors.BadRequest("INVALID_STRIPE_DISPUTE_ACTION", "Unknown Stripe dispute action")
	}
	db, err := s.stripePaymentDB()
	if err != nil {
		return nil, err
	}
	var association stripeDisputeAssociation
	if action == "rematch" {
		d, err := scanStripeDispute(db.QueryRowContext(ctx, "SELECT "+stripeDisputeColumns+" FROM payment_stripe_disputes WHERE id=$1", id))
		if err != nil {
			return nil, stripeDisputeNotFound(err)
		}
		association, err = s.findStripeDisputeAssociation(ctx, d)
		if err != nil {
			return nil, err
		}
	}
	if err := s.applyStripeDisputeAction(ctx, db, id, actorID, action, reason, association); err != nil {
		return nil, err
	}
	return s.StripeDisputeDetail(ctx, id)
}

func (s *PaymentService) applyStripeDisputeAction(ctx context.Context, db *sql.DB, id, actorID int64, action, reason string, association stripeDisputeAssociation) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if action == "rematch" {
		var account, disputeID string
		var live bool
		if err := tx.QueryRowContext(ctx, `SELECT stripe_account, livemode, stripe_dispute_id FROM payment_stripe_disputes WHERE id=$1`, id).
			Scan(&account, &live, &disputeID); err != nil {
			return stripeDisputeNotFound(err)
		}
		if err := lockStripeDisputeIdentity(ctx, tx, account, live, disputeID); err != nil {
			return err
		}
	}
	d, err := scanStripeDispute(tx.QueryRowContext(ctx, "SELECT "+stripeDisputeColumns+" FROM payment_stripe_disputes WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return stripeDisputeNotFound(err)
	}
	before := d.Restricted
	switch action {
	case "release", "restrict":
		if d.OrderID == nil {
			return infraerrors.Conflict("STRIPE_DISPUTE_UNMATCHED", "Match this dispute to an order before changing consumption restrictions")
		}
		if d.RestrictionOverride == action {
			return tx.Commit()
		}
		d.RestrictionOverride = action
		err = updateStripeDisputeState(ctx, tx, &d)
	case "retry_alert":
		if d.AlertStatus == "sent" || d.AlertStatus == "pending" {
			return tx.Commit()
		}
		_, err = tx.ExecContext(ctx, `UPDATE payment_stripe_disputes
			SET alert_status='pending', alert_next_at=NOW(), alert_error='', updated_at=NOW()
			WHERE id=$1`, id)
	case "rematch":
		if d.OrderID != nil {
			return tx.Commit()
		}
		matched, matchErr := association.apply(ctx, tx, &d)
		if matchErr != nil {
			return matchErr
		}
		if matched {
			err = updateStripeDisputeState(ctx, tx, &d)
		} else {
			// Leave the verified unmatched record visible and schedule background reconciliation.
			_, err = tx.ExecContext(ctx, "UPDATE payment_stripe_disputes SET match_next_at=NOW(), updated_at=NOW() WHERE id=$1", id)
		}
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO payment_stripe_dispute_actions
		(dispute_id, actor_id, action, reason, restricted_before, restricted_after)
		VALUES ($1,$2,$3,$4,$5,$6)`, id, actorID, action, reason, before, d.Restricted)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type stripeDisputeAssociation struct {
	providerID int64
	chargeID   string
	intentID   string
	order      *ent.PaymentOrder
}

func (a stripeDisputeAssociation) apply(ctx context.Context, tx *sql.Tx, d *StripeDisputeRecord) (bool, error) {
	if a.order == nil || d.OrderID != nil || d.ChargeID != a.chargeID ||
		(d.PaymentIntentID != "" && d.PaymentIntentID != a.intentID) {
		return false, nil
	}
	if d.ProviderInstanceID == 0 {
		if !slices.Contains(d.VerifiedProviderIDs, a.providerID) {
			return false, nil
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payment_stripe_disputes
			WHERE provider_instance_id=$1 AND stripe_account=$2 AND livemode=$3 AND stripe_dispute_id=$4)`,
			a.providerID, d.StripeAccount, d.Livemode, d.StripeDisputeID).Scan(&exists); err != nil || exists {
			return false, err
		}
		d.ProviderInstanceID = a.providerID
	}
	if d.ProviderInstanceID != a.providerID {
		return false, nil
	}
	d.OrderID, d.UserID, d.PaymentIntentID = &a.order.ID, &a.order.UserID, a.intentID
	return true, nil
}

func (s *PaymentService) findStripeDisputeAssociation(ctx context.Context, d StripeDisputeRecord) (stripeDisputeAssociation, error) {
	if d.OrderID != nil || d.StripeAccount != "" {
		return stripeDisputeAssociation{}, nil
	}
	if d.ProviderInstanceID == 0 {
		var resolved stripeDisputeAssociation
		for _, candidate := range d.VerifiedProviderIDs {
			bound := d
			bound.ProviderInstanceID = candidate
			a, err := s.findStripeDisputeAssociation(ctx, bound)
			if err != nil {
				return stripeDisputeAssociation{}, err
			}
			if a.order != nil {
				if resolved.order != nil {
					return stripeDisputeAssociation{}, nil
				}
				resolved = a
			}
		}
		return resolved, nil
	}
	event := &payment.StripeNotification{PaymentIntentID: d.PaymentIntentID, ChargeID: d.ChargeID, Livemode: d.Livemode}
	intent, err := s.loadKnownStripeCharge(ctx, d.ProviderInstanceID, event)
	if err != nil {
		return stripeDisputeAssociation{}, err
	}
	if intent != "" && event.PaymentIntentID != "" && intent != event.PaymentIntentID {
		return stripeDisputeAssociation{}, nil
	}
	if event.PaymentIntentID == "" {
		event.PaymentIntentID = intent
	}
	if event.PaymentIntentID == "" {
		instance, err := s.entClient.PaymentProviderInstance.Get(ctx, d.ProviderInstanceID)
		if ent.IsNotFound(err) {
			return stripeDisputeAssociation{}, nil
		}
		if err != nil {
			return stripeDisputeAssociation{}, err
		}
		prov, err := s.createProviderFromInstance(ctx, instance)
		if err != nil {
			return stripeDisputeAssociation{}, err
		}
		lookup, ok := prov.(stripeChargeLookup)
		if !ok {
			return stripeDisputeAssociation{}, nil
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		event.PaymentIntentID, err = lookup.StripeChargePaymentIntent(lookupCtx, d.ChargeID)
		cancel()
		if err != nil {
			return stripeDisputeAssociation{}, errors.New("stripe charge lookup failed")
		}
	}
	order, err := s.findStripeOrder(ctx, d.ProviderInstanceID, event)
	return stripeDisputeAssociation{providerID: d.ProviderInstanceID, chargeID: d.ChargeID, intentID: event.PaymentIntentID, order: order}, err
}

type StripePaymentException struct {
	ID                 int64     `json:"id"`
	ProviderInstanceID int64     `json:"provider_instance_id"`
	StripeAccount      string    `json:"stripe_account"`
	Livemode           bool      `json:"livemode"`
	StripeEventID      string    `json:"stripe_event_id"`
	PaymentIntentID    string    `json:"payment_intent_id"`
	ChargeID           string    `json:"charge_id"`
	OrderID            *int64    `json:"order_id"`
	ExpectedOrderRef   string    `json:"expected_order_ref"`
	Amount             float64   `json:"amount"`
	Currency           string    `json:"currency"`
	Reason             string    `json:"reason"`
	EventAt            time.Time `json:"event_at"`
	CreatedAt          time.Time `json:"created_at"`
}

func (s *PaymentService) recordStripePaymentException(ctx context.Context, providerID int64, n *payment.PaymentNotification, orderID *int64, reason string) error {
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	event := n.Stripe
	_, err = db.ExecContext(ctx, `INSERT INTO payment_stripe_exceptions
		(provider_instance_id, stripe_account, livemode, stripe_event_id, payment_intent_id, charge_id,
		order_id, expected_order_ref, amount, currency, reason, event_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`,
		providerID, event.Account, event.Livemode, event.EventID, event.PaymentIntentID, event.ChargeID,
		orderID, n.OrderID, n.Amount, n.Metadata["currency"], reason, time.Unix(event.Created, 0).UTC())
	return err
}

func (s *PaymentService) ListStripePaymentExceptions(ctx context.Context, page, pageSize int, reason string, orderID int64) ([]StripePaymentException, int64, error) {
	db, err := s.stripePaymentDB()
	if err != nil {
		return nil, 0, err
	}
	const conditions = ` FROM payment_stripe_exceptions WHERE ($1='' OR reason=$1) AND ($2::bigint=0 OR order_id=$2)`
	var total int64
	if err := db.QueryRowContext(ctx, "SELECT count(*)"+conditions, reason, orderID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, provider_instance_id, stripe_account, livemode, stripe_event_id,
		payment_intent_id, charge_id, order_id, expected_order_ref, amount, currency, reason, event_at, created_at`+
		conditions+" ORDER BY id DESC LIMIT $3 OFFSET $4", reason, orderID, pageSize, (int64(page)-1)*int64(pageSize))
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]StripePaymentException, 0)
	for rows.Next() {
		var item StripePaymentException
		if err := rows.Scan(&item.ID, &item.ProviderInstanceID, &item.StripeAccount, &item.Livemode, &item.StripeEventID, &item.PaymentIntentID,
			&item.ChargeID, &item.OrderID, &item.ExpectedOrderRef, &item.Amount, &item.Currency, &item.Reason, &item.EventAt, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
