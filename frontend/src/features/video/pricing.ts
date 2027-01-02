import type { ApiKey, Group } from '@/types'

export const resolutions = ['480p', '720p', '1080p'] as const
// Old key-only traffic has no login catalog. Keep its defaults isolated here.
export const legacyDefaults = { resolution: '720p', seconds: 5, ratios: ['16:9', '9:16', '1:1'] }
export type Tier = string
export function resolutionKey(value: unknown): value is string {
  return typeof value === 'string' && /^[a-z0-9][a-z0-9._-]{0,63}$/i.test(value) &&
    value !== 'default' && !Object.prototype.hasOwnProperty.call(Object.prototype, value)
}
export type Rates = Partial<Record<Tier, number>>
export interface VideoLimits {
  resolutions?: string[]
  ratios?: string[]
  durations?: number[]
  supports_image?: boolean
}

export function validLimits(item: VideoLimits) {
  return (item.resolutions === undefined || (Array.isArray(item.resolutions) && item.resolutions.length > 0 &&
      item.resolutions.every(resolutionKey) && new Set(item.resolutions).size === item.resolutions.length)) &&
    (item.durations === undefined || (Array.isArray(item.durations) && item.durations.length > 0 &&
      item.durations.every(n => Number.isInteger(n) && n >= 1 && n <= 60))) &&
    (item.ratios === undefined || (Array.isArray(item.ratios) && item.ratios.length > 0 &&
      item.ratios.every(r => typeof r === 'string' && /^[1-9]\d{0,2}:[1-9]\d{0,2}$/.test(r)))) &&
    (item.supports_image === undefined || typeof item.supports_image === 'boolean')
}

export interface VideoModel extends VideoLimits {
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
  if (!rates || Array.isArray(rates) || typeof rates !== 'object') return false
  const keys = Object.keys(rates) as Tier[]
  return keys.length > 0 && (!purchase || Object.keys(purchase).length === keys.length) &&
    keys.every(k => (k === 'default' ? keys.length === 1 : resolutionKey(k)) &&
      positive(rates[k]) && (!purchase || positive(purchase[k])))
}

function positive(n: unknown): n is number {
  return typeof n === 'number' && Number.isFinite(n) && n > 0
}

export function legacyChoices(m: VideoModel) {
  if (m.resolutions) return m.resolutions
  if (m.prices.default != null) return [legacyDefaults.resolution, ...resolutions.filter(r => r !== legacyDefaults.resolution)]
  return Object.keys(m.prices).filter(resolutionKey)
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
