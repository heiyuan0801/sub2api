-- Offline rollback for an unused installation only. Never delete keys,
-- assigned addresses, deposits or signed transactions during a downgrade.
BEGIN;
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM settings WHERE key LIKE 'crypto.%')
 OR EXISTS (SELECT 1 FROM crypto_address_pool)
 OR EXISTS (SELECT 1 FROM deposit_addresses)
 OR EXISTS (SELECT 1 FROM deposit_transactions)
 OR EXISTS (SELECT 1 FROM sweep_records)
 OR EXISTS (SELECT 1 FROM crypto_shared_orders)
 OR EXISTS (SELECT 1 FROM crypto_signer_audit)
 THEN RAISE EXCEPTION 'Crypto state exists. Keep tables, disable the worker and roll back the binary only.';
 END IF;
END $$;
DROP TABLE crypto_shared_orders, crypto_signer_audit, crypto_scan_cursors, sweep_records, deposit_transactions, deposit_addresses, crypto_address_pool;
DO $$
BEGIN
 IF to_regclass('schema_migrations') IS NOT NULL THEN
    DELETE FROM schema_migrations WHERE filename IN (
        '284a_crypto_deposit.sql',
        '284b_crypto_signer_audit.sql',
        '284c_crypto_deposit_reason.sql',
        '284d_crypto_deposit_retry_clock.sql',
        '284e_crypto_sweep_jobs.sql',
        '284f_crypto_deposit_dead_letter.sql',
        '284g_crypto_deposit_native_price.sql',
        '284h_crypto_deposit_address_rotate.sql',
        '284i_crypto_signer_audit_actor.sql',
        '284j_crypto_deposit_instant_credit.sql',
        '284k_crypto_shared_orders.sql',
        '284l_crypto_address_pool_forwarder_mode.sql',
        '284m_deposit_addresses_legacy_status.sql',
        '284n_sweep_records_forwarder_gas_payer_check.sql'
    );
 END IF;
END $$;
COMMIT;
