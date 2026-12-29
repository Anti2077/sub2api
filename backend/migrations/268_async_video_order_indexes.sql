CREATE INDEX IF NOT EXISTS async_video_recent_idx ON async_video_jobs (created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS async_video_status_recent_idx ON async_video_jobs (status,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS async_video_request_idx ON async_video_jobs (idempotency_key);
CREATE INDEX IF NOT EXISTS async_video_active_user_idx ON async_video_jobs (user_id) WHERE status NOT IN ('completed','failed');
