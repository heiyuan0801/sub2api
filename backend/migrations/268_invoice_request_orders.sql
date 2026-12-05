SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS invoice_request_orders (
    id                    BIGSERIAL PRIMARY KEY,
    invoice_request_id    BIGINT NOT NULL REFERENCES invoice_requests(id) ON DELETE CASCADE,
    payment_order_id      BIGINT NOT NULL REFERENCES payment_orders(id),
    user_id               BIGINT NOT NULL,
    order_out_trade_no    VARCHAR(64) NOT NULL DEFAULT '',
    order_type            VARCHAR(20) NOT NULL DEFAULT 'balance',
    order_pay_amount_cny  NUMERIC(20, 2) NOT NULL CHECK (order_pay_amount_cny >= 0.01),
    order_credited_amount NUMERIC(20, 8) NOT NULL DEFAULT 0,
    active                BOOLEAN NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_invoice_request_orders_active_order
    ON invoice_request_orders (payment_order_id)
    WHERE active = TRUE;

CREATE UNIQUE INDEX IF NOT EXISTS uq_invoice_request_orders_req_order
    ON invoice_request_orders (invoice_request_id, payment_order_id);

CREATE INDEX IF NOT EXISTS idx_invoice_request_orders_req
    ON invoice_request_orders (invoice_request_id);

CREATE INDEX IF NOT EXISTS idx_invoice_request_orders_user_active
    ON invoice_request_orders (user_id, payment_order_id)
    WHERE active = TRUE;

CREATE INDEX IF NOT EXISTS idx_invoice_request_orders_trade_no
    ON invoice_request_orders (order_out_trade_no);

CREATE INDEX IF NOT EXISTS idx_invoice_payment_disputes_order
    ON payment_stripe_disputes (order_id)
    WHERE restricted OR status IN ('needs_response', 'under_review', 'lost', 'charge_refunded');

-- Run at the order update, including paths which bypass the refund quote.
-- Invoice placement also holds this payment row's lock until its link commits.
CREATE OR REPLACE FUNCTION protect_payment_refund_from_active_invoice()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM invoice_request_orders
        WHERE payment_order_id = NEW.id AND active
    ) THEN
        RAISE EXCEPTION 'payment order has an active invoice application'
            USING ERRCODE = '23514', CONSTRAINT = 'payment_order_active_invoice_refund_guard';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER payment_order_active_invoice_refund_guard
    BEFORE UPDATE OF status, refund_amount, refund_at ON payment_orders
    FOR EACH ROW
    WHEN (
        (NEW.status IS DISTINCT FROM OLD.status AND NEW.status IN (
            'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING', 'REFUNDED', 'PARTIALLY_REFUNDED'
        ))
        OR NEW.refund_amount > OLD.refund_amount
        OR (NEW.refund_at IS NOT NULL AND NEW.refund_at IS DISTINCT FROM OLD.refund_at)
    )
    EXECUTE FUNCTION protect_payment_refund_from_active_invoice();
