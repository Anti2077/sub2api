-- One durable submission per client key and idempotency token. Never persist
-- prompts, reference images, API keys or raw upstream responses here.
CREATE TABLE IF NOT EXISTS async_video_jobs (
    id VARCHAR(64) PRIMARY KEY,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    account_fingerprint CHAR(64) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    model VARCHAR(128) NOT NULL,
    resolution TEXT NOT NULL CHECK (resolution IN ('480p','720p','1080p')),
    seconds INTEGER NOT NULL CHECK (seconds BETWEEN 1 AND 60),
    unit TEXT NOT NULL CHECK (unit IN ('request','second')),
    base_cost NUMERIC(20,8) NOT NULL CHECK (base_cost > 0),
    charge NUMERIC(20,8) NOT NULL CHECK (charge > 0),
    purchase NUMERIC(20,8) NOT NULL CHECK (purchase > 0),
    multiplier NUMERIC(20,10) NOT NULL CHECK (multiplier > 0),
    status TEXT NOT NULL CHECK (status IN ('submitting','queued','in_progress','unknown','completed','failed')),
    upstream_id VARCHAR(256),
    result_ciphertext TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    poll_after TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    UNIQUE (api_key_id, idempotency_key),
    CHECK (status NOT IN ('queued','in_progress','completed') OR upstream_id IS NOT NULL),
    CHECK ((status = 'completed') = (result_ciphertext IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS async_video_due_idx ON async_video_jobs (poll_after) WHERE poll_after IS NOT NULL;
CREATE INDEX IF NOT EXISTS async_video_active_account_idx ON async_video_jobs (account_id) WHERE status NOT IN ('completed','failed');
CREATE INDEX IF NOT EXISTS async_video_active_key_idx ON async_video_jobs (api_key_id) WHERE status NOT IN ('completed','failed');
CREATE UNIQUE INDEX IF NOT EXISTS async_video_provider_job_idx ON async_video_jobs (account_id,upstream_id) WHERE upstream_id IS NOT NULL;
