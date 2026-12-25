-- Stop ticket workers before reverting. Keep the diagnostic queue intact.
UPDATE support_tickets SET ai_due_at = NULL WHERE ai_route = 'pending' AND ai_state = 'off';
ALTER TABLE support_tickets DROP COLUMN IF EXISTS ai_route;
DELETE FROM settings WHERE key = 'support_ticket_ai_routing';
