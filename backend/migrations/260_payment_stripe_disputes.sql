CREATE TABLE payment_stripe_disputes (
    id BIGSERIAL PRIMARY KEY,
    provider_instance_id BIGINT NOT NULL,
    verified_provider_ids BIGINT[] NOT NULL DEFAULT '{}',
    stripe_account TEXT NOT NULL DEFAULT '',
    livemode BOOLEAN NOT NULL,
    stripe_dispute_id TEXT NOT NULL,
    charge_id TEXT NOT NULL,
    payment_intent_id TEXT NOT NULL DEFAULT '',
    order_id BIGINT,
    user_id BIGINT,
    status TEXT NOT NULL,
    status_event_type TEXT NOT NULL,
    restriction_override TEXT NOT NULL DEFAULT '' CHECK (restriction_override IN ('', 'release', 'restrict')),
    restricted BOOLEAN NOT NULL DEFAULT FALSE,
    amount BIGINT NOT NULL,
    currency TEXT NOT NULL,
    reason TEXT NOT NULL,
    last_event_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    alert_status TEXT NOT NULL DEFAULT 'pending' CHECK (alert_status IN ('pending', 'sent', 'failed')),
    alert_attempts INTEGER NOT NULL DEFAULT 0,
    alert_generation INTEGER NOT NULL DEFAULT 1,
    alert_next_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    alert_lease_until TIMESTAMPTZ,
    alert_sent_recipients TEXT[] NOT NULL DEFAULT '{}',
    alert_error TEXT NOT NULL DEFAULT '',
    match_next_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_instance_id, stripe_account, livemode, stripe_dispute_id),
    CHECK ((order_id IS NULL) = (user_id IS NULL)),
    CHECK (NOT restricted OR user_id IS NOT NULL)
);

CREATE INDEX payment_stripe_disputes_restriction_idx ON payment_stripe_disputes (user_id) WHERE restricted;
CREATE INDEX payment_stripe_disputes_intent_idx ON payment_stripe_disputes (provider_instance_id, payment_intent_id) WHERE order_id IS NULL;
CREATE INDEX payment_stripe_disputes_rematch_idx ON payment_stripe_disputes (match_next_at, id)
    WHERE order_id IS NULL AND stripe_account = '';
CREATE INDEX payment_stripe_disputes_alert_idx ON payment_stripe_disputes (alert_next_at, id) WHERE alert_status <> 'sent';

CREATE TABLE payment_stripe_charges (
    provider_instance_id BIGINT NOT NULL,
    livemode BOOLEAN NOT NULL,
    charge_id TEXT NOT NULL,
    payment_intent_id TEXT NOT NULL,
    PRIMARY KEY (provider_instance_id, livemode, charge_id)
);

CREATE TABLE payment_stripe_dispute_events (
    dispute_id BIGINT NOT NULL REFERENCES payment_stripe_disputes(id),
    stripe_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    status TEXT NOT NULL,
    charge_id TEXT NOT NULL,
    payment_intent_id TEXT NOT NULL DEFAULT '',
    event_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    applied BOOLEAN NOT NULL,
    PRIMARY KEY (dispute_id, stripe_event_id)
);

CREATE TABLE payment_stripe_dispute_actions (
    id BIGSERIAL PRIMARY KEY,
    dispute_id BIGINT NOT NULL REFERENCES payment_stripe_disputes(id),
    actor_id BIGINT NOT NULL,
    action TEXT NOT NULL,
    reason TEXT NOT NULL,
    restricted_before BOOLEAN NOT NULL,
    restricted_after BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX payment_stripe_dispute_actions_dispute_idx ON payment_stripe_dispute_actions (dispute_id, id DESC);

CREATE TABLE payment_stripe_exceptions (
    id BIGSERIAL PRIMARY KEY,
    provider_instance_id BIGINT NOT NULL,
    stripe_account TEXT NOT NULL DEFAULT '',
    livemode BOOLEAN NOT NULL,
    stripe_event_id TEXT NOT NULL,
    payment_intent_id TEXT NOT NULL,
    charge_id TEXT NOT NULL DEFAULT '',
    order_id BIGINT,
    expected_order_ref TEXT NOT NULL DEFAULT '',
    amount DOUBLE PRECISION NOT NULL,
    currency TEXT NOT NULL,
    reason TEXT NOT NULL,
    event_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_instance_id, stripe_account, livemode, stripe_event_id)
);

CREATE TABLE payment_stripe_refund_receipts (
    attempt_id TEXT PRIMARY KEY,
    order_id BIGINT NOT NULL,
    stripe_refund_id TEXT NOT NULL UNIQUE
);
