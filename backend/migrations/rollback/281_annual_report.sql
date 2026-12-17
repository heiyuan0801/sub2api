-- Disable the campaign and export the claim ledger before rollback.
-- Preserve paid grants to prevent double payouts after a subsequent upgrade.
DROP TABLE IF EXISTS annual_report_ranks, annual_report_visits, annual_report_queue, annual_report_daily,
 annual_report_dates, annual_report_settings;
-- Keep annual_report_claims and annual_report_notices as idempotency records.
