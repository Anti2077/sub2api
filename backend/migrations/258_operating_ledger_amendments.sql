-- Immutable consideration changes. A price change is never another receipt.
ALTER TABLE operating_ledger_sale_items ADD COLUMN IF NOT EXISTS basis_credit NUMERIC(38,10) CHECK(basis_credit>0);
CREATE TABLE IF NOT EXISTS operating_ledger_sale_amendments (
 id UUID PRIMARY KEY, sale_id UUID NOT NULL REFERENCES operating_ledger_sales(id), revision BIGINT NOT NULL,
 final_total NUMERIC(38,10) NOT NULL CHECK(final_total>=0),
 previous_total NUMERIC(38,10), currency TEXT NOT NULL CHECK(currency='CNY'),
 evidence_ref TEXT NOT NULL UNIQUE, reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), UNIQUE(sale_id,revision)
);
CREATE TABLE IF NOT EXISTS operating_ledger_sale_amendment_items (
 amendment_id UUID NOT NULL REFERENCES operating_ledger_sale_amendments(id), code_id BIGINT NOT NULL,
 previous_amount NUMERIC(38,10), final_amount NUMERIC(38,10) NOT NULL CHECK(final_amount>=0),
 basis_credit NUMERIC(38,10) NOT NULL CHECK(basis_credit>0), PRIMARY KEY(amendment_id,code_id)
);
-- Explicit reverse/replacement consideration entries do not move cash or alter
-- income attestations. Missing previous consideration remains NULL, not zero.
CREATE TABLE IF NOT EXISTS operating_ledger_consideration_journal (
 id BIGSERIAL PRIMARY KEY, amendment_id UUID NOT NULL REFERENCES operating_ledger_sale_amendments(id),
 sale_id UUID NOT NULL REFERENCES operating_ledger_sales(id), code_id BIGINT NOT NULL,
 direction TEXT NOT NULL CHECK(direction IN ('reverse','replace')), amount NUMERIC(38,10),
 currency TEXT NOT NULL CHECK(currency='CNY'), UNIQUE(amendment_id,code_id,direction)
);
DO $$ DECLARE n TEXT; BEGIN
 FOREACH n IN ARRAY ARRAY['sale_amendments','sale_amendment_items','consideration_journal'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS ledger_amendment_immutable ON %I','operating_ledger_'||n);
  EXECUTE format('CREATE TRIGGER ledger_amendment_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable()','operating_ledger_'||n);
 END LOOP;
END $$;
CREATE OR REPLACE VIEW operating_ledger_effective_sales AS
 SELECT s.id,s.currency,COALESCE(a.final_total,s.final_total) AS final_total,s.created_at,
 COALESCE((SELECT SUM(amount) FROM operating_ledger_receipts WHERE sale_id=s.id),0) AS received_total,
 COALESCE((SELECT SUM(amount) FROM operating_ledger_cash WHERE target_type='sale' AND target_id=s.id AND direction='out'),0) AS refunded_total,
 a.id AS amendment_id
 FROM operating_ledger_sales s LEFT JOIN LATERAL
 (SELECT id,final_total FROM operating_ledger_sale_amendments WHERE sale_id=s.id ORDER BY revision DESC LIMIT 1) a ON true;
CREATE OR REPLACE VIEW operating_ledger_effective_sale_items AS
 SELECT i.sale_id,i.code_id,COALESCE(a.final_amount,i.final_amount) AS final_amount,
 COALESCE(a.basis_credit,i.basis_credit,c.credit) AS basis_credit
 FROM operating_ledger_sale_items i
 JOIN operating_ledger_effective_sales s ON s.id=i.sale_id
 LEFT JOIN operating_ledger_sale_amendment_items a ON a.amendment_id=s.amendment_id AND a.code_id=i.code_id
 LEFT JOIN operating_ledger_code_items c ON c.code_id=i.code_id;
CREATE OR REPLACE VIEW operating_ledger_procurement_balance AS
 SELECT p.*,COALESCE((SELECT SUM(amount) FROM operating_ledger_cash WHERE target_type='procurement' AND target_id=p.id AND direction='in'),0) AS refunded_total
 FROM operating_ledger_procurements p;
-- Current evidence is usable only while covered by current consideration and
-- net cash. A refund never leaves an old higher income assertion silently valid.
CREATE INDEX IF NOT EXISTS operating_ledger_lot_code_identity ON operating_ledger_lots(code_id) WHERE code_id IS NOT NULL;
CREATE OR REPLACE VIEW operating_ledger_valid_income AS
 SELECT i.* FROM operating_ledger_latest_income i
 JOIN operating_ledger_lots l ON l.lot_id=i.lot_id
 LEFT JOIN operating_ledger_effective_sales s ON s.id=i.sale_id
 LEFT JOIN operating_ledger_effective_sale_items si ON si.sale_id=i.sale_id AND si.code_id=l.code_id
 WHERE i.kind='unknown' OR (i.kind='gift' AND NOT EXISTS(SELECT 1 FROM operating_ledger_sale_items WHERE code_id=l.code_id))
 OR (i.kind='sale' AND (SELECT COUNT(*) FROM operating_ledger_lots WHERE code_id=l.code_id)=1
   AND s.final_total IS NOT NULL AND si.final_amount IS NOT NULL
   AND s.received_total-s.refunded_total>=s.final_total AND i.amount<=si.final_amount);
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
 LEFT JOIN operating_ledger_valid_income i ON i.lot_id=a.lot_id
 LEFT JOIN operating_ledger_latest_cost c ON c.allocation_id=a.id
 WHERE a.kind IN ('consume','unfunded_consume');
