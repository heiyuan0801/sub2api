-- Nullable proof distinguishes verified balance settlement from unbilled or historical logs.
SET LOCAL lock_timeout='5s';
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS ops_paid numeric(20,8),
                       ADD COLUMN IF NOT EXISTS ops_key_debit numeric(20,8);
CREATE TABLE IF NOT EXISTS ops_price_corrections (
 usage_id bigint PRIMARY KEY, user_id bigint NOT NULL, api_key_id bigint NOT NULL, request_id text NOT NULL,
 operator_id bigint NOT NULL, batch text NOT NULL, reason text NOT NULL,
 paid numeric(20,8) NOT NULL, refund numeric(20,8) NOT NULL CHECK (refund>0 AND refund<=paid),
 quota_credit numeric(20,8) NOT NULL CHECK(quota_credit>=0 AND quota_credit<=refund),
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(api_key_id,request_id)
);
CREATE INDEX IF NOT EXISTS ops_correction_user ON ops_price_corrections(user_id,created_at DESC);
CREATE TABLE IF NOT EXISTS ops_quality (
 account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, model text NOT NULL,
 interval_minutes integer NOT NULL CHECK(interval_minutes BETWEEN 10 AND 1440),
 fail_limit integer NOT NULL CHECK(fail_limit BETWEEN 2 AND 10),
 pass_limit integer NOT NULL CHECK(pass_limit BETWEEN 1 AND 10),
 isolate boolean NOT NULL DEFAULT false, blocked boolean NOT NULL DEFAULT false,
 failures int NOT NULL DEFAULT 0, successes int NOT NULL DEFAULT 0,
 verdict text NOT NULL DEFAULT 'waiting', latency_ms bigint, tested_at timestamptz,
 due timestamptz NOT NULL DEFAULT now(), revision bigint NOT NULL DEFAULT 1,
 PRIMARY KEY(account_id,model)
);
CREATE TABLE IF NOT EXISTS ops_quality_events (
 id bigserial PRIMARY KEY, account_id bigint NOT NULL, model text NOT NULL,
 verdict text NOT NULL, blocked boolean NOT NULL, latency_ms bigint, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ops_quality_time ON ops_quality_events(created_at DESC);
CREATE TABLE IF NOT EXISTS ops_balance_alerts (
 account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE PRIMARY KEY,
 threshold numeric(20,8) NOT NULL CHECK(threshold>0), email text NOT NULL,
 low boolean NOT NULL DEFAULT false, pending boolean NOT NULL DEFAULT false,
 sampled_at timestamptz, notified_at timestamptz, next_attempt timestamptz NOT NULL DEFAULT now()
);
