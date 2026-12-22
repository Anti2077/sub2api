-- Append original settlement evidence without repricing or rewriting existing
-- CNY procurement payments. Existing rows intentionally retain NULL FX proof.
CREATE OR REPLACE FUNCTION operating_ledger_round2(v NUMERIC) RETURNS NUMERIC
LANGUAGE SQL IMMUTABLE STRICT AS $$
 SELECT CASE WHEN abs(v*100-trunc(v*100))=0.5
                  AND mod(abs(trunc(v*100)),2)=0
             THEN trunc(v,2) ELSE round(v,2) END
$$;
CREATE TABLE operating_ledger_procurement_exchange (
 procurement_id UUID PRIMARY KEY REFERENCES operating_ledger_procurements(id),
 original_amount NUMERIC(38,10) NOT NULL CHECK(original_amount>=0 AND original_amount<1000000000000),
 original_currency TEXT NOT NULL CHECK(original_currency IN ('CNY','USD','EUR','HKD','JPY','GBP','SGD','AUD','CAD','CHF')),
 exchange_rate NUMERIC(38,18) NOT NULL CHECK(exchange_rate>0 AND exchange_rate<1000000000000),
 exchange_ref TEXT NOT NULL CHECK(length(btrim(exchange_ref)) BETWEEN 1 AND 200),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK(original_currency<>'CNY' OR exchange_rate=1)
);
CREATE FUNCTION operating_ledger_check_procurement_exchange() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cash_amount NUMERIC;
BEGIN
 SELECT amount INTO cash_amount FROM operating_ledger_procurements WHERE id=NEW.procurement_id;
 IF cash_amount IS NULL OR cash_amount<>operating_ledger_round2(NEW.original_amount*NEW.exchange_rate) THEN
  RAISE EXCEPTION 'procurement exchange settlement mismatch' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER ledger_procurement_exchange_check BEFORE INSERT ON operating_ledger_procurement_exchange
 FOR EACH ROW EXECUTE FUNCTION operating_ledger_check_procurement_exchange();
CREATE TRIGGER ledger_procurement_exchange_immutable BEFORE UPDATE OR DELETE ON operating_ledger_procurement_exchange
 FOR EACH ROW EXECUTE FUNCTION operating_ledger_immutable();
