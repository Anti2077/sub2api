-- Supplier consumption belongs to the whole settled request, including requests
-- paid entirely by subscription or promotional benefits. Never infer it from
-- customer charge, token list price, or a zero-valued usage log.
CREATE TABLE operating_ledger_request_cost_evidence (
 id UUID PRIMARY KEY, billing_fact_id BIGINT NOT NULL REFERENCES operating_ledger_billing_facts(id),
 revision BIGINT NOT NULL CHECK(revision>0),
 procurement_id UUID NOT NULL REFERENCES operating_ledger_procurements(id),
 amount NUMERIC(38,10) CHECK(amount>=0), currency TEXT CHECK(currency='CNY'),
 evidence_ref TEXT NOT NULL CHECK(length(trim(evidence_ref))>0), reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(billing_fact_id,revision), CHECK((amount IS NULL)=(currency IS NULL))
);
CREATE INDEX ledger_request_cost_procurement ON operating_ledger_request_cost_evidence(procurement_id);
CREATE VIEW operating_ledger_latest_request_cost AS
 SELECT DISTINCT ON(billing_fact_id) * FROM operating_ledger_request_cost_evidence ORDER BY billing_fact_id,revision DESC;
CREATE VIEW operating_ledger_cost_commitments AS
 SELECT procurement_id,'allocation'::text AS domain,allocation_id AS target_id,amount FROM operating_ledger_latest_cost
 UNION ALL
 SELECT procurement_id,'request',billing_fact_id,amount FROM operating_ledger_latest_request_cost;
