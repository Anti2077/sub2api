-- Reconciliation only. A missing acknowledgement does not imply zero spend.
CREATE TABLE IF NOT EXISTS image_purchase_receipts (
    request_id text PRIMARY KEY,
    user_id bigint NOT NULL,
    api_key_id bigint NOT NULL,
    group_id bigint NOT NULL,
    account_id bigint NOT NULL,
    token_hash text NOT NULL,
    model text NOT NULL,
    requested_size text NOT NULL,
    upstream_id text,
    purchase_cny numeric(20,8) CHECK (purchase_cny >= 0),
    upstream_expires_at bigint CHECK (upstream_expires_at > 0),
    output_width integer,
    output_height integer,
    state text NOT NULL CHECK (state IN ('submitting','acknowledged','unknown','timeout','invalid_result','download_failed','size_mismatch','validated')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, token_hash)
);
CREATE INDEX IF NOT EXISTS image_purchase_lookup ON image_purchase_receipts (account_id, upstream_id);
