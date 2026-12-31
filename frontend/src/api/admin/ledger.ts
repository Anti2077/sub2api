import { costReport, type CostReport, type CostEstimate } from './costEstimate'
import { apiClient } from '../client'

const base = '/admin/operating-ledger'
const schema = '0.2-read-2'
const timezone = 'Asia/Shanghai'
export const metrics = ['known_margin', 'recognized_revenue', 'actual_cost', 'operating_expense', 'cash_in', 'cash_out'] as const
type Money = { amount: string | null; currency: string | null; status: string }
export type Financial = {subscription_cash?:Partial<Record<"gross_in"|"refund_out"|"fees"|"fx_loss", Money>>;policy_version?:string; blocked_reasons?:string[]; entries_available?:boolean; cutover?:{status?:string;opening_reconciled?:boolean;effective_at?:string|null}} & Partial<Record<"subscription_revenue"|"recognized_revenue"|"actual_cost"|"gross_profit"|"operating_expense"|"operating_profit",{known_subtotal?:Money;coverage?:{unit?:string;status:string;numerator:string;denominator:string}}>>
interface Summary extends CostReport, Record<typeof metrics[number], Money> {
  schema_version: string
  period: { from: string; to: string; timezone: string }
  observed_request_count: string
  pending_count: string | null
  completeness: { requests: { numerator: string | null; denominator: string | null; status: string } }
  as_of: string
  request_id: string
  runtime?: { status: string; version: string; last_success_at?: string | null }
  financial_cutover_status?: string
  recorded_subtotals?: { complete: boolean; cash_in?: Money; cash_out?: Money; operating_expense?: Money }
}

export function period(month: string) {
  if (!/^\d{4}-(0[1-9]|1[012])$/.test(month)) throw new RangeError()
  const next = new Date(month + '-01T00:00:00Z')
  next.setUTCMonth(next.getUTCMonth() + 1)
  const suffix = '-01T00:00:00+08:00'
  return { from: month + suffix, to: next.toISOString().slice(0, 7) + suffix, timezone }
}

export function money(value: Money, unknown: string, pending: string, na: string) {
  if (value?.status === 'pending') return pending
  if (value?.status === 'not_applicable') return na
  if (value?.status !== 'known' || typeof value.amount !== 'string' ||
    !/^-?\d+(\.\d{1,10})?$/.test(value.amount) || !value.currency || !/^[A-Z]{3}$/.test(value.currency)) return unknown
  return (value.currency === 'CNY' ? '¥' : value.currency + ' ') + value.amount
}

export const evidenceKeys = ['revenue', 'cost', 'paired_revenue', 'paired_cost', 'paired_contribution'] as const
type Evidence = Partial<Record<typeof evidenceKeys[number], Money>> & { allocation_count?: string | number
  coverage?: Record<string,Summary['completeness']['requests']>
  unmapped_request_credit?: string
  non_wallet_request_count?: string
  zero_wallet_request_count?: string }
function cashUnits(value?: Money) {
  if (value?.status !== 'known' || value.currency !== 'CNY' ||
      typeof value.amount !== 'string' || !/^\d{1,38}(\.\d{1,10})?$/.test(value.amount)) return
  const [whole, fraction = ''] = value.amount.split('.')
  return BigInt(whole + fraction.padEnd(10, '0'))
}

