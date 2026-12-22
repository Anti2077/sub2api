-- New observations only. Legacy PAID rows are not retrospective cash proof.
-- Native provider currency is frozen explicitly; no config default or FX guess.
CREATE TABLE IF NOT EXISTS operating_ledger_payment_receipts (
 order_id BIGINT PRIMARY KEY, user_id BIGINT NOT NULL, order_type TEXT NOT NULL,
 paid_amount NUMERIC(38,10) NOT NULL, currency TEXT,
 credited_amount NUMERIC(38,10) NOT NULL, bonus_credit NUMERIC(38,10) NOT NULL,
 paid_at TIMESTAMPTZ NOT NULL, observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 evidence_trust TEXT NOT NULL DEFAULT 'application_verified_payment_transition',
 CHECK(currency IS NULL OR currency ~ '^[A-Z]{3}$')
);
CREATE TABLE IF NOT EXISTS operating_ledger_payment_states (
 id BIGSERIAL PRIMARY KEY, order_id BIGINT NOT NULL, user_id BIGINT NOT NULL,
 previous_status TEXT NOT NULL, status TEXT NOT NULL,
 observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS operating_ledger_payment_states_order ON operating_ledger_payment_states(order_id,id);
DO $$ DECLARE n TEXT; BEGIN
 FOREACH n IN ARRAY ARRAY['payment_receipts','payment_states'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS ledger_source_immutable ON %I','operating_ledger_'||n);
  EXECUTE format('CREATE TRIGGER ledger_source_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable()','operating_ledger_'||n);
 END LOOP;
END $$;
CREATE OR REPLACE FUNCTION operating_ledger_payment_observation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c TEXT;
BEGIN
 IF NEW.status IS DISTINCT FROM OLD.status THEN
  INSERT INTO operating_ledger_payment_states(order_id,user_id,previous_status,status)
  VALUES(NEW.id,NEW.user_id,OLD.status,NEW.status);
 END IF;
 IF NEW.status='PAID' AND OLD.status IN ('PENDING','CANCELLED','EXPIRED') AND NEW.paid_at IS NOT NULL AND NEW.pay_amount>0 THEN
  IF jsonb_typeof(NEW.provider_snapshot->'currency')='string' THEN
   c:=upper(trim(NEW.provider_snapshot->>'currency'));
   IF c !~ '^[A-Z]{3}$' THEN c:=NULL; END IF;
  END IF;
  INSERT INTO operating_ledger_payment_receipts(order_id,user_id,order_type,paid_amount,currency,credited_amount,bonus_credit,paid_at)
  VALUES(NEW.id,NEW.user_id,NEW.order_type,NEW.pay_amount,c,NEW.amount,NEW.bonus_amount,NEW.paid_at)
  ON CONFLICT(order_id) DO NOTHING;
 END IF;
 RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS ledger_payment_observation ON payment_orders;
CREATE TRIGGER ledger_payment_observation AFTER UPDATE ON payment_orders FOR EACH ROW EXECUTE FUNCTION operating_ledger_payment_observation();
CREATE INDEX IF NOT EXISTS operating_ledger_payment_code_lookup ON payment_orders(recharge_code);
-- A trusted payment caller supplies the exact order identity. The trigger checks
-- the exact redeemed code/user/value and immutable receipt; never joins by time.
CREATE OR REPLACE FUNCTION operating_ledger_redeem_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE meta JSONB; r operating_ledger_payment_receipts; matched BOOLEAN:=false;
BEGIN
 IF NEW.status='used' AND OLD.status='unused' AND NEW.type='balance' THEN
  meta:=COALESCE(NULLIF(current_setting('sub2api.ledger_source',true),''),'{}')::jsonb;
  IF meta->>'kind'='payment' AND meta->>'user_id'=NEW.used_by::text THEN
   SELECT pr.* INTO r FROM operating_ledger_payment_receipts pr JOIN payment_orders o ON o.id=pr.order_id
    WHERE pr.order_id::text=meta->>'source_id' AND pr.user_id=NEW.used_by AND pr.order_type='balance'
      AND o.user_id=NEW.used_by AND o.recharge_code=NEW.code AND o.status='RECHARGING'
      AND pr.credited_amount=NEW.value AND o.amount=pr.credited_amount
      AND pr.bonus_credit>=0 AND pr.bonus_credit<=pr.credited_amount AND pr.credited_amount>0
    FOR SHARE OF o;
   matched:=FOUND;
   meta:=jsonb_build_object('kind',CASE WHEN matched THEN 'payment' ELSE 'payment_unverified' END,
      'order_id',meta->>'source_id','code_id',NEW.id::text,'user_id',NEW.used_by::text,
      'receipt_verified',matched);
   IF matched THEN
    meta:=meta || jsonb_build_object('credited_amount',r.credited_amount::text,
       'paid_credit',(r.credited_amount-r.bonus_credit)::text,'bonus_credit',r.bonus_credit::text,
       'paid_amount',r.paid_amount::text,'currency',r.currency,'paid_at',r.paid_at,
       'evidence_trust',r.evidence_trust);
   END IF;
  ELSE
   meta:=jsonb_build_object('kind','redeem','code_id',NEW.id::text,'user_id',NEW.used_by::text);
  END IF;
  PERFORM set_config('sub2api.ledger_source',meta::text,true);
 END IF;
 RETURN NEW;
END $$;
CREATE INDEX IF NOT EXISTS operating_ledger_event_payment_source ON operating_ledger_events((source->>'order_id')) WHERE source ? 'order_id';
CREATE INDEX IF NOT EXISTS operating_ledger_event_grant_source ON operating_ledger_events(user_id,(source->>'kind'),(source->>'source_id'));
-- Automatic income candidates are evidence for this shadow policy only. Paid
-- credit and promotional bonus form ONE purchased bundle; spreading receipt
-- value over total credited units prevents counting the bonus a second time.
-- Currency/legacy/refund gaps remain unknown, not zero. No FX is inferred.
CREATE OR REPLACE VIEW operating_ledger_source_income AS
 SELECT l.lot_id,'payment'::text AS kind,r.paid_amount AS amount,r.currency,
        r.credited_amount AS basis_credit,'application_payment_receipt'::text AS origin
 FROM operating_ledger_lots l JOIN operating_ledger_events e ON e.event_id=l.source_event_id
 JOIN operating_ledger_payment_receipts r ON r.order_id::text=e.source->>'order_id'
 JOIN payment_orders o ON o.id=r.order_id
 WHERE l.source_kind='payment' AND e.source->>'receipt_verified'='true'
   AND r.user_id=l.user_id AND r.currency='CNY' AND r.order_type='balance'
   AND r.credited_amount>0 AND r.bonus_credit>=0 AND r.bonus_credit<=r.credited_amount
   AND e.available_after+e.frozen_after-e.available_before-e.frozen_before=r.credited_amount
   AND o.status='COMPLETED' AND o.user_id=r.user_id AND o.amount=r.credited_amount
   AND o.refund_at IS NULL
   AND (SELECT COUNT(*) FROM operating_ledger_events ev WHERE ev.source ? 'order_id' AND ev.source->>'order_id'=r.order_id::text AND ev.source->>'kind'='payment')=1
   AND NOT EXISTS(SELECT 1 FROM operating_ledger_sale_items si WHERE si.code_id=l.code_id)
   AND NOT EXISTS(SELECT 1 FROM operating_ledger_payment_states st WHERE st.order_id=r.order_id AND st.status IN ('REFUNDING','REFUND_PENDING','REFUNDED','PARTIALLY_REFUNDED','REFUND_FAILED'))
 UNION ALL
 SELECT l.lot_id,'gift',0::numeric,'CNY',
        e.available_after+e.frozen_after-e.available_before-e.frozen_before,
        'application_promo_grant'
 FROM operating_ledger_lots l JOIN operating_ledger_events e ON e.event_id=l.source_event_id
 JOIN promo_code_usages p ON p.promo_code_id::text=e.source->>'source_id' AND p.user_id=l.user_id
 WHERE l.source_kind='promo' AND p.bonus_amount>0
   AND p.bonus_amount=e.available_after+e.frozen_after-e.available_before-e.frozen_before
   AND (SELECT COUNT(*) FROM operating_ledger_events ev WHERE ev.user_id=l.user_id AND ev.source->>'kind'='promo' AND ev.source->>'source_id'=e.source->>'source_id')=1
 UNION ALL
 SELECT l.lot_id,'gift',0::numeric,'CNY',
        e.available_after+e.frozen_after-e.available_before-e.frozen_before,
        'application_first_bind_grant'
 FROM operating_ledger_lots l JOIN operating_ledger_events e ON e.event_id=l.source_event_id
 JOIN user_provider_default_grants g ON g.user_id=l.user_id AND g.provider_type=e.source->>'source_id' AND g.grant_reason='first_bind'
 WHERE l.source_kind='auth_first_bind'
   AND e.available_after+e.frozen_after-e.available_before-e.frozen_before>0
   AND (SELECT COUNT(*) FROM operating_ledger_events ev WHERE ev.user_id=l.user_id AND ev.source->>'kind'='auth_first_bind' AND ev.source->>'source_id'=e.source->>'source_id')=1;
-- Explicit operator evidence, including an unknown correction, takes precedence
-- over derivation. Invalidated explicit evidence never silently falls back.
CREATE OR REPLACE VIEW operating_ledger_resolved_income AS
 SELECT i.lot_id,i.kind,i.amount,i.currency,i.basis_credit,i.id AS evidence_id,'operator_attestation'::text AS origin
 FROM operating_ledger_valid_income i
 UNION ALL
 SELECT s.lot_id,s.kind,s.amount,s.currency,s.basis_credit,NULL::uuid,s.origin
 FROM operating_ledger_source_income s
 WHERE NOT EXISTS(SELECT 1 FROM operating_ledger_latest_income i WHERE i.lot_id=s.lot_id);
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
 SELECT a.*,e.occurred_at,e.user_id,i.evidence_id AS income_evidence_id,c.id AS cost_evidence_id,
 CASE WHEN i.kind IN ('sale','gift','payment') AND a.used_credit<=i.basis_credit THEN
  operating_ledger_round10(i.amount*a.used_credit/i.basis_credit)-
  operating_ledger_round10(i.amount*(a.used_credit-a.credit)/i.basis_credit) END AS revenue,
 c.amount AS cost
 FROM slices a JOIN operating_ledger_events e ON e.event_id=a.event_id
 LEFT JOIN operating_ledger_resolved_income i ON i.lot_id=a.lot_id
 LEFT JOIN operating_ledger_latest_cost c ON c.allocation_id=a.id
 WHERE a.kind IN ('consume','unfunded_consume');
