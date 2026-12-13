-- Opt in per conversation. Historical tickets stay with the human team.
ALTER TABLE support_tickets
    ADD COLUMN ai_state TEXT NOT NULL DEFAULT 'off' CHECK (ai_state IN ('off','pending','replied','human')),
    ADD COLUMN ai_due_at TIMESTAMPTZ,
    ADD COLUMN ai_attempts INTEGER NOT NULL DEFAULT 0;

CREATE INDEX support_tickets_ai_due_idx ON support_tickets (ai_due_at, id)
    WHERE ai_state = 'pending' AND status = 'open';

ALTER TABLE support_ticket_messages
    DROP CONSTRAINT support_ticket_messages_role_check,
    ADD CONSTRAINT support_ticket_messages_role_check CHECK (role IN ('user','staff','ai'));

ALTER TABLE support_ticket_email_outbox
    DROP CONSTRAINT support_ticket_email_outbox_event_check,
    ADD CONSTRAINT support_ticket_email_outbox_event_check CHECK (event IN ('ticket_created','user_reply','staff_reply','ai_reply'));

-- Bound paid completions per owner, including concurrent conversations on other nodes.
CREATE TABLE support_ticket_ai_limits (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    minute_start TIMESTAMPTZ NOT NULL,
    day_start TIMESTAMPTZ NOT NULL,
    minute_count INTEGER NOT NULL,
    day_count INTEGER NOT NULL
);
