-- Evidence for future settlements only. Historical facts are not relabelled
-- from today's mutable subscription or account configuration.
CREATE TABLE operating_ledger_request_contexts (
 billing_fact_id BIGINT PRIMARY KEY REFERENCES operating_ledger_billing_facts(id),
 account_id BIGINT, model TEXT NOT NULL,
 original_balance_credit NUMERIC(38,10) NOT NULL CHECK(original_balance_credit>=0),
 original_subscription_credit NUMERIC(38,10) NOT NULL CHECK(original_subscription_credit>=0),
 settled_balance_credit NUMERIC(38,10) NOT NULL CHECK(settled_balance_credit>=0),
 settled_subscription_credit NUMERIC(38,10) NOT NULL CHECK(settled_subscription_credit>=0),
 benefit_credit NUMERIC(38,10) NOT NULL CHECK(benefit_credit>=0),
 subscription_id BIGINT, subscription_snapshot JSONB,
 reward_receipt_id BIGINT, reward_snapshot JSONB,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK(original_balance_credit+original_subscription_credit=settled_balance_credit+settled_subscription_credit+benefit_credit),
 CHECK((reward_receipt_id IS NULL)=(reward_snapshot IS NULL)),
 CHECK(subscription_id IS NOT NULL OR subscription_snapshot IS NULL)
);
CREATE TRIGGER ledger_request_context_immutable BEFORE UPDATE OR DELETE ON operating_ledger_request_contexts
 FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
