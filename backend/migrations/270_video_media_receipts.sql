-- Older jobs retain the existing storage policy. Pin the origin policy on
-- reservation so credential changes cannot widen access to earlier media.
ALTER TABLE async_video_jobs
    ADD COLUMN IF NOT EXISTS mono_media BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS media_expires_at BIGINT CHECK (media_expires_at > 0),
    ADD COLUMN IF NOT EXISTS vendor_resolved_model VARCHAR(128),
    ADD COLUMN IF NOT EXISTS vendor_refund_cny NUMERIC(20,8) CHECK (vendor_refund_cny > 0);
