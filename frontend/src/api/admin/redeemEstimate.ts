import { apiClient } from '../client'
import { confirmedCodes } from './ownerLedger'
import { displayAmount, type RedeemEstimate } from './costEstimate'

export type BatchDraft = {
  count: number
  value: number
  type: 'balance'
  expires_in_days?: number
  received_amount_cny: string | null
}

export function batchDraft(count: number, value: number, days: number | null | undefined, input: string): BatchDraft | null {
  const amount = input.trim()
  if (!Number.isInteger(count) || count < 1 || count > 100 || !Number.isFinite(value) || value <= 0 ||
    !/^\d+(\.\d{1,2})?$/.test(String(value)) || days === null ||
    (days !== undefined && (!Number.isInteger(days) || days < 1 || days > 3650)) ||
    (amount && !/^\d+(\.\d{1,2})?$/.test(amount))) return null
  return { count, type: 'balance', value, ...(days ? { expires_in_days: days } : {}), received_amount_cny: amount || null }
}

function decimal(value: string, precision: number) {
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(precision, '0'))
}

export function checkedQuote(row: RedeemEstimate, draft: BatchDraft) {
  if (!row || typeof row.loss_warning !== 'boolean') throw new Error('Invalid preview')
  const { face_value_cny: face, received_amount_cny: received, estimated_cost_cny: cost, gross_margin_cny: margin } = row
  if ([face, received, cost].some(v => v !== null && !displayAmount(v)) ||
    (margin !== null && !displayAmount(margin, 'CNY', true)) ||
    (received === null) !== (draft.received_amount_cny === null)) throw new Error('Invalid amounts')
  if (row.face_value_credit !== undefined || row.credit_unit !== undefined || face === null) {
    if (row.credit_unit !== 'site_balance' || typeof row.face_value_credit !== 'string' ||
      !/^\d+(?:\.\d{1,8})?$/.test(row.face_value_credit) ||
      decimal(row.face_value_credit, 8) !== BigInt(draft.count) * decimal(String(draft.value), 8)) {
      throw new Error('Mismatched site credit')
    }
  }
  const scale = Math.max(...[received, draft.received_amount_cny, cost, margin].map(v => v?.split('.')[1]?.length ?? 0))
  if (received !== null && decimal(received, scale) !== decimal(draft.received_amount_cny!, scale)) throw new Error('Mismatched receipt')
  if (margin !== null && (received === null || cost === null ||
    decimal(received, scale) - decimal(cost, scale) !== decimal(margin, scale))) throw new Error('Mismatched margin')
  if (received !== null && cost !== null && margin === null) throw new Error('Missing margin')
  if (row.loss_warning !== (margin !== null && decimal(margin, scale) < 0n)) throw new Error('Inconsistent loss warning')
  return row
}

type Allocation = Pick<RedeemEstimate, 'face_value_cny' | 'received_amount_cny'>
export interface BatchQuote extends RedeemEstimate {
  preview_token: string
  report_version: string
  expires_at: string
  allocations: Allocation[]
  payload?: { count: number; credit: string; expires_in_days?: number }
}

export function validUntil(quote: BatchQuote) {
  return typeof quote.expires_at === 'string' && /(?:Z|[+-]\d\d:\d\d)$/.test(quote.expires_at) &&
    Date.parse(quote.expires_at) > Date.now()
}

function checkAllocations(rows: Allocation[], batch: RedeemEstimate, count: number) {
  if (!Array.isArray(rows) || rows.length !== count || rows.some(row => !row)) throw new Error('Incomplete allocation')
  for (const field of ['face_value_cny', 'received_amount_cny'] as const) {
    const total = batch[field]
    const values = rows.map(row => row[field])
    if (total === null) {
      if (values.some(value => value !== null)) throw new Error('Unexpected allocation')
      continue
    }
    const precision = Math.max(2, total.split('.')[1]?.length ?? 0, ...values.map(value => {
      if (!displayAmount(value) || (field === 'received_amount_cny' && /\.\d{2}\d*[1-9]/.test(value!))) {
        throw new Error('Invalid allocation')
      }
      return value!.split('.')[1]?.length ?? 0
    }))
    if (field === 'received_amount_cny') {
      const cents = decimal(total, precision) / (10n ** BigInt(precision - 2))
      const share = cents / BigInt(count)
      const unit = 10n ** BigInt(precision - 2)
      if (values.some((value, i) => decimal(value!, precision) !==
        (share + (i === count - 1 ? cents % BigInt(count) : 0n)) * unit)) throw new Error('Invalid residual cents')
    }
    if (values.reduce((sum, value) => sum + decimal(value!, precision), 0n) !== decimal(total, precision)) {
      throw new Error('Allocation does not match total')
    }
  }
}

export function checkPreview(row: BatchQuote, draft: BatchDraft) {
  checkedQuote(row, draft)
  if (!row.preview_token?.trim() || !row.report_version?.trim() || !validUntil(row)) throw new Error('Invalid preview binding')
  if ((row.payload?.expires_in_days ?? undefined) !== draft.expires_in_days) throw new Error('Expiry not confirmed')
  if (row.payload && (row.payload.count !== draft.count || !displayAmount(row.payload.credit) ||
    decimal(row.payload.credit, 8) !== decimal(String(draft.value), 8))) throw new Error('Mismatched batch')
  checkAllocations(row.allocations, row, draft.count)
  return row
}

export async function previewBatch(draft: BatchDraft, signal: AbortSignal) {
  const { data } = await apiClient.post('/admin/operating-ledger/redeem-batches/preview', {
    count: draft.count, credit: String(draft.value), reason: 'Admin balance code issuance',
    ...(draft.received_amount_cny !== null ? { received_amount_cny: draft.received_amount_cny } : {}),
    ...(draft.expires_in_days ? { expires_in_days: draft.expires_in_days } : {})
  }, { signal })
  return checkPreview(data?.result ?? data, draft)
}

export function batchReceipt(data: any, draft: BatchDraft, preview?: BatchQuote) {
  const batch = data?.result ?? data
  if (batch?.operation !== 'redeem-batches' || batch.status !== 'succeeded') throw new Error('Unconfirmed batch')
  const receipt = checkedQuote(batch?.operating_ledger, draft)
  if (!batch.operating_ledger.report_version?.trim() ||
      (preview && (batch.operating_ledger.report_version !== preview.report_version ||
       (['face_value_cny','estimated_cost_cny','gross_margin_cny'] as const).some(field =>
         displayAmount(receipt[field], 'CNY', true) !== displayAmount(preview[field], 'CNY', true))))) {
    throw new Error('Unconfirmed receipt')
  }
  checkAllocations(batch.operating_ledger.allocations, receipt, draft.count)
  const codes = confirmedCodes(batch, draft.count, draft.value)
  if (draft.expires_in_days && (codes.some(c => !c.expires_at || !Number.isFinite(Date.parse(c.expires_at))) ||
      new Set(codes.map(c => c.expires_at)).size !== 1)) throw new Error('Unconfirmed expiry')
  return codes
}

export async function generateBatch(draft: BatchDraft, key: string, quote: BatchQuote) {
  checkPreview(quote, draft)
  const { data } = await apiClient.post('/admin/operating-ledger/redeem-batches', {
    preview_token: quote.preview_token, idempotency_key: key
  })
  return batchReceipt(data, draft, quote)
}
