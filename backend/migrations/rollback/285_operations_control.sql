-- Do not discard money correction evidence. Revert the application only after a refund.
DO $$ BEGIN IF EXISTS(SELECT 1 FROM ops_quality WHERE blocked) THEN RAISE EXCEPTION 'Remove model blocks before rollback'; END IF; IF EXISTS(SELECT 1 FROM ops_price_corrections) THEN RAISE EXCEPTION 'Keep corrections for audit and idempotency'; END IF; END $$;
DROP TABLE IF EXISTS ops_balance_alerts, ops_quality_events, ops_quality, ops_price_corrections;
ALTER TABLE usage_logs DROP COLUMN IF EXISTS ops_paid, DROP COLUMN IF EXISTS ops_key_debit;
