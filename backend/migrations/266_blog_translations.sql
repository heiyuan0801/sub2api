ALTER TABLE blog_posts ADD COLUMN locale TEXT NOT NULL DEFAULT '';
ALTER TABLE blog_publications ADD COLUMN locale TEXT NOT NULL DEFAULT '';

CREATE TABLE blog_translations (
    post_id BIGINT NOT NULL REFERENCES blog_posts(id) ON DELETE CASCADE,
    locale TEXT NOT NULL,
    slug VARCHAR(96) UNIQUE,
    source_hash TEXT NOT NULL,
    title VARCHAR(160) NOT NULL DEFAULT '',
    description VARCHAR(320) NOT NULL DEFAULT '',
    markdown TEXT NOT NULL DEFAULT '',
    image_ids UUID[] NOT NULL DEFAULT '{}',
    state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'ready', 'failed', 'stale')),
    last_error TEXT NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    claim_token UUID,
    lease_until TIMESTAMPTZ,
    PRIMARY KEY (post_id, locale)
);

CREATE INDEX blog_translations_queue_idx ON blog_translations (next_attempt_at, post_id, locale)
    WHERE state IN ('queued', 'running');

-- Hold the live revision independently while a fresh translation is being generated.
CREATE TABLE blog_translation_publications (
    post_id BIGINT NOT NULL REFERENCES blog_publications(post_id) ON DELETE CASCADE,
    locale TEXT NOT NULL,
    slug VARCHAR(96) NOT NULL UNIQUE,
    title VARCHAR(160) NOT NULL,
    description VARCHAR(320) NOT NULL,
    markdown TEXT NOT NULL,
    image_ids UUID[] NOT NULL,
    PRIMARY KEY (post_id, locale)
);
