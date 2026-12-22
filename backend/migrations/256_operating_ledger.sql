-- Additive shadow accounting. No historical backfill and no production cutover.
CREATE TABLE IF NOT EXISTS operating_ledger_previews (
 token UUID PRIMARY KEY, actor TEXT NOT NULL, operation TEXT NOT NULL,
 payload JSONB NOT NULL, expires_at TIMESTAMPTZ NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS operating_ledger_operations (
 actor TEXT NOT NULL, operation TEXT NOT NULL, idempotency_key TEXT NOT NULL,
 payload_hash TEXT NOT NULL, result JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(actor,operation,idempotency_key)
);
CREATE TABLE IF NOT EXISTS operating_ledger_batches (
 id UUID PRIMARY KEY, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), actor TEXT NOT NULL,
 credit NUMERIC(38,10) NOT NULL CHECK(credit>0), quantity INT NOT NULL CHECK(quantity BETWEEN 1 AND 100),
 expected_total NUMERIC(38,10), currency TEXT CHECK(currency='CNY'), reason TEXT NOT NULL,
 CHECK((expected_total IS NULL AND currency IS NULL) OR (expected_total>=0 AND currency IS NOT NULL))
);
CREATE TABLE IF NOT EXISTS operating_ledger_code_items (
 code_id BIGINT PRIMARY KEY, batch_id UUID NOT NULL REFERENCES operating_ledger_batches(id), item_order INT NOT NULL,
 credit NUMERIC(38,10) NOT NULL CHECK(credit>0), expected_price NUMERIC(38,10),
 version BIGINT NOT NULL DEFAULT 1, UNIQUE(batch_id,item_order)
);
CREATE TABLE IF NOT EXISTS operating_ledger_sales (
 id UUID PRIMARY KEY, currency TEXT NOT NULL CHECK(currency='CNY'), final_total NUMERIC(38,10),
 status TEXT NOT NULL CHECK(status IN ('unrecorded','partial','settled')), created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK(final_total IS NULL OR final_total>=0)
);
CREATE TABLE IF NOT EXISTS operating_ledger_sale_items (
 sale_id UUID NOT NULL REFERENCES operating_ledger_sales(id), code_id BIGINT NOT NULL UNIQUE,
 final_amount NUMERIC(38,10), PRIMARY KEY(sale_id,code_id)
);
CREATE TABLE IF NOT EXISTS operating_ledger_receipts (
 id UUID PRIMARY KEY, sale_id UUID NOT NULL REFERENCES operating_ledger_sales(id),
 amount NUMERIC(38,10) NOT NULL CHECK(amount>=0), currency TEXT NOT NULL CHECK(currency='CNY'),
 received_at TIMESTAMPTZ NOT NULL, external_ref TEXT UNIQUE, channel TEXT NOT NULL, reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS operating_ledger_expenses (
 id UUID PRIMARY KEY, amount NUMERIC(38,10) NOT NULL CHECK(amount>=0), currency TEXT NOT NULL CHECK(currency='CNY'),
 incurred_at TIMESTAMPTZ NOT NULL, category TEXT NOT NULL, reason TEXT NOT NULL,
 reversal_of UUID UNIQUE REFERENCES operating_ledger_expenses(id), version BIGINT NOT NULL DEFAULT 1,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS operating_ledger_cash (
 id UUID PRIMARY KEY, target_type TEXT NOT NULL, target_id UUID NOT NULL,
 direction TEXT NOT NULL CHECK(direction IN ('in','out')), amount NUMERIC(38,10) NOT NULL CHECK(amount>=0),
 currency TEXT NOT NULL CHECK(currency='CNY'), effective_at TIMESTAMPTZ NOT NULL,
 external_ref TEXT UNIQUE, reason TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS operating_ledger_audit (
 id BIGSERIAL PRIMARY KEY, actor TEXT NOT NULL, operation TEXT NOT NULL, target_id TEXT NOT NULL,
 reason TEXT NOT NULL, detail JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE FUNCTION operating_ledger_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'operating ledger facts are append only'; END $$;
DROP TRIGGER IF EXISTS operating_ledger_audit_immutable ON operating_ledger_audit;
CREATE TRIGGER operating_ledger_audit_immutable BEFORE UPDATE OR DELETE ON operating_ledger_audit FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_receipts_immutable ON operating_ledger_receipts;
CREATE TRIGGER operating_ledger_receipts_immutable BEFORE UPDATE OR DELETE ON operating_ledger_receipts FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_expenses_immutable ON operating_ledger_expenses;
CREATE TRIGGER operating_ledger_expenses_immutable BEFORE UPDATE OR DELETE ON operating_ledger_expenses FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_cash_immutable ON operating_ledger_cash;
CREATE TRIGGER operating_ledger_cash_immutable BEFORE UPDATE OR DELETE ON operating_ledger_cash FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_operations_immutable ON operating_ledger_operations;
CREATE TRIGGER operating_ledger_operations_immutable BEFORE UPDATE OR DELETE ON operating_ledger_operations FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();

-- Wallet row is locked inside the users row mutation. Sequence allocation and
-- event insert roll back with the real mutation; no global id is a watermark.
CREATE TABLE IF NOT EXISTS operating_ledger_wallets (
 user_id BIGINT PRIMARY KEY, event_seq BIGINT NOT NULL DEFAULT 0, processed_seq BIGINT NOT NULL DEFAULT 0,
 first_observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 opening_available NUMERIC(38,10) NOT NULL, opening_frozen NUMERIC(38,10) NOT NULL,
 opening_status TEXT NOT NULL DEFAULT 'unknown' CHECK(opening_status='unknown'),
 cutover_at TIMESTAMPTZ CHECK(cutover_at IS NULL)
);
CREATE TABLE IF NOT EXISTS operating_ledger_events (
 event_id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL, event_seq BIGINT NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 available_before NUMERIC(38,10) NOT NULL, available_after NUMERIC(38,10) NOT NULL,
 frozen_before NUMERIC(38,10) NOT NULL, frozen_after NUMERIC(38,10) NOT NULL,
 source JSONB NOT NULL, UNIQUE(user_id,event_seq)
);
CREATE INDEX IF NOT EXISTS operating_ledger_events_wallet ON operating_ledger_events(user_id,event_seq);
DROP TRIGGER IF EXISTS operating_ledger_events_immutable ON operating_ledger_events;
CREATE TRIGGER operating_ledger_events_immutable BEFORE UPDATE OR DELETE ON operating_ledger_events FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE TABLE IF NOT EXISTS operating_ledger_lots (
 lot_id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL, event_seq BIGINT NOT NULL,
 source_event_id BIGINT, source_kind TEXT NOT NULL, code_id BIGINT,
 available NUMERIC(38,10) NOT NULL CHECK(available>=0), frozen NUMERIC(38,10) NOT NULL DEFAULT 0 CHECK(frozen>=0),
 consumed NUMERIC(38,10) NOT NULL DEFAULT 0 CHECK(consumed>=0),
 income_status TEXT NOT NULL DEFAULT 'unknown' CHECK(income_status IN ('known','unknown','pending')),
 UNIQUE(user_id,event_seq,source_kind)
);
CREATE TABLE IF NOT EXISTS operating_ledger_allocations (
 id BIGSERIAL PRIMARY KEY, event_id BIGINT NOT NULL, lot_id BIGINT,
 kind TEXT NOT NULL, credit NUMERIC(38,10) NOT NULL CHECK(credit>0),
 policy TEXT NOT NULL DEFAULT 'shadow_fifo_v1'
);
DROP TRIGGER IF EXISTS operating_ledger_allocations_immutable ON operating_ledger_allocations;
CREATE TRIGGER operating_ledger_allocations_immutable BEFORE UPDATE OR DELETE ON operating_ledger_allocations FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE OR REPLACE FUNCTION operating_ledger_capture_wallet() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE a NUMERIC; f NUMERIC; b NUMERIC; g NUMERIC; seq BIGINT; meta JSONB;
BEGIN
 IF TG_OP='INSERT' THEN a:=0; f:=0; ELSE a:=OLD.balance; f:=COALESCE(OLD.frozen_balance,0); END IF;
 IF TG_OP='DELETE' THEN b:=0; g:=0; ELSE b:=NEW.balance; g:=COALESCE(NEW.frozen_balance,0); END IF;
 IF a=b AND f=g THEN RETURN NULL; END IF;
 meta:=COALESCE(NULLIF(current_setting('sub2api.ledger_source',true),''),'{}')::jsonb;
 IF meta->>'user_id' IS DISTINCT FROM COALESCE(NEW.id,OLD.id)::text THEN meta:='{}'::jsonb; END IF;
 PERFORM set_config('sub2api.ledger_source','{}',true);
 INSERT INTO operating_ledger_wallets(user_id,opening_available,opening_frozen) VALUES(COALESCE(NEW.id,OLD.id),a,f) ON CONFLICT DO NOTHING;
 UPDATE operating_ledger_wallets SET event_seq=event_seq+1 WHERE user_id=COALESCE(NEW.id,OLD.id) RETURNING event_seq INTO seq;
 INSERT INTO operating_ledger_events(user_id,event_seq,available_before,available_after,frozen_before,frozen_after,source)
 VALUES(COALESCE(NEW.id,OLD.id),seq,a,b,f,g,meta || jsonb_build_object('mutation',TG_OP,'attribution',CASE WHEN meta='{}'::jsonb THEN 'unknown' ELSE 'context' END));
 RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS operating_ledger_users_capture ON users;
CREATE TRIGGER operating_ledger_users_capture AFTER INSERT OR UPDATE OF balance,frozen_balance OR DELETE ON users FOR EACH ROW EXECUTE FUNCTION operating_ledger_capture_wallet();
-- Redeem Use occurs before the wallet change in the existing transaction.
-- Transaction-local metadata cannot leak through pooled connections.
CREATE OR REPLACE FUNCTION operating_ledger_redeem_source() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status='used' AND OLD.status='unused' THEN
  PERFORM set_config('sub2api.ledger_source',jsonb_build_object('kind','redeem','code_id',NEW.id::text,'user_id',NEW.used_by::text)::text,true);
 END IF;
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS operating_ledger_redeem_context ON redeem_codes;
CREATE TRIGGER operating_ledger_redeem_context AFTER UPDATE OF status ON redeem_codes FOR EACH ROW EXECUTE FUNCTION operating_ledger_redeem_source();
CREATE TABLE IF NOT EXISTS operating_ledger_versions(target_type TEXT NOT NULL,target_id TEXT NOT NULL,version BIGINT NOT NULL DEFAULT 1,PRIMARY KEY(target_type,target_id));
CREATE TABLE IF NOT EXISTS operating_ledger_adjustments (
 id UUID PRIMARY KEY, target_type TEXT NOT NULL, target_id TEXT NOT NULL, kind TEXT NOT NULL,
 amount NUMERIC(38,10), effective_at TIMESTAMPTZ NOT NULL, reason TEXT NOT NULL, detail JSONB NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
DROP TRIGGER IF EXISTS operating_ledger_adjustments_immutable ON operating_ledger_adjustments;
CREATE TRIGGER operating_ledger_adjustments_immutable BEFORE UPDATE OR DELETE ON operating_ledger_adjustments FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE TABLE IF NOT EXISTS operating_ledger_read_snapshots(token UUID PRIMARY KEY,actor TEXT NOT NULL,kind TEXT NOT NULL,filters TEXT NOT NULL,rows JSONB NOT NULL,as_of TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),expires_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()+interval '30 minutes');
-- Existing balance codes may be sold after this migration. Only the version
-- identity is seeded; no expected price, receipt or historical income is invented.
INSERT INTO operating_ledger_versions(target_type,target_id) SELECT 'code',id::text FROM redeem_codes WHERE type='balance' ON CONFLICT DO NOTHING;
CREATE OR REPLACE FUNCTION operating_ledger_code_version() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.type='balance' THEN INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('code',NEW.id::text) ON CONFLICT DO NOTHING; END IF; RETURN NEW; END $$;
DROP TRIGGER IF EXISTS operating_ledger_new_code ON redeem_codes;
CREATE TRIGGER operating_ledger_new_code AFTER INSERT ON redeem_codes FOR EACH ROW EXECUTE FUNCTION operating_ledger_code_version();
CREATE OR REPLACE FUNCTION operating_ledger_code_bump() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 UPDATE operating_ledger_versions SET version=version+1 WHERE target_type='code' AND target_id=OLD.id::text;
 RETURN NULL; END $$;
DROP TRIGGER IF EXISTS operating_ledger_changed_code ON redeem_codes;
CREATE TRIGGER operating_ledger_changed_code AFTER UPDATE OR DELETE ON redeem_codes FOR EACH ROW EXECUTE FUNCTION operating_ledger_code_bump();
ALTER TABLE operating_ledger_events ADD COLUMN IF NOT EXISTS transaction_id BIGINT NOT NULL DEFAULT txid_current();
CREATE TABLE IF NOT EXISTS operating_ledger_billing_facts (
 id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL,api_key_id BIGINT NOT NULL,request_id TEXT NOT NULL,phase TEXT NOT NULL,
 event_id BIGINT REFERENCES operating_ledger_events(event_id),item_order INT NOT NULL,
 balance_charge NUMERIC(38,10) NOT NULL,benefit_charge NUMERIC(38,10) NOT NULL,subscription_charge NUMERIC(38,10) NOT NULL,
 observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),UNIQUE(api_key_id,request_id,phase)
);
ALTER TABLE operating_ledger_allocations ADD COLUMN IF NOT EXISTS billing_fact_id BIGINT REFERENCES operating_ledger_billing_facts(id);
DROP TRIGGER IF EXISTS operating_ledger_billing_facts_immutable ON operating_ledger_billing_facts;
CREATE TRIGGER operating_ledger_billing_facts_immutable BEFORE UPDATE OR DELETE ON operating_ledger_billing_facts FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();

CREATE UNIQUE INDEX IF NOT EXISTS operating_ledger_allocation_identity ON operating_ledger_allocations(event_id,COALESCE(lot_id,0),kind,COALESCE(billing_fact_id,0));
CREATE TABLE IF NOT EXISTS operating_ledger_reconciliation (
 event_id BIGINT PRIMARY KEY REFERENCES operating_ledger_events(event_id),user_id BIGINT NOT NULL,
 available_difference NUMERIC(38,10) NOT NULL,frozen_difference NUMERIC(38,10) NOT NULL,overdraft NUMERIC(38,10) NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
DROP TRIGGER IF EXISTS operating_ledger_reconciliation_immutable ON operating_ledger_reconciliation;
CREATE TRIGGER operating_ledger_reconciliation_immutable BEFORE UPDATE OR DELETE ON operating_ledger_reconciliation FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE OR REPLACE FUNCTION operating_ledger_opening_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF OLD.user_id IS DISTINCT FROM NEW.user_id OR OLD.first_observed_at IS DISTINCT FROM NEW.first_observed_at OR OLD.opening_available IS DISTINCT FROM NEW.opening_available OR OLD.opening_frozen IS DISTINCT FROM NEW.opening_frozen OR OLD.opening_status IS DISTINCT FROM NEW.opening_status OR OLD.cutover_at IS DISTINCT FROM NEW.cutover_at THEN RAISE EXCEPTION 'wallet opening is immutable'; END IF; RETURN NEW; END $$;
DROP TRIGGER IF EXISTS operating_ledger_opening_guard ON operating_ledger_wallets;
CREATE TRIGGER operating_ledger_opening_guard BEFORE UPDATE ON operating_ledger_wallets FOR EACH ROW EXECUTE FUNCTION operating_ledger_opening_immutable();
CREATE INDEX IF NOT EXISTS operating_ledger_receipt_sale ON operating_ledger_receipts(sale_id);
CREATE INDEX IF NOT EXISTS operating_ledger_billing_event ON operating_ledger_billing_facts(event_id,item_order);
CREATE INDEX IF NOT EXISTS operating_ledger_cash_target ON operating_ledger_cash(target_type,target_id);
DROP TRIGGER IF EXISTS operating_ledger_batches_immutable ON operating_ledger_batches;
CREATE TRIGGER operating_ledger_batches_immutable BEFORE UPDATE OR DELETE ON operating_ledger_batches FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_code_items_immutable ON operating_ledger_code_items;
CREATE TRIGGER operating_ledger_code_items_immutable BEFORE UPDATE OR DELETE ON operating_ledger_code_items FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
DROP TRIGGER IF EXISTS operating_ledger_sale_items_immutable ON operating_ledger_sale_items;
CREATE TRIGGER operating_ledger_sale_items_immutable BEFORE UPDATE OR DELETE ON operating_ledger_sale_items FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE OR REPLACE FUNCTION operating_ledger_sale_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF OLD.id IS DISTINCT FROM NEW.id OR OLD.currency IS DISTINCT FROM NEW.currency OR OLD.final_total IS DISTINCT FROM NEW.final_total OR OLD.created_at IS DISTINCT FROM NEW.created_at THEN RAISE EXCEPTION 'sale consideration is immutable'; END IF; RETURN NEW; END $$;
DROP TRIGGER IF EXISTS operating_ledger_sale_guard ON operating_ledger_sales;
CREATE TRIGGER operating_ledger_sale_guard BEFORE UPDATE ON operating_ledger_sales FOR EACH ROW EXECUTE FUNCTION operating_ledger_sale_immutable();
