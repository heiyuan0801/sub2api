package service

import (
	"context"
	"fmt"
	"strings"
)

func (s *InvoiceService) Get(ctx context.Context, userID, id int64) (*InvoiceRequest, error) {
	if userID > 0 {
		if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
			return nil, err
		}
		if _, err := s.invoiceConfigForUser(ctx, userID); err != nil {
			return nil, err
		}
	}
	req, err := scanInvoice(s.db.QueryRowContext(ctx, "SELECT "+invoiceColumns+
		" FROM invoice_requests WHERE id = $1 AND ($2 = 0 OR user_id = $2)", id, userID))
	if err != nil {
		return nil, err
	}
	if err := attachInvoiceOrders(ctx, s.db, []*InvoiceRequest{req}); err != nil {
		return nil, err
	}
	if userID == 0 {
		if err := attachInvoiceAudits(ctx, s.db, req); err != nil {
			return nil, err
		}
	} else {
		hideInvoiceInternals(req)
	}
	return req, nil
}

func hideInvoiceInternals(req *InvoiceRequest) {
	req.userView = true
	req.UpstreamSnapshot = nil
	req.UpstreamOrigin = ""
	req.LastError = ""
}

func (s *InvoiceService) List(ctx context.Context, userID int64, params InvoiceListFilter) (*InvoiceListResult, error) {
	if userID > 0 {
		if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
			return nil, err
		}
		if _, err := s.invoiceConfigForUser(ctx, userID); err != nil {
			return nil, err
		}
		params.UserID = userID
	}
	params.Page = max(params.Page, 1)
	if params.PageSize <= 0 {
		params.PageSize = 20
	}
	params.PageSize = min(params.PageSize, 100)
	if params.Page > 1_000_000 {
		params.Page = 1_000_000
	}
	where := []string{"TRUE"}
	args := make([]any, 0, 14)
	add := func(clause string, arg any) {
		args = append(args, arg)
		where = append(where, strings.ReplaceAll(clause, "?", fmt.Sprintf("$%d", len(args))))
	}
	if params.UserID > 0 {
		add("r.user_id = ?", params.UserID)
	}
	for _, filter := range []struct{ value, clause string }{
		{strings.ToUpper(params.Status), "r.status = ?"},
		{strings.ToUpper(params.UpstreamStatus), "r.upstream_status = ?"},
		{strings.ToLower(params.Category), "r.category = ?"},
		{params.InvoiceNo, "strpos(lower(r.invoice_no), lower(?)) > 0"},
		{params.BuyerName, "strpos(lower(r.buyer_name), lower(?)) > 0"},
		{params.UserEmail, "strpos(lower(r.user_email), lower(?)) > 0"},
		{params.OrderNo, `EXISTS (SELECT 1 FROM invoice_request_orders o WHERE o.invoice_request_id = r.id
			AND (strpos(lower(o.order_out_trade_no), lower(?)) > 0 OR o.payment_order_id::text = ?))`},
		{params.Search, `(strpos(lower(r.invoice_no), lower(?)) > 0 OR strpos(lower(r.user_email), lower(?)) > 0
			OR strpos(lower(r.buyer_name), lower(?)) > 0 OR r.user_id::text = ?
			OR EXISTS (SELECT 1 FROM invoice_request_orders o WHERE o.invoice_request_id = r.id
			AND (strpos(lower(o.order_out_trade_no), lower(?)) > 0 OR o.payment_order_id::text = ?)))`},
	} {
		if value := strings.TrimSpace(filter.value); value != "" {
			add(filter.clause, value)
		}
	}
	if params.Downloadable != nil {
		add("r.downloadable = ?", *params.Downloadable)
	}
	if params.From != nil {
		add("r.created_at >= ?", *params.From)
	}
	if params.To != nil {
		add("r.created_at < ?", *params.To)
	}
	result := &InvoiceListResult{Items: []InvoiceRequest{}, Page: params.Page, PageSize: params.PageSize}
	filterSQL := " FROM invoice_requests r WHERE " + strings.Join(where, " AND ")
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+filterSQL, args...).Scan(&result.Total); err != nil {
		return nil, err
	}
	offset := (params.Page - 1) * params.PageSize
	query := "SELECT " + invoiceColumns + filterSQL + " ORDER BY created_at DESC, id DESC" +
		fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := s.db.QueryContext(ctx, query, append(args, params.PageSize, offset)...)
	if err != nil {
		return nil, err
	}
	var requests []*InvoiceRequest
	for rows.Next() {
		req, err := scanInvoice(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		requests = append(requests, req)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := attachInvoiceOrders(ctx, s.db, requests); err != nil {
		return nil, err
	}
	for _, req := range requests {
		req.UpstreamSnapshot = nil
		if userID > 0 {
			hideInvoiceInternals(req)
		}
		result.Items = append(result.Items, *req)
	}
	return result, nil
}

func (s *InvoiceService) Overview(ctx context.Context) (*InvoiceOverview, error) {
	var result InvoiceOverview
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE status = 'PENDING_REVIEW'),
			COUNT(*) FILTER (WHERE status IN ('SUBMITTING','QUEUED','PENDING','UNKNOWN')),
			COUNT(*) FILTER (WHERE status = 'COMPLETED' AND red_flush_status <> 'COMPLETED'),
			COUNT(*) FILTER (WHERE status IN ('REJECTED','CANCELLED') OR red_flush_status = 'COMPLETED'),
			COUNT(*), COUNT(*) FILTER (WHERE fee_refunded),
			COALESCE(SUM(fee_balance_amount) FILTER (WHERE fee_refunded), 0),
			COALESCE(SUM(fee_balance_amount) FILTER (WHERE fee_deducted AND NOT fee_refunded AND status = 'COMPLETED'), 0),
			COALESCE(SUM(fee_balance_amount) FILTER (WHERE fee_deducted AND NOT fee_refunded AND status <> 'COMPLETED'), 0),
			MAX(last_synced_at),
			COALESCE((SELECT last_error FROM invoice_requests WHERE last_error <> '' ORDER BY updated_at DESC LIMIT 1), '')
		FROM invoice_requests`).Scan(
		&result.PendingReview, &result.Processing, &result.Completed, &result.RejectedCancelled, &result.TotalCount,
		&result.RefundedCount, &result.RefundedTotal, &result.RetainedFeeBalance, &result.PendingFeeBalance,
		&result.LastSyncedAt, &result.LastError)
	return &result, err
}
