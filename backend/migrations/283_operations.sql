-- Evidence comes exclusively from merchant-confirmed transactions. A hash
-- cannot be attributed to a second order even if two callbacks race.
ALTER TABLE IF EXISTS bepusdt_receipts_archive RENAME TO bepusdt_receipts;
CREATE TABLE IF NOT EXISTS bepusdt_receipts (
    order_id BIGINT PRIMARY KEY REFERENCES payment_orders(id) ON DELETE CASCADE,
    tx_id TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS upstream_asset_samples (
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    bucket TIMESTAMPTZ NOT NULL,
    amount NUMERIC(28,10) NOT NULL,
    unit TEXT NOT NULL,
    rate NUMERIC(24,10),
    PRIMARY KEY(account_id, bucket)
);
CREATE INDEX IF NOT EXISTS upstream_asset_samples_time ON upstream_asset_samples(bucket);
