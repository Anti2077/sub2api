-- Append-only subscription consideration and settlement evidence. These tables
-- never grant/revoke entitlement, refund a payment, or change a wallet balance.
CREATE TABLE operating_ledger_subscription_settlements (
 id UUID PRIMARY KEY,
 order_id BIGINT NOT NULL UNIQUE REFERENCES operating_ledger_subscription_grants(order_id),
 original_amount NUMERIC(38,10) NOT NULL CHECK(original_amount>=0 AND original_amount<1000000000000),
 original_currency TEXT NOT NULL CHECK(original_currency ~ '^[A-Z]{3}$'),
 gross_cny NUMERIC(38,10) NOT NULL CHECK(gross_cny>=0 AND gross_cny<1000000000000),
 fee_cny NUMERIC(38,10) NOT NULL CHECK(fee_cny>=0 AND fee_cny<1000000000000),
 settled_at TIMESTAMPTZ NOT NULL,
 evidence_ref TEXT NOT NULL UNIQUE CHECK(length(btrim(evidence_ref)) BETWEEN 1 AND 200),
 reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK(original_amount<>0 OR gross_cny=0),
 CHECK(original_currency<>'CNY' OR original_amount=gross_cny)
);
CREATE TABLE operating_ledger_subscription_refunds (
 id UUID PRIMARY KEY,
 settlement_id UUID NOT NULL REFERENCES operating_ledger_subscription_settlements(id),
 original_amount NUMERIC(38,10) NOT NULL CHECK(original_amount>0 AND original_amount<1000000000000),
 cash_cny NUMERIC(38,10) NOT NULL CHECK(cash_cny>=0 AND cash_cny<1000000000000),
 fee_cny NUMERIC(38,10) NOT NULL CHECK(fee_cny>=0 AND fee_cny<1000000000000),
 book_cny NUMERIC(38,10) NOT NULL CHECK(book_cny>=0),
 fx_loss_cny NUMERIC(38,10) NOT NULL,
 effective_at TIMESTAMPTZ NOT NULL,
 reversal_of UUID UNIQUE REFERENCES operating_ledger_subscription_refunds(id),
 evidence_ref TEXT NOT NULL UNIQUE CHECK(length(btrim(evidence_ref)) BETWEEN 1 AND 200),
 reason TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK(fx_loss_cny=cash_cny-book_cny)
);
CREATE INDEX ON operating_ledger_subscription_refunds(settlement_id,effective_at,created_at,id);
CREATE TABLE operating_ledger_financial_cutover (
 singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK(singleton),
 id UUID NOT NULL UNIQUE,
 policy_version TEXT NOT NULL,
 effective_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 opening_available_credit NUMERIC(38,8) NOT NULL,
 opening_frozen_credit NUMERIC(38,8) NOT NULL,
 opening_deferred_cny NUMERIC(38,10) NOT NULL CHECK(opening_deferred_cny>=0),
 evidence_ref TEXT NOT NULL UNIQUE,
 reconciliation JSONB NOT NULL,
 reason TEXT NOT NULL
);
INSERT INTO operating_ledger_versions(target_type,target_id) VALUES('financial-cutover','1');
DO $$ DECLARE n TEXT; BEGIN
 FOREACH n IN ARRAY ARRAY['subscription_settlements','subscription_refunds','financial_cutover'] LOOP
  EXECUTE format('CREATE TRIGGER ledger_finance_immutable BEFORE UPDATE OR DELETE ON operating_ledger_%I FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable()',n);
  EXECUTE format('CREATE TRIGGER ledger_finance_no_truncate BEFORE TRUNCATE ON operating_ledger_%I FOR EACH STATEMENT EXECUTE FUNCTION operating_ledger_immutable()',n);
 END LOOP;
END $$;
