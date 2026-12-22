-- Preserve paid subscription entitlement facts in the same transaction as the
-- assignment audit. No historical reconstruction and no revenue/FX policy.
CREATE TABLE operating_ledger_subscription_grants (
 order_id BIGINT PRIMARY KEY,
 assignment_audit_id BIGINT NOT NULL UNIQUE,
 user_id BIGINT NOT NULL,
 group_id BIGINT NOT NULL,
 subscription_id BIGINT,
 term_status TEXT NOT NULL,
 grant_starts_at TIMESTAMPTZ,
 grant_expires_at TIMESTAMPTZ,
 term_snapshot JSONB NOT NULL,
 receipt_snapshot JSONB,
 observed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK ((term_status='recorded' AND subscription_id IS NOT NULL
   AND grant_starts_at IS NOT NULL AND grant_expires_at>grant_starts_at)
  OR (term_status<>'recorded' AND grant_starts_at IS NULL AND grant_expires_at IS NULL))
);
CREATE TRIGGER ledger_subscription_grants_immutable BEFORE UPDATE OR DELETE
 ON operating_ledger_subscription_grants FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
CREATE TRIGGER ledger_subscription_grants_no_truncate BEFORE TRUNCATE
 ON operating_ledger_subscription_grants FOR EACH STATEMENT EXECUTE FUNCTION operating_ledger_immutable();

CREATE FUNCTION operating_ledger_capture_subscription_grant() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 o payment_orders;
 term JSONB;
 state TEXT;
 sub_id BIGINT;
 begins TIMESTAMPTZ;
 ends TIMESTAMPTZ;
 receipt JSONB;
BEGIN
 IF NEW.action<>'SUBSCRIPTION_ASSIGNED' THEN RETURN NULL; END IF;
 SELECT * INTO o FROM payment_orders WHERE id::text=NEW.order_id;
 IF NOT FOUND OR o.order_type<>'subscription' OR o.subscription_group_id IS NULL THEN RETURN NULL; END IF;
 term:='{}'::jsonb;
 state:='unknown_legacy_audit';
 BEGIN
  term:=COALESCE((NEW.detail::jsonb)->'grantTerm','{}'::jsonb);
  IF jsonb_typeof(term)<>'object' THEN term:='{}'::jsonb; END IF;
  state:=COALESCE(NULLIF(term->>'status',''),'unknown_legacy_audit');
  IF term->>'version' IS DISTINCT FROM '1' THEN state:='unknown_unsupported_term'; END IF;
  IF state='recorded' THEN
   sub_id:=(term->>'subscriptionId')::bigint;
   begins:=(term->>'grantStartsAt')::timestamptz;
   ends:=(term->>'grantExpiresAt')::timestamptz;
   -- The mutable row is consulted only at capture time, while fulfillment holds
   -- its row lock. Later edits must never rewrite this independent source.
   IF sub_id IS NULL OR begins IS NULL OR ends IS NULL OR NOT ends>begins OR NOT EXISTS (
    SELECT 1 FROM user_subscriptions s WHERE s.id=sub_id AND s.user_id=o.user_id
     AND s.group_id=o.subscription_group_id AND s.deleted_at IS NULL
     AND begins>=s.starts_at AND ends=s.expires_at
   ) THEN state:='unknown_invalid_term'; END IF;
  END IF;
 EXCEPTION WHEN invalid_text_representation OR datetime_field_overflow OR invalid_datetime_format OR numeric_value_out_of_range THEN
  term:='{}'::jsonb;
  state:='unknown_invalid_term';
 END;
 IF state<>'recorded' THEN begins:=NULL; ends:=NULL; sub_id:=NULL; END IF;
 SELECT jsonb_build_object('order_id',r.order_id::text,'wallet_id',r.user_id::text,
  'paid_amount',r.paid_amount::text,'currency',r.currency,'paid_at',r.paid_at,
  'evidence_trust',r.evidence_trust) INTO receipt
 FROM operating_ledger_payment_receipts r WHERE r.order_id=o.id AND r.user_id=o.user_id AND r.order_type='subscription';
 INSERT INTO operating_ledger_subscription_grants(order_id,assignment_audit_id,user_id,group_id,subscription_id,
  term_status,grant_starts_at,grant_expires_at,term_snapshot,receipt_snapshot)
 VALUES(o.id,NEW.id,o.user_id,o.subscription_group_id,sub_id,state,begins,ends,term,receipt)
 ON CONFLICT(order_id) DO NOTHING;
 RETURN NULL;
END;
$$;
CREATE TRIGGER ledger_capture_subscription_grant AFTER INSERT ON payment_audit_logs
 FOR EACH ROW EXECUTE FUNCTION operating_ledger_capture_subscription_grant();
