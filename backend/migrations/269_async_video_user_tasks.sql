-- Existing orders did not retain the aspect ratio. Never guess historical values.
ALTER TABLE async_video_jobs ADD COLUMN IF NOT EXISTS ratio TEXT
    CHECK (ratio IN ('16:9','9:16','1:1'));
CREATE INDEX IF NOT EXISTS async_video_user_recent_idx
    ON async_video_jobs (user_id, created_at DESC, id DESC);
