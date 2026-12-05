SET LOCAL lock_timeout = '5s';

ALTER TABLE invoice_requests
    ADD COLUMN IF NOT EXISTS poll_not_before TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ADD COLUMN IF NOT EXISTS poll_failures INTEGER NOT NULL DEFAULT 0 CHECK (poll_failures >= 0);

CREATE INDEX IF NOT EXISTS idx_invoice_requests_provider_poll
    ON invoice_requests (upstream_account, upstream_origin, poll_not_before, id)
    WHERE submission_token <> '' AND status IN ('SUBMITTING', 'QUEUED', 'PENDING', 'UNKNOWN');

CREATE TABLE IF NOT EXISTS invoice_provider_poll_schedule (
    upstream_account VARCHAR(64) PRIMARY KEY,
    next_attempt_at TIMESTAMPTZ NOT NULL
);
