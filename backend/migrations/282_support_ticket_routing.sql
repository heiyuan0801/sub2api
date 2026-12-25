-- Existing tickets have no routing consent and never enter this queue.
ALTER TABLE support_tickets ADD COLUMN ai_route TEXT NOT NULL DEFAULT ''
    CHECK (ai_route IN ('', 'pending', 'billing', 'engineering', 'failed'));

CREATE INDEX support_tickets_routing_due_idx ON support_tickets (ai_due_at, id)
    WHERE ai_route = 'pending' AND status = 'open';
