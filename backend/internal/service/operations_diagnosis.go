package service

import (
	"context"
	"time"
)

type OutputReview struct {
	ID      int64     `json:"id"`
	Request string    `json:"request"`
	Model   string    `json:"model"`
	User    int64     `json:"user"`
	Account int64     `json:"account"`
	At      time.Time `json:"at"`
	Input   int64     `json:"input"`
	Cache   int64     `json:"cache"`
	Amount  string    `json:"amount"`
	Cause   string    `json:"cause"`
	Paid    *string   `json:"paid"`
}

// A token counter alone cannot prove a response was empty. Preserve charges and
// surface uncertainty (cache warming, tool calls and cancellations need review).
func (s *OperationsService) OutputReviews(ctx context.Context) ([]OutputReview, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,coalesce(request_id,''),model,user_id,account_id,created_at,input_tokens,cache_read_tokens,actual_cost::text,ops_paid::text,
 CASE WHEN subscription_id IS NOT NULL THEN 'subscription' WHEN cache_creation_tokens>0 THEN 'cache_write'
 WHEN first_token_ms IS NOT NULL THEN 'first_seen' WHEN stream THEN 'no_first_stream' ELSE 'no_output' END
 FROM usage_logs WHERE created_at>now()-interval '24 hours' AND output_tokens=0
 AND COALESCE(image_count,0)=0 AND COALESCE(video_count,0)=0 AND coalesce(billing_mode,'token') IN ('token','')
 ORDER BY created_at DESC,id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []OutputReview{}
	for rows.Next() {
		var v OutputReview
		if err = rows.Scan(&v.ID, &v.Request, &v.Model, &v.User, &v.Account, &v.At, &v.Input, &v.Cache, &v.Amount, &v.Paid, &v.Cause); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
