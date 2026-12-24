-- Derived read state only. No balances, historical facts, policy, or financial
-- cutover are changed. Old report_versions are never implicitly adopted here.
CREATE TABLE operating_ledger_monthly_reads (
 scope TEXT NOT NULL CHECK(scope='admin_global_v1'),
 -- Canonical UTC RFC3339Nano strings preserve caller precision. PostgreSQL
 -- timestamps round to microseconds and cannot safely identify these periods.
 period_from TEXT NOT NULL,
 period_to TEXT NOT NULL,
 timezone TEXT NOT NULL CHECK(timezone='Asia/Shanghai'),
 format_version TEXT NOT NULL,
 report_id UUID REFERENCES operating_ledger_report_versions(id),
 requested BOOLEAN NOT NULL DEFAULT TRUE,
 last_requested_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 lease_token UUID,
 lease_until TIMESTAMPTZ,
 failure_code TEXT CHECK(failure_code IN ('LEDGER_REPORT_TIMEOUT','LEDGER_UNAVAILABLE')),
 retry_after TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(scope,period_from,period_to,timezone,format_version),
 CHECK((lease_token IS NULL)=(lease_until IS NULL))
);
CREATE INDEX operating_ledger_monthly_work ON operating_ledger_monthly_reads(retry_after,last_requested_at) WHERE requested;
