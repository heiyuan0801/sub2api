-- Export the receipts before rollback. Preserve replay protection on re-upgrade.
DROP TABLE IF EXISTS upstream_asset_samples;
-- Archive payment proof rather than discard it.
ALTER TABLE IF EXISTS bepusdt_receipts RENAME TO bepusdt_receipts_archive;
