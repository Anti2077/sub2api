-- Explicit opt-in only. Installing this migration never starts a projection or
-- asserts that historical income, procurement evidence or cash is complete.
CREATE TABLE IF NOT EXISTS operating_ledger_runtime (
 id INTEGER PRIMARY KEY CHECK(id=1),
 status TEXT NOT NULL DEFAULT 'inactive' CHECK(status IN ('inactive','active','paused')),
 activation_id UUID UNIQUE, activated_at TIMESTAMPTZ,
 policy TEXT NOT NULL DEFAULT 'shadow_fifo_v1' CHECK(policy='shadow_fifo_v1'),
 last_wallet_id BIGINT NOT NULL DEFAULT 0,
 last_attempt_at TIMESTAMPTZ, last_success_at TIMESTAMPTZ,
 CHECK((activation_id IS NULL)=(activated_at IS NULL)),
 CHECK(status='inactive' OR activation_id IS NOT NULL)
);
INSERT INTO operating_ledger_runtime(id) VALUES(1) ON CONFLICT DO NOTHING;
INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('runtime','1') ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS operating_ledger_activation_wallets (
 activation_id UUID NOT NULL, user_id BIGINT NOT NULL, event_seq BIGINT NOT NULL,
 available NUMERIC(38,10) NOT NULL, frozen NUMERIC(38,10) NOT NULL,
 observed_at TIMESTAMPTZ NOT NULL, PRIMARY KEY(activation_id,user_id)
);
DROP TRIGGER IF EXISTS ledger_activation_immutable ON operating_ledger_activation_wallets;
CREATE TRIGGER ledger_activation_immutable BEFORE UPDATE OR DELETE ON operating_ledger_activation_wallets
 FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE TABLE IF NOT EXISTS operating_ledger_projection_failures (
 user_id BIGINT PRIMARY KEY, code TEXT NOT NULL CHECK(code='LEDGER_PROJECTION_FAILED'),
 observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS operating_ledger_pending_wallets
 ON operating_ledger_wallets(user_id) WHERE processed_seq<event_seq;

CREATE INDEX IF NOT EXISTS operating_ledger_read_snapshots_expiry
 ON operating_ledger_read_snapshots(expires_at);
