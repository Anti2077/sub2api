-- Explicit, operator-attested evidence. Shadow policy remains unadopted.
-- No usage_logs cost, expected code price, or missing document becomes cash.
CREATE TABLE IF NOT EXISTS operating_ledger_procurements (
 id UUID PRIMARY KEY, supplier TEXT NOT NULL, amount NUMERIC(38,10) NOT NULL CHECK(amount>=0),
 currency TEXT NOT NULL CHECK(currency='CNY'), paid_at TIMESTAMPTZ NOT NULL,
 evidence_ref TEXT NOT NULL UNIQUE, reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS operating_ledger_income_evidence (
 id UUID PRIMARY KEY, lot_id BIGINT NOT NULL REFERENCES operating_ledger_lots(lot_id),
 revision BIGINT NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('sale','gift','unknown')),
 amount NUMERIC(38,10), basis_credit NUMERIC(38,10) NOT NULL CHECK(basis_credit>0),
 currency TEXT CHECK(currency='CNY'), sale_id UUID REFERENCES operating_ledger_sales(id),
 evidence_ref TEXT NOT NULL, reason TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(lot_id,revision),
 CHECK((kind='unknown' AND amount IS NULL AND currency IS NULL AND sale_id IS NULL) OR
       (kind='gift' AND amount=0 AND currency IS NOT NULL AND sale_id IS NULL) OR
       (kind='sale' AND amount>=0 AND currency IS NOT NULL AND sale_id IS NOT NULL))
);
CREATE TABLE IF NOT EXISTS operating_ledger_cost_evidence (
 id UUID PRIMARY KEY, allocation_id BIGINT NOT NULL REFERENCES operating_ledger_allocations(id),
 revision BIGINT NOT NULL, procurement_id UUID NOT NULL REFERENCES operating_ledger_procurements(id),
 amount NUMERIC(38,10) CHECK(amount>=0), currency TEXT CHECK(currency='CNY'),
 evidence_ref TEXT NOT NULL, reason TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(allocation_id,revision), CHECK((amount IS NULL)=(currency IS NULL))
);
-- Revision journals contain an explicit reversal of the previous assertion and
-- its replacement. They describe evidence basis, not another cash transaction.
CREATE TABLE IF NOT EXISTS operating_ledger_evidence_journal (
 id BIGSERIAL PRIMARY KEY, domain TEXT NOT NULL CHECK(domain IN ('income','cost')),
 evidence_id UUID NOT NULL, reversal_of UUID, amount NUMERIC(38,10), currency TEXT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX IF NOT EXISTS operating_ledger_evidence_original ON operating_ledger_evidence_journal(domain,evidence_id) WHERE reversal_of IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS operating_ledger_evidence_reversal ON operating_ledger_evidence_journal(domain,reversal_of) WHERE reversal_of IS NOT NULL;
CREATE OR REPLACE FUNCTION operating_ledger_journal_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE prior_id UUID; prior_amount NUMERIC; prior_currency TEXT; domain_name TEXT;
BEGIN
 IF TG_TABLE_NAME='operating_ledger_income_evidence' THEN
  domain_name:='income';
  SELECT id,amount,currency INTO prior_id,prior_amount,prior_currency FROM operating_ledger_income_evidence WHERE lot_id=NEW.lot_id AND revision<NEW.revision ORDER BY revision DESC LIMIT 1;
 ELSE
  domain_name:='cost';
  SELECT id,amount,currency INTO prior_id,prior_amount,prior_currency FROM operating_ledger_cost_evidence WHERE allocation_id=NEW.allocation_id AND revision<NEW.revision ORDER BY revision DESC LIMIT 1;
 END IF;
 IF prior_id IS NOT NULL THEN
  INSERT INTO operating_ledger_evidence_journal(domain,evidence_id,reversal_of,amount,currency) VALUES(domain_name,NEW.id,prior_id,-prior_amount,prior_currency);
 END IF;
 INSERT INTO operating_ledger_evidence_journal(domain,evidence_id,amount,currency) VALUES(domain_name,NEW.id,NEW.amount,NEW.currency);
 RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS ledger_income_journal ON operating_ledger_income_evidence;
CREATE TRIGGER ledger_income_journal AFTER INSERT ON operating_ledger_income_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_journal_evidence();
DROP TRIGGER IF EXISTS ledger_cost_journal ON operating_ledger_cost_evidence;
CREATE TRIGGER ledger_cost_journal AFTER INSERT ON operating_ledger_cost_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_journal_evidence();
CREATE INDEX IF NOT EXISTS operating_ledger_cost_purchase ON operating_ledger_cost_evidence(procurement_id);
CREATE INDEX IF NOT EXISTS operating_ledger_allocation_lot ON operating_ledger_allocations(lot_id,id);
CREATE TABLE IF NOT EXISTS operating_ledger_report_versions (
 id UUID PRIMARY KEY, report JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
DO $$ DECLARE n TEXT; BEGIN
 FOREACH n IN ARRAY ARRAY['procurements','income_evidence','cost_evidence','report_versions','evidence_journal'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS ledger_evidence_immutable ON %I','operating_ledger_'||n);
  EXECUTE format('CREATE TRIGGER ledger_evidence_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable()','operating_ledger_'||n);
 END LOOP;
END $$;
-- Round half even at ten decimal places, including exact negative ties.
CREATE OR REPLACE FUNCTION operating_ledger_round10(v NUMERIC) RETURNS NUMERIC
LANGUAGE SQL IMMUTABLE STRICT AS $$
 SELECT CASE WHEN abs(v*10000000000-trunc(v*10000000000))=0.5
                  AND mod(abs(trunc(v*10000000000)),2)=0
             THEN trunc(v,10) ELSE round(v,10) END
$$;
CREATE OR REPLACE VIEW operating_ledger_latest_income AS
 SELECT DISTINCT ON(lot_id) * FROM operating_ledger_income_evidence ORDER BY lot_id,revision DESC;
CREATE OR REPLACE VIEW operating_ledger_latest_cost AS
 SELECT DISTINCT ON(allocation_id) * FROM operating_ledger_cost_evidence ORDER BY allocation_id,revision DESC;
-- Include non-usage debits in cumulative rounding so later consumption cannot
-- reuse their fraction of the original source. Hold/release creates no income.
CREATE OR REPLACE VIEW operating_ledger_consumption_evidence AS
 WITH cumulative AS (
 SELECT a.*,SUM(credit) OVER(PARTITION BY lot_id ORDER BY id ROWS UNBOUNDED PRECEDING) AS used_credit
 FROM operating_ledger_allocations a WHERE kind IN ('consume','unattributed_debit')
 ), slices AS (
 SELECT a.id,a.event_id,a.lot_id,a.billing_fact_id,a.kind,a.credit,a.used_credit FROM cumulative a
 UNION ALL
 SELECT a.id,a.event_id,a.lot_id,a.billing_fact_id,a.kind,a.credit,NULL::numeric
 FROM operating_ledger_allocations a WHERE kind='unfunded_consume'
 )
 SELECT a.*,e.occurred_at,e.user_id,i.id AS income_evidence_id,c.id AS cost_evidence_id,
 CASE WHEN i.kind IN ('sale','gift') AND a.used_credit<=i.basis_credit THEN
  operating_ledger_round10(i.amount*a.used_credit/i.basis_credit)-
  operating_ledger_round10(i.amount*(a.used_credit-a.credit)/i.basis_credit) END AS revenue,
 c.amount AS cost
 FROM slices a JOIN operating_ledger_events e ON e.event_id=a.event_id
 LEFT JOIN operating_ledger_latest_income i ON i.lot_id=a.lot_id
 LEFT JOIN operating_ledger_latest_cost c ON c.allocation_id=a.id
 WHERE a.kind IN ('consume','unfunded_consume');
INSERT INTO operating_ledger_versions(target_type,target_id)
 SELECT 'lot',lot_id::text FROM operating_ledger_lots ON CONFLICT DO NOTHING;
INSERT INTO operating_ledger_versions(target_type,target_id)
 SELECT 'allocation',id::text FROM operating_ledger_allocations WHERE kind IN ('consume','unfunded_consume') ON CONFLICT DO NOTHING;
CREATE OR REPLACE FUNCTION operating_ledger_evidence_version() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_TABLE_NAME='operating_ledger_lots' THEN
  INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('lot',NEW.lot_id::text) ON CONFLICT DO NOTHING;
 ELSIF NEW.kind IN ('consume','unfunded_consume') THEN
  INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('allocation',NEW.id::text) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS ledger_lot_evidence_version ON operating_ledger_lots;
CREATE TRIGGER ledger_lot_evidence_version AFTER INSERT ON operating_ledger_lots FOR EACH ROW EXECUTE FUNCTION operating_ledger_evidence_version();
DROP TRIGGER IF EXISTS ledger_allocation_evidence_version ON operating_ledger_allocations;
CREATE TRIGGER ledger_allocation_evidence_version AFTER INSERT ON operating_ledger_allocations FOR EACH ROW EXECUTE FUNCTION operating_ledger_evidence_version();
