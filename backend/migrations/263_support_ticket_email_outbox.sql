CREATE TABLE IF NOT EXISTS support_ticket_email_outbox (
    message_id BIGINT PRIMARY KEY REFERENCES support_ticket_messages(id) ON DELETE CASCADE,
    event TEXT NOT NULL CHECK (event IN ('ticket_created', 'user_reply', 'staff_reply')),
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    lease_until TIMESTAMPTZ,
    sent_recipients TEXT[] NOT NULL DEFAULT '{}',
    finished_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS support_ticket_email_outbox_ready_idx
    ON support_ticket_email_outbox (next_attempt_at, message_id)
    WHERE finished_at IS NULL;
