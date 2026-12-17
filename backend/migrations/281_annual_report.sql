-- One campaign is featured at a time. Historical facts and claim keys survive year switches.
CREATE TABLE IF NOT EXISTS annual_report_settings (
 id smallint PRIMARY KEY CHECK (id = 1),
 config jsonb NOT NULL,
 revision bigint NOT NULL DEFAULT 1,
 updated_by bigint,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS annual_report_dates (
 day date PRIMARY KEY,
 samples bigint NOT NULL,
 archived_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS annual_report_daily (
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 day date NOT NULL,
 requests bigint NOT NULL,
 metrics jsonb NOT NULL,
 PRIMARY KEY (user_id,day)
);
CREATE INDEX IF NOT EXISTS annual_report_day ON annual_report_daily(day);
CREATE TABLE IF NOT EXISTS annual_report_queue (
 day date PRIMARY KEY, queued_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS annual_report_visits (
 report_year smallint NOT NULL,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 visits int NOT NULL DEFAULT 1,
 first_seen timestamptz NOT NULL DEFAULT now(),
 completed_at timestamptz,
 shared_at timestamptz,
 share_id uuid UNIQUE,
 poster jsonb,
 PRIMARY KEY (report_year,user_id)
);
CREATE TABLE IF NOT EXISTS annual_report_claims (
 report_year smallint NOT NULL,
 user_id bigint NOT NULL,
 kind text NOT NULL CHECK (kind IN ('view','poster','active')),
 cents bigint NOT NULL CHECK (cents > 0),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (report_year,user_id,kind)
);
CREATE TABLE IF NOT EXISTS annual_report_notices (
 report_year smallint PRIMARY KEY,
 announcement_id bigint NOT NULL
);
CREATE TABLE IF NOT EXISTS annual_report_ranks (
 report_year smallint NOT NULL,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 cohort int NOT NULL,
 pct int NOT NULL,
 PRIMARY KEY (report_year,user_id)
);
