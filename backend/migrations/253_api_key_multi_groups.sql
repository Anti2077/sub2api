-- Additive: old keys retain their original single-group behavior.
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS group_ids JSONB NOT NULL DEFAULT '[]'::jsonb;