export async function readMonth(month: string, signal: AbortSignal, version?: string) {
  const range = period(month)
  // URLSearchParams keeps the fixed timezone even when the client injects local defaults.
  const { data } = await apiClient.get(base + '/capabilities', { signal, params: new URLSearchParams() })
  const cap = data?.capabilities
  if (!Array.isArray(cap?.permissions) || !cap.permissions.includes('ledger:read')) throw Object.assign(new Error(), { status: 403 })
  if (![schema, '0.2-write-1'].includes(cap.schema_version) || cap.features?.summary !== true || signal.aborted) throw new Error()
  const { data: source } = await apiClient.get<Summary>(base + '/summary', {
    signal, params: new URLSearchParams(range)
  })
  const row = { ...source }
  if (row?.schema_version !== schema || row.period?.from !== range.from || row.period.to !== range.to ||
      row.period.timezone !== timezone || typeof row.observed_request_count !== 'string' ||
      !/^\d+$/.test(row.observed_request_count) || !row.completeness?.requests ||
      !Number.isFinite(Date.parse(row.as_of))) throw new Error()
  const writable = cap.schema_version === '0.2-write-1' && cap.read_only === false
  if (version && (cap.features.immutable_report_versions !== true || !cap.features.recorded_monthly_subtotals)) throw new Error()
  let evidence: Evidence | undefined
  const paymentSources = cap.features.payment_source_observations === true
  let observations: {currency:string|null;paid_amount:string;order_count:string;reason:string}[] | undefined
  type Runtime = {status:string;version:string;activation_id?:string|null;snapshot_wallets:string;pending_wallets:string;pending_events:string;failed_wallets:string}
  const requests: { costs?: {known_requests:string;unknown_requests:string;known_cost:Money}; contexts?: {captured_contexts:string;missing_contexts:string;subscription_requests?:string;missing_subscription_source?:string;benefit_requests?:string;missing_reward_receipt?:string} } = {}
  let snapshot: Runtime | undefined
  let live: Runtime | undefined
  let financial: Financial | null | undefined
  let monthlyEstimates: CostEstimate | undefined
  let reportVersion: string | undefined
  let totals: Record<string, Money> | undefined
  const summary = version ? undefined : source
  let missingReceipts = false
  let stale = false
  let refreshState: 'pending' | 'failed' | undefined
  if (cap.schema_version === '0.2-write-1' && cap.features.recorded_monthly_subtotals === true) {
    const { data } = await apiClient.get(base + '/monthly', { signal, params: new URLSearchParams(version ? {...range, version} : range) })
    const report = data?.result
    if (report?.period?.from !== range.from || report.period.to !== range.to || report.period.timezone !== timezone) throw new Error()
    if (version && version !== report.report_version) throw new Error()
    if (!version) {
      stale = report.snapshot_status === 'stale'
      if (report.refresh_status === 'pending' || report.refresh_status === 'failed') refreshState = report.refresh_status
    }
    const currentCash = cashUnits(summary?.recorded_subtotals?.cash_in)
    const monthlyCash = cashUnits({ ...report.cash_in, amount: report.cash_in?.known_total })
    const now = Date.now()
    missingReceipts = currentCash !== undefined && monthlyCash !== undefined && currentCash > monthlyCash &&
      now >= Date.parse(range.from) && now < Date.parse(range.to) &&
      Date.parse(row.as_of) > Date.parse(report.as_of)
    row.as_of = report.as_of ?? ""
    row.pending_count = typeof report.pending_count === 'string' && /^\d+$/.test(report.pending_count) ? report.pending_count : null
    if (paymentSources && Array.isArray(report.provider_receipt_observations)) observations = report.provider_receipt_observations
    evidence = report.evidenced_consumption
    if (cap.features.request_cost_reporting) requests.costs = report.request_costs
    if (cap.features.request_context_snapshots) requests.contexts = report.request_contexts
    snapshot = report.runtime
    monthlyEstimates = costReport(report)
    reportVersion = report.report_version
    if (cap.features.financial_monthly === true) financial = report.financial ?? null
    totals = {}
    for (const key of metrics.slice(3)) {
      const item = report[key]
      if (item?.currency === 'CNY') totals[key] = { ...item, amount: item.known_total }
    }
  }
  if (!version && cap.features.runtime_status === true) {
    try {
      live = (await apiClient.get(base + '/runtime', { signal, params:new URLSearchParams() })).data.result
    } catch {
      // Preserve the immutable monthly data when live status is unavailable.
      live = undefined
    }
  }
  return { monthlyEstimates, summaryEstimates: version ? undefined : costReport(row), summary, missingReceipts, stale, refreshState, financeLists: typeof cap.features.financial_cutover === "boolean", financial, detailsAllowed: cap.features.financial_entries === true, requests, contextsEnabled:cap.features.request_context_snapshots === true, costsEnabled:cap.features.request_cost_reporting === true, snapshot, live, runtimeEnabled:cap.features.runtime_status === true, row, observations, paymentSources, immutable: cap.features.immutable_report_versions === true, evidence, reportVersion, totals, cap: writable && cap.features.operation_lookup === true ? cap : undefined, monetary: cap.features.monetary_reporting === true }
}
