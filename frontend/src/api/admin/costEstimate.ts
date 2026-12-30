type Amount = string | null
export type PendingItem = {
  account_name: string
  reason: string
  affected_requests?: string
  estimated_cost?: Amount
  currency?: string
  required_fields: string[]
}

export interface CurrencyEstimate {
  amount: Amount
  currency: string
  status: string
  reason?: string
  methodology?: string
  estimated_requests?: string
  total_requests?: string
  exchange_rate?: { rate: Amount; source: string; observed_at: string } | null
}
export interface CostReport {
  estimated_upstream_cost?: CostReport | null
  request_count?: string | number
  methodology?: string
  pending_image_multiplier_accounts?: Pick<PendingItem, 'account_name' | 'reason'>[]
  report_version?: string
  estimated_upstream_cost_by_currency?: CurrencyEstimate[]
  estimated_upstream_cost_cny?: { amount: Amount; status: string; reason?: string | null } | null
  pending_items?: PendingItem[]
}

export function displayCredit(value: unknown, zh: boolean) {
  if (typeof value !== 'string' || !/^\d+(?:\.\d{1,8})?$/.test(value)) return null
  const [whole, part = ''] = value.split('.')
  return whole + '.' + part.replace(/0+$/, '').padEnd(2, '0') + (zh ? ' 站内额度' : ' site credits')
}

export interface RedeemEstimate {
  face_value_credit?: string
  credit_unit?: string
  face_value_cny: Amount
  received_amount_cny: Amount
  estimated_cost_cny: Amount
  gross_margin_cny: Amount
  status?: string
  warning?: string | null
  loss_warning: boolean
}

export function displayAmount(value: unknown, currency = 'CNY', signed = false) {
  if (typeof value !== 'string' || !/^-?\d+(\.\d+)?$/.test(value) ||
    (!signed && value.startsWith('-')) || !/^[A-Z]{3}$/.test(currency)) return null
  const [whole, decimal = ''] = value.replace(/^-/, '').split('.')
  const sign = value.startsWith('-') && /[1-9]/.test(value) ? '−' : ''
  return sign + (currency === 'CNY' ? '¥' : currency + ' ') + whole + '.' + decimal.replace(/0+$/, '').padEnd(2, '0')
}

export function costReport(report: CostReport) {
  if (report.estimated_upstream_cost !== undefined) {
    if (!report.estimated_upstream_cost) return
    const nested = report.estimated_upstream_cost
    const images = nested.pending_image_multiplier_accounts
    report = {
      ...nested,
      pending_items: [
        ...(Array.isArray(nested.pending_items) ? nested.pending_items : []),
        ...(Array.isArray(images) ? images.filter(Boolean).map(item => ({
          account_name: item.account_name, reason: item.reason, required_fields: ['image_multiplier']
        })) : [])
      ]
    }
  }
  const raw = report.estimated_upstream_cost_by_currency
  const total = report.estimated_upstream_cost_cny
  if (raw === undefined && total === undefined && report.pending_items === undefined) return
  const rows = Array.isArray(raw) ? raw.filter(row => row && typeof row.currency === 'string' &&
    /^[A-Z]{3}$/.test(row.currency) && typeof row.status === 'string') : []
  const pending = Array.isArray(report.pending_items)
    ? report.pending_items.filter(item => item && typeof item.account_name === 'string' &&
      typeof item.reason === 'string') : []
  const version = typeof report.report_version === 'string' ? report.report_version.trim() : ''
  const fx = rows.find(row => row.currency === 'USD')?.exchange_rate
  const verified = fx && typeof fx.rate === 'string' && /^\d+(\.\d+)?$/.test(fx.rate) &&
    /[1-9]/.test(fx.rate) && typeof fx.source === 'string' && fx.source.trim() &&
    typeof fx.observed_at === 'string' && /(?:Z|[+-]\d\d:\d\d)$/.test(fx.observed_at) && Number.isFinite(Date.parse(fx.observed_at))
  const convertible = version && rows.length && rows.length === raw?.length &&
    new Set(rows.map(row => row.currency)).size === rows.length &&
    rows.every(row => (row.currency === 'CNY' || (row.currency === 'USD' && verified)) &&
      row.status === 'known' && displayAmount(row.amount, row.currency))
  return {
    requestCount: typeof report.request_count === 'string' || Number.isSafeInteger(report.request_count)
      ? String(report.request_count) : undefined,
    version, rows, pending, fx: verified ? fx : undefined,
    cny: convertible && total?.status === 'known' ? displayAmount(total.amount) : null,
    reason: typeof total?.reason === 'string' ? total.reason : ''
  }
}
export type CostEstimate = NonNullable<ReturnType<typeof costReport>>
