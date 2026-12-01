CREATE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_payment_trade_no_idx
    ON payment_orders (payment_trade_no) WHERE payment_trade_no <> '';
