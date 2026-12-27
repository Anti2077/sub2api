import { apiClient } from '../client'
import type { RedeemCode } from '@/types'

export const ownerBase = '/admin/operating-ledger/owner'
export type PriceMode = 'paid' | 'stock' | 'gift'
export type CodePrice = { mode: PriceMode; unit_cny: string | null }
export type StockTarget = { id: string; version: string; unit_cny: string | null }

export function stockTargets(rows: (RedeemCode & { ledger_stock?: Omit<StockTarget, 'id'> })[]): StockTarget[] {
  if (!rows.length || rows.length > 100 || !rows.every(row => row.type === 'balance' &&
    row.status === 'unused' && row.value === rows[0].value && Number.isSafeInteger(row.id) && row.id > 0 &&
    row.ledger_stock && /^\d+$/.test(row.ledger_stock.version))) return []
  return rows.map(row => ({ id: String(row.id), version: row.ledger_stock!.version, unit_cny: row.ledger_stock!.unit_cny }))
}

export function keyConflict(error: unknown) {
  const reason = (error as {reason?:string})?.reason
  return reason === 'LEDGER_IDEMPOTENCY_CONFLICT' || reason === 'IDEMPOTENCY_KEY_CONFLICT' || reason === 'IDEMPOTENCY_KEY_REUSED'
}

export function unresolvedWrite(error: unknown) {
  const { status, reason } = (error ?? {}) as { status?: number; reason?: string }
  return !status || status >= 500 || status === 408 || (status === 409 &&
    !['LEDGER_VERSION_CONFLICT','LEDGER_PREVIEW_EXPIRED','LEDGER_CODE_ALREADY_SOLD','LEDGER_ALREADY_REVERSED'].includes(reason ?? ''))
}

export async function lookupOperation(operation: string, key: string) {
  const { data } = await apiClient.get('/admin/operating-ledger/operations/' + key, {
    params: new URLSearchParams({ operation })
  })
  const result = data?.result
  if (result?.status === 'not_found') return null
  if (result?.status !== 'succeeded' || result.operation !== operation) throw new Error('Unconfirmed operation')
  return result
}

export function batchStorageKey() {
  const id = JSON.parse(localStorage.getItem('auth_user') ?? 'null')?.id
  if (!Number.isSafeInteger(id) || id <= 0) throw new Error('Missing actor')
  return 'ledger.pending.codes.' + id
}

export function confirmedCodes(result: { status?: string; codes?: RedeemCode[] } | undefined, count: number, value: number) {
  const codes = result?.codes
  if (result?.status !== 'succeeded' || !Array.isArray(codes) || codes.length !== count ||
    !codes.every(code => code?.type === 'balance' && typeof code.code === 'string' && code.code.trim() && code.value === value) ||
    new Set(codes.map(code => code.code)).size !== count) throw new Error('Unconfirmed batch')
  return codes
}

export function operationKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
}

export function unitCents(value: string) {
  if (!/^\d{1,9}(\.\d{1,2})?$/.test(value)) return null
  const [whole, fraction = ''] = value.split('.')
  const cents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  return cents > 0 ? cents : null
}

export async function pricingMode(signal: AbortSignal) {
  const { data } = await apiClient.get('/admin/operating-ledger/capabilities', { signal })
  const cap = data?.capabilities
  if (!cap || !Array.isArray(cap.permissions) || !cap.features) throw new Error('Invalid capabilities')
  if (cap.schema_version !== '0.2-write-1' || cap.read_only !== false || cap.features.operation_lookup !== true ||
      !['ledger:batches', 'ledger:sales', 'ledger:code_delivery'].every(role => cap.permissions.includes(role))) return 'off'
  if (cap.features.redeem_cost_preview === true) return cap.features.redeem_batches === true ? 'estimate' : 'off'
  return cap.features.priced_codes === true ? 'on' : 'off'
}

export async function pricingEnabled(signal: AbortSignal) {
  return (await pricingMode(signal)) !== 'off'
}

export async function stockReceiptEnabled(signal: AbortSignal) {
  const { data } = await apiClient.get('/admin/operating-ledger/capabilities', { signal })
  const cap = data?.capabilities
  if (!cap || !Array.isArray(cap.permissions) || !cap.features) throw new Error('Invalid capabilities')
  return cap.schema_version === '0.2-write-1' && cap.read_only === false && cap.features.sales === true &&
    cap.permissions.includes('ledger:sales')
}

export async function issuePricedCodes(count: number, value: number, days: number | null | undefined, price: CodePrice, key: string) {
  const { data } = await apiClient.post(ownerBase + '/codes', {
    count, value, type: 'balance', ...(days ? { expires_in_days: days } : {}),
    ...price, idempotency_key: key
  }, { headers: { 'Idempotency-Key': key } })
  return confirmedCodes(data?.result, count, value)
}
