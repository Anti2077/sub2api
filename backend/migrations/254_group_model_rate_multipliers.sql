-- NULL and {} both mean inherit. No price or routing data is rewritten.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS model_rate_multipliers JSONB;
