-- Adapted from kiss-kedaya/sub2api 264_crypto_deposit_reason.sql (LGPL-3.0).
-- Deposit ledger: record why a transfer was not credited (below minimum,
-- above the per-deposit maximum, or an unassigned address) so the depositor
-- and the operator see the cause instead of a bare "ignored" badge.
ALTER TABLE deposit_transactions ADD COLUMN IF NOT EXISTS reason TEXT NOT NULL DEFAULT '';
