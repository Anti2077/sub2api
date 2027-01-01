import { legacyLabel } from './legacy'
import type { Offer } from '../video/directory'
import { credits, resolutionKey } from '../video/pricing'
import type { Group } from '@/types'

export type Media = 'image' | 'video'
export interface Metadata {
  variants?: import('./variants').Variant[]
  disabled_reason?: string
  media_type?: Media
  brand?: string
  icon_key?: string
  available?: boolean
  group_id: number
  group_name: string
  model: string
  price_cny?: number
}

export interface ImageOffer extends Metadata {
  media_type: 'image'
  unit: 'image'
  prices: Record<string, number>
  sizes: string[]
  qualities?: string[]
  max_images?: number
  supports_edit?: boolean
}

export type Product = Offer | ImageOffer

// Structured metadata wins, including an explicit text-only declaration.
// Legacy labels are only a display hint, never a grant to submit a request.
export function mediaKind(_name: string, type?: string, billing?: string | null, unit?: string): Media | undefined {
  if (type) return type === 'image' || type === 'video' ? type : undefined
  if (billing === 'image' || billing === 'video') return billing
  if (billing === 'token') return
  if (unit === 'image') return 'image'
}

export function groupKind(group: Partial<Group>, videos: Offer[], images: ImageOffer[]) {
  if ('media_models' in group || group.media_type) return mediaKind('', group.media_type)
  if ((!group.platform || group.platform === 'openai') && (!group.subscription_type || group.subscription_type === 'standard') &&
    videos.some(o => o.group_id === group.id)) return 'video'
  if (images.some(o => o.group_id === group.id)) return 'image'
  return legacyLabel(group.name ?? '') ?? (group.image_count_billing && group.allow_image_generation ? 'image' : undefined)
}

// Only public labels belong in the media UI. Never display account descriptions or endpoints.
export function publicName(name: string, fallback: string) {
  return /monoai|cordapp|https?:|上游|线路|内部|专线|采购|账号|@|(?:^|[ /])(?:supplier|vendor|internal|upstream|purchase|account)\b/i.test(name) ? fallback : name
}

export function validMeta(m: Metadata, type: Media) {
  return !!m && !m.disabled_reason && (!m.media_type || m.media_type === type) &&
    (m.available === true || (m.available === undefined && !m.media_type && type === 'video')) &&
    Number.isSafeInteger(m.group_id) && m.group_id > 0 &&
    typeof m.group_name === 'string' && !!m.group_name.trim() &&
    typeof m.model === 'string' && !!m.model.trim() && m.model === m.model.trim() &&
    !!publicName(m.model, '') && !m.model.includes('*') &&
    (m.price_cny == null || (Number.isFinite(m.price_cny) && m.price_cny > 0))
}

function labels(list: unknown): list is string[] {
  return Array.isArray(list) && list.every(v => typeof v === 'string' && !!v.trim() && !!publicName(v, '')) &&
    new Set(list).size === list.length
}

export function validImage(m: ImageOffer) {
  if (!validMeta(m, 'image') || m.media_type !== 'image' || m.unit !== 'image' ||
    !labels(m.sizes) || !m.sizes.length || (m.qualities != null && !labels(m.qualities)) ||
    (m.supports_edit != null && typeof m.supports_edit !== 'boolean') ||
    (m.max_images != null && (!Number.isSafeInteger(m.max_images) || m.max_images < 1)) ||
    !m.prices || typeof m.prices !== 'object' || Array.isArray(m.prices)) return false
  const keys = Object.keys(m.prices)
  return keys.length > 0 && keys.every(k => (k === 'default' ? keys.length === 1 : m.sizes.includes(k)) &&
    Number.isFinite(m.prices[k]) && m.prices[k] > 0)
}

export function videoSizes(o: Offer) {
  const keys = o.resolutions ?? (o.prices.default ? [] : Object.keys(o.prices))
  return keys.filter(k => resolutionKey(k) && !!(o.prices.default ?? o.prices[k]))
}

export function sizes(o: Product) {
  return o.unit === 'image' ? o.sizes.filter(k => !!(o.prices.default ?? o.prices[k])) : videoSizes(o)
}

export function amount(o: Product, size: string) {
  return o.prices.default ?? (o.prices as Record<string, number>)[size]
}

export function priceLabel(o: Product, size: string, t: (k: string) => string) {
  const price = amount(o, size)
  if (!sizes(o).includes(size) || !Number.isFinite(price)) return t('video.noQuote')
  const label = credits(price) + ' ' + t('video.balance')
  const currency = o.price_cny && new Set(Object.values(o.prices)).size === 1
    ? '¥' + (o.unit === 'image' && o.price_cny < 1 && +o.price_cny.toFixed(2) === o.price_cny
      ? o.price_cny.toFixed(2) : credits(o.price_cny)) : ''
  return (currency ? currency + (o.price_cny === price ? '' : ' (' + label + ')') : label) +
    ' / ' + t('video.units.' + o.unit)
}