CREATE TABLE operating_ledger_request_cost_journal (
 id BIGSERIAL PRIMARY KEY, evidence_id UUID NOT NULL REFERENCES operating_ledger_request_cost_evidence(id),
 reversal_of UUID REFERENCES operating_ledger_request_cost_evidence(id),
 amount NUMERIC(38,10), currency TEXT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX ledger_request_cost_original ON operating_ledger_request_cost_journal(evidence_id) WHERE reversal_of IS NULL;
CREATE UNIQUE INDEX ledger_request_cost_reversal ON operating_ledger_request_cost_journal(reversal_of) WHERE reversal_of IS NOT NULL;
CREATE FUNCTION operating_ledger_journal_request_cost() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE prior operating_ledger_request_cost_evidence;
BEGIN
 SELECT * INTO prior FROM operating_ledger_request_cost_evidence WHERE billing_fact_id=NEW.billing_fact_id AND revision<NEW.revision ORDER BY revision DESC LIMIT 1;
 IF FOUND THEN
  INSERT INTO operating_ledger_request_cost_journal(evidence_id,reversal_of,amount,currency) VALUES(NEW.id,prior.id,-prior.amount,prior.currency);
 END IF;
 INSERT INTO operating_ledger_request_cost_journal(evidence_id,amount,currency) VALUES(NEW.id,NEW.amount,NEW.currency);
 RETURN NULL;
END $$;
CREATE TRIGGER ledger_request_cost_journal AFTER INSERT ON operating_ledger_request_cost_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_journal_request_cost();
CREATE TRIGGER ledger_request_cost_immutable BEFORE UPDATE OR DELETE ON operating_ledger_request_cost_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE TRIGGER ledger_request_cost_journal_immutable BEFORE UPDATE OR DELETE ON operating_ledger_request_cost_journal FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
INSERT INTO operating_ledger_versions(target_type,target_id)
 SELECT 'billing-fact',id::text FROM operating_ledger_billing_facts WHERE phase IN ('settle','image_capture') ON CONFLICT DO NOTHING;
CREATE FUNCTION operating_ledger_request_cost_version() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.phase IN ('settle','image_capture') THEN
  INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('billing-fact',NEW.id::text) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER ledger_request_cost_version AFTER INSERT ON operating_ledger_billing_facts FOR EACH ROW EXECUTE FUNCTION operating_ledger_request_cost_version();
-- A known whole-request cost and known per-wallet slices are mutually exclusive,
-- including explicit zero assertions. Corrections must withdraw the old basis.
-- Both old and new endpoints share the same prepaid budget and request lock.
CREATE FUNCTION operating_ledger_guard_supplier_cost() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE fact BIGINT; domain_name TEXT; target BIGINT; paid NUMERIC; assigned NUMERIC; is_settlement BOOLEAN;
BEGIN
 IF TG_TABLE_NAME='operating_ledger_cost_evidence' THEN
  domain_name:='allocation'; target:=NEW.allocation_id;
  SELECT billing_fact_id INTO fact FROM operating_ledger_allocations WHERE id=NEW.allocation_id AND kind IN ('consume','unfunded_consume');
 ELSE
  domain_name:='request'; target:=NEW.billing_fact_id; fact:=NEW.billing_fact_id;
 END IF;
 IF fact IS NULL THEN RAISE EXCEPTION 'captured request consumption required'; END IF;
 PERFORM 1 FROM operating_ledger_versions WHERE target_type='procurement' AND target_id=NEW.procurement_id::text FOR UPDATE;
 PERFORM pg_advisory_xact_lock(hashtextextended('operating-ledger-cost-fact:'||fact::text,0));
 SELECT phase IN ('settle','image_capture') INTO is_settlement FROM operating_ledger_billing_facts WHERE id=fact;
 IF NOT COALESCE(is_settlement,false) THEN RAISE EXCEPTION 'request settlement required'; END IF;
 IF NEW.amount IS NOT NULL THEN
  IF domain_name='allocation' AND EXISTS(SELECT 1 FROM operating_ledger_latest_request_cost WHERE billing_fact_id=fact AND amount IS NOT NULL) THEN
   RAISE EXCEPTION 'whole-request supplier cost already evidenced';
  ELSIF domain_name='request' AND EXISTS(SELECT 1 FROM operating_ledger_latest_cost c JOIN operating_ledger_allocations a ON a.id=c.allocation_id WHERE a.billing_fact_id=fact AND c.amount IS NOT NULL) THEN
   RAISE EXCEPTION 'wallet supplier cost already evidenced';
  END IF;
  SELECT amount-refunded_total INTO paid FROM operating_ledger_procurement_balance WHERE id=NEW.procurement_id;
  SELECT COALESCE(SUM(amount),0) INTO assigned FROM operating_ledger_cost_commitments WHERE procurement_id=NEW.procurement_id AND NOT(domain=domain_name AND target_id=target);
  IF assigned+NEW.amount>paid THEN RAISE EXCEPTION 'supplier cost exceeds net evidenced prepayment'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER ledger_allocation_supplier_guard BEFORE INSERT ON operating_ledger_cost_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_guard_supplier_cost();
CREATE TRIGGER ledger_request_supplier_guard BEFORE INSERT ON operating_ledger_request_cost_evidence FOR EACH ROW EXECUTE FUNCTION operating_ledger_guard_supplier_cost();
-- A request is fully costed either by one whole-request assertion or, for pure
-- wallet requests only, exact complete wallet slices. Partial wallet slices
-- cannot stand in for the supplier's cost of a subscription/benefit request.
CREATE VIEW operating_ledger_request_costs AS
 SELECT f.id AS billing_fact_id,f.user_id,f.api_key_id,f.request_id,f.phase,
 COALESCE(e.occurred_at,f.observed_at) AS occurred_at,
 CASE WHEN c.amount IS NOT NULL THEN c.amount
      WHEN f.balance_charge>0 AND f.benefit_charge=0 AND f.subscription_charge=0
           AND a.allocated_credit=f.balance_charge AND a.missing_cost=0 THEN a.cost END AS cost,
 CASE WHEN c.amount IS NOT NULL THEN 'whole_request_supplier_evidence'
      WHEN f.balance_charge>0 AND f.benefit_charge=0 AND f.subscription_charge=0
           AND a.allocated_credit=f.balance_charge AND a.missing_cost=0 THEN 'complete_wallet_supplier_evidence'
      ELSE 'unknown' END AS cost_origin,
 c.id AS request_cost_evidence_id
 FROM operating_ledger_billing_facts f LEFT JOIN operating_ledger_events e ON e.event_id=f.event_id
 LEFT JOIN operating_ledger_latest_request_cost c ON c.billing_fact_id=f.id
 LEFT JOIN (SELECT s.billing_fact_id,SUM(s.credit) AS allocated_credit,SUM(c.amount) AS cost,
    COUNT(*) FILTER(WHERE c.amount IS NULL) AS missing_cost
    FROM operating_ledger_allocations s LEFT JOIN operating_ledger_latest_cost c ON c.allocation_id=s.id
    WHERE s.kind IN ('consume','unfunded_consume') GROUP BY s.billing_fact_id) a ON a.billing_fact_id=f.id
 WHERE f.phase IN ('settle','image_capture');
