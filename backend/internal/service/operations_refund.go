package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	infra "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

type CorrectionRequest struct {
	GroupID int64     `json:"group_id"`
	UserID  int64     `json:"user_id"`
	Model   string    `json:"model"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Rate    string    `json:"rate"`
	Reason  string    `json:"reason"`
	Preview string    `json:"preview"`
}
type CorrectionLine struct {
	ID      int64  `json:"id"`
	UserID  int64  `json:"user_id"`
	Key     int64  `json:"key"`
	Request string `json:"request"`
	Paid    string `json:"paid"`
	Refund  string `json:"refund"`
	Quota   string `json:"quota"`
}
type CorrectionPlan struct {
	Preview string           `json:"preview"`
	Lines   []CorrectionLine `json:"lines"`
	Total   string           `json:"total"`
	Skipped int              `json:"skipped"`
	Applied bool             `json:"applied"`
}

// Correct a mistaken final multiplier. Do not use today's price for an old invoice.
// Only a balance debit recorded at commit is evidence. In particular, a usage row
// alone may have been written after a failed debit, or in simple mode.
func (s *OperationsService) CorrectPrices(ctx context.Context, actor int64, req CorrectionRequest, apply bool) (*CorrectionPlan, error) {
	rate, e := decimal.NewFromString(req.Rate)
	req.Reason = strings.TrimSpace(req.Reason)
	if actor <= 0 || req.GroupID <= 0 || req.UserID < 0 || req.Model == "" || len(req.Model) > 256 || req.Reason == "" || len(req.Reason) > 250 || !req.To.After(req.From) || req.To.Sub(req.From) > 31*24*time.Hour || req.From.IsZero() || len(req.Rate) > 18 || strings.ContainsAny(req.Rate, "eE") || e != nil || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(10000)) || rate.Exponent() < -8 {
		return nil, infra.BadRequest("INVALID_CORRECTION", "Select a group, model, interval up to 31 days, rate and reason")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: !apply})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT l.id,l.user_id,l.api_key_id,l.request_id,l.ops_paid::text,
  (l.ops_paid-round(l.total_cost*$6::numeric,8))::text,COALESCE(l.ops_key_debit,0)::text,
  (l.ops_paid=round(l.actual_cost,8) AND l.total_cost>0 AND l.billing_type=0 AND l.subscription_id IS NULL
  AND coalesce(l.image_count,0)=0 AND COALESCE(l.video_count,0)=0 AND coalesce(l.billing_mode,'token') IN ('token','')
  AND NOT EXISTS(SELECT 1 FROM user_trial_credit_balances t WHERE t.user_id=l.user_id)
  AND NOT EXISTS(SELECT 1 FROM ops_price_corrections p WHERE p.usage_id=l.id)
  AND u.deleted_at IS NULL AND k.user_id=u.id AND k.deleted_at IS NULL) IS TRUE
 FROM usage_logs l JOIN users u ON u.id=l.user_id JOIN api_keys k ON k.id=l.api_key_id
 WHERE l.group_id=$1 AND l.model=$2 AND l.created_at>=$3 AND l.created_at<$4 AND ($5::bigint=0 OR l.user_id=$5)
 ORDER BY l.user_id,l.api_key_id,l.id LIMIT 1001`, req.GroupID, req.Model, req.From, req.To, req.UserID, req.Rate)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	plan := &CorrectionPlan{Lines: []CorrectionLine{}}
	sum := decimal.Zero
	for rows.Next() {
		var item CorrectionLine
		var paid, refund, request *string
		var quota string
		var valid bool
		if err = rows.Scan(&item.ID, &item.UserID, &item.Key, &request, &paid, &refund, &quota, &valid); err != nil {
			return nil, err
		}
		if plan.Skipped+len(plan.Lines) >= 1000 {
			return nil, infra.BadRequest("NARROW_CORRECTION", "Over 1000 rows. Narrow the interval")
		}
		if !valid || paid == nil || request == nil || refund == nil || *request == "" {
			plan.Skipped++
			continue
		}
		diff, err := decimal.NewFromString(*refund)
		if err != nil {
			return nil, err
		}
		q, err := decimal.NewFromString(quota)
		if err != nil {
			return nil, err
		}
		if !diff.IsPositive() {
			plan.Skipped++
			continue
		}
		item.Paid = *paid
		item.Request = *request
		item.Refund = diff.StringFixed(8)
		item.Quota = decimal.Min(diff, q).StringFixed(8)
		sum = sum.Add(diff)
		plan.Lines = append(plan.Lines, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	plan.Total = sum.StringFixed(8)
	expected := req.Preview
	req.Preview = ""
	encoded, err := json.Marshal([]any{actor, req, plan})
	if err != nil {
		return nil, err
	}
	plan.Preview = fmt.Sprintf("%x", sha256.Sum256(encoded))
	if !apply {
		return plan, nil
	}
	if plan.Preview != expected || len(plan.Lines) == 0 {
		return nil, infra.Conflict("STALE_PREVIEW", "Nothing to apply or preview changed")
	}
	// Hold user/key locks in ascending order. Any concurrent correction conflicts
	// with the unique receipt, rolling back the entire batch.
	for _, v := range plan.Lines {
		_, err = tx.ExecContext(ctx, `INSERT INTO ops_price_corrections(usage_id,user_id,api_key_id,request_id,operator_id,batch,reason,paid,refund,quota_credit)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, v.ID, v.UserID, v.Key, v.Request, actor, plan.Preview, req.Reason, v.Paid, v.Refund, v.Quota)
		if err != nil {
			return nil, err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `UPDATE users SET balance=balance+$1,updated_at=now() WHERE id=$2 AND deleted_at IS NULL RETURNING id`, v.Refund, v.UserID).Scan(&id)
		if err != nil {
			return nil, err
		}
		if v.Quota != "0.00000000" {
			err = tx.QueryRowContext(ctx, `UPDATE api_keys SET quota_used=quota_used-$1,status=CASE WHEN status='quota_exhausted' AND quota>0 AND quota_used-$1<quota THEN 'active' ELSE status END,updated_at=now()
    WHERE id=$2 AND user_id=$3 AND deleted_at IS NULL AND quota_used>=$1 RETURNING id`, v.Quota, v.Key, v.UserID).Scan(&id)
			if err != nil {
				return nil, infra.Conflict("QUOTA_CHANGED", "Key quota changed; review the original charge")
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	plan.Applied = true
	return plan, nil
}

type MoneyEntry struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Item    string    `json:"item"`
	Amount  string    `json:"amount"`
	Actor   int64     `json:"actor,omitempty"`
	Details string    `json:"details,omitempty"`
}

func (s *OperationsService) Corrections(ctx context.Context, user int64) ([]MoneyEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT created_at,request_id,refund::text,operator_id,reason FROM ops_price_corrections WHERE ($1::bigint=0 OR user_id=$1) ORDER BY created_at DESC LIMIT 100`, user)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	entries := []MoneyEntry{}
	for rows.Next() {
		v := MoneyEntry{Kind: "correction"}
		if err = rows.Scan(&v.At, &v.Item, &v.Amount, &v.Actor, &v.Details); err != nil {
			return nil, err
		}
		if user != 0 {
			v.Actor = 0
			v.Details = ""
		}
		entries = append(entries, v)
	}
	return entries, rows.Err()
}
