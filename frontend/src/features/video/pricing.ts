import type { ApiKey, Group } from '@/types'

export const resolutions = ['480p', '720p', '1080p'] as const
export type Tier = typeof resolutions[number] | 'default'
export type Rates = Partial<Record<Tier, number>>
export interface VideoModel {
  model: string
  format: 'prompt' | 'content'
  unit: 'request' | 'second'
  prices: Rates
}
export interface Tariff extends VideoModel { costs: Rates }
export interface Adapter { enabled: boolean; models?: Tariff[] }

export function isVideoGroup(group?: Group) {
  return group?.platform === 'openai' && group.subscription_type === 'standard'
}

export function supportsVideo(key: ApiKey, groups: Group[]) {
  const group = key.group ?? groups.find(g => g.id === key.group_id)
  return key.status === 'active' && !!key.key && !!key.group_id && group?.id === key.group_id &&
    (!key.group_ids?.length || (key.group_ids.length === 1 && key.group_ids[0] === key.group_id)) &&
    isVideoGroup(group)
}

export function validRates(rates: Rates, purchase?: Rates) {
  if (!rates || typeof rates !== 'object') return false
  const keys = Object.keys(rates) as Tier[]
  return keys.length > 0 && (!purchase || Object.keys(purchase).length === keys.length) &&
    keys.every(k => (k === 'default' ? keys.length === 1 : resolutions.some(r => r === k)) &&
      positive(rates[k]) && (!purchase || positive(purchase[k])))
}

function positive(n: unknown): n is number {
  return typeof n === 'number' && Number.isFinite(n) && n > 0
}

export function validModel(m: VideoModel) {
  return m && typeof m.model === 'string' && m.model.trim() !== '' && m.model.trim() === m.model &&
    (m.format === 'prompt' || m.format === 'content') &&
    (m.unit === 'request' || m.unit === 'second') && validRates(m.prices)
}

// Keep fractional credits exact even for small rates returned in scientific notation.
export function credits(price: number, count = 1) {
  const [base, exponent] = String(price).split('e')
  const [whole, fraction = ''] = base.split('.')
  const scale = fraction.length - Number(exponent || 0)
  const digits = String(BigInt(whole + fraction) * BigInt(count))
  if (scale <= 0) return digits + '0'.repeat(-scale)
  const padded = digits.padStart(scale + 1, '0')
  return (padded.slice(0, -scale) + '.' + padded.slice(-scale)).replace(/\.?0+$/, '')
}

export function https(value: unknown): value is string {
  if (typeof value !== 'string' || !/^https:\/\/[^/]/i.test(value) || /[\s\\]/.test(value)) return false
  try {
    const url = new URL(value)
    return !!url.hostname && !url.username && !url.password
  } catch {
    return false
  }
}
