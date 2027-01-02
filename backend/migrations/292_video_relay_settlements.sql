-- One job per upstream video task and customer key. No prompts, assets or credentials.
-- Keep ownership even when a key or upstream account is later disabled.
CREATE TABLE IF NOT EXISTS video_relay_settlements (
    api_key_id BIGINT NOT NULL,
    task_id TEXT NOT NULL,
    user_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    snapshot JSONB NOT NULL,
    measured JSONB,
    state TEXT NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending', 'ready', 'billed', 'failed', 'review')),
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '30 seconds',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (api_key_id, task_id)
);
CREATE INDEX IF NOT EXISTS video_relay_settlements_due
    ON video_relay_settlements (next_attempt_at)
    WHERE state IN ('pending', 'ready', 'review');
CREATE INDEX IF NOT EXISTS video_relay_settlements_finished
    ON video_relay_settlements (updated_at)
    WHERE state IN ('billed', 'failed');
