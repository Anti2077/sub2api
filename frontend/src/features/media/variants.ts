import { legacyCnyTotal } from './legacy'
import type { Media, Metadata, Product } from './catalog'
import { publicName } from './catalog'
import { credits, https } from '../video/pricing'
import { serialize } from '../video/client'

const modes = {
  image: ['text_to_image', 'image_to_image'],
  video: ['text_to_video', 'image_to_video', 'first_last_frame', 'reference_to_video', 'video_to_video', 'extend']
}
const reasons = ['unverified', 'price_pending', 'not_enabled', 'unsupported', 'no_capacity', 'key_mismatch']
export interface AssetRule {
  type: 'image' | 'video' | 'audio'
  role: 'reference' | 'first_frame' | 'last_frame' | 'source'
  min: number
  max: number
  max_bytes?: number
  max_seconds?: number
  mime_types?: string[]
}
export interface Variant {
  id: string
  mode: string
  size?: string
  quality?: string
  ratio: string
  seconds?: number
  resolution?: string
  n?: number
  assets: AssetRule[]
  unit: 'image' | 'request' | 'second'
  cost?: number
  price_cny?: number
  price: number | null
  total_cost: number | null
  total_cny: number | null
  available: boolean
  disabled_reason?: string
}
export type Sale = Variant & { price: number; total_cost: number; total_cny: number }
type Translate = (key: string) => string
const positive = (v: unknown) => typeof v === 'number' && Number.isFinite(v) && v > 0
const token = (v: unknown): v is string => typeof v === 'string' && /^[\w.:/-]{1,160}$/.test(v) && !!publicName(v, '')
export function reason(code?: string) {
  return reasons.includes(code ?? '') ? 'video.reasons.' + code : 'video.disabled'
}

function validRule(a: AssetRule) {
  return a && ['image', 'video', 'audio'].includes(a.type) &&
    ['reference', 'first_frame', 'last_frame', 'source'].includes(a.role) &&
    Number.isSafeInteger(a.min) && a.min >= 0 && Number.isSafeInteger(a.max) && a.max >= 1 &&
    a.max >= a.min && a.max <= 100 &&
    (!['first_frame', 'last_frame'].includes(a.role) || (a.type === 'image' && a.max === 1)) &&
    (a.max_bytes == null || positive(a.max_bytes)) && (a.max_seconds == null || positive(a.max_seconds)) &&
    (a.mime_types == null || (Array.isArray(a.mime_types) && a.mime_types.length > 0 && a.mime_types.every(m => token(m) && m.startsWith(a.type + '/'))))
}
function shaped(v: Variant, kind: Media) {
  return v && token(v.id) && modes[kind].includes(v.mode) &&
    token(v.ratio) && /^(?:[1-9]\d{0,2}:[1-9]\d{0,2}|auto|adaptive)$/.test(v.ratio) &&
    Array.isArray(v.assets) && v.assets.every(validRule) &&
    new Set(v.assets.map(a => a.type + a.role)).size === v.assets.length &&
    (kind === 'image'
      ? v.unit === 'image' && v.n === 1 && token(v.size) && token(v.quality) && v.assets.every(a => a.type === 'image')
      : (v.unit === 'request' || v.unit === 'second') && token(v.resolution) &&
        Number.isSafeInteger(v.seconds) && positive(v.seconds) && v.seconds! <= 60)
}

// A present but invalid variants field must never route the row to a legacy adapter.
export function normalize(row: Product, kind: Media): Product | undefined {
  if (!row || row.media_type !== kind || !Number.isSafeInteger(row.group_id) || row.group_id <= 0 ||
      typeof row.group_name !== 'string' || !row.group_name.trim() || typeof row.model !== 'string' ||
      !row.model.trim() || row.model !== row.model.trim() || !publicName(row.model, '') || row.model.includes('*')) return
  const variants = validatedVariants(row.variants, kind)
  // Some earlier catalogs carried the unit only on the individual combinations.
  const unit = row.unit === undefined ? variants[0]?.unit : row.unit
  if (variants.some(v => v.unit !== unit)) return
  if (kind === 'image' && unit !== 'image') return
  const meta: Metadata = { group_id: row.group_id, group_name: row.group_name, model: row.model,
    available: row.available, disabled_reason: row.disabled_reason, brand: row.brand, icon_key: row.icon_key, variants }
  if (kind === 'image') return { ...meta, media_type: 'image', unit: 'image', sizes: [], prices: {} }
  const format = row.unit !== 'image' && row.format
  if (format !== 'prompt' && format !== 'content') return
  if (unit !== 'second' && unit !== 'request') return
  return { ...meta, media_type: 'video', format, unit, prices: {}, durations: [], ratios: [], supports_image: false }
}

function validatedVariants(raw: Variant[] | undefined, kind: Media) {
  if (!Array.isArray(raw)) return []
  const ids = new Set<string>()
  return raw.filter(v => {
    if (!v || !token(v.id)) return false
    if (ids.has(v.id)) throw new Error('Duplicate media variant')
    ids.add(v.id)
    return shaped(v, kind)
  })
}

export function sellable(o: Pick<Metadata, 'available' | 'disabled_reason'>, v: Variant): v is Sale {
  return o.available === true && !o.disabled_reason && v.available === true && !v.disabled_reason &&
    positive(v.price) && positive(v.total_cost) && positive(v.total_cny) && consistent(v)
}
function consistent(v: Variant) {
  const count = v.unit === 'second' ? v.seconds : 1
  if (!count || !Number.isSafeInteger(count) || count < 1 || count > 60) return false
  return Number(credits(v.price!, count)) === v.total_cost &&
    (v.cost === undefined || v.cost === v.total_cost) &&
    (v.price_cny === undefined || legacyCnyTotal(v) || (positive(v.price_cny) && Number(credits(v.price_cny, count)) === v.total_cny))
}

export function options(o?: Metadata) {
  if (!o) return []
  return (o.variants ?? []).filter((v): v is Sale => sellable(o, v))
}
export function blocked(o: Metadata, v?: Variant) {
  return reason(o.disabled_reason || v?.disabled_reason ||
    (v?.available === true && o.available === true && !sellable(o, v) ? 'price_pending' : undefined))
}
export function dimensions(v: Variant, t: Translate) {
  return [t('video.modes.' + v.mode), v.quality, v.size ?? v.resolution, v.ratio,
    v.seconds && v.seconds + ' s'].filter(Boolean).join(' · ')
}
export function quote(v: Sale, t: Translate) {
  const cny = +v.total_cny.toFixed(2) === v.total_cny ? v.total_cny.toFixed(2) : credits(v.total_cny)
  const suffix = ' / ' + t('video.units.' + v.unit)
  const balance = ' ' + t('video.balance')
  if (v.unit !== 'second' && v.total_cost === v.price && v.total_cny === v.price) return '¥' + cny + suffix
  return credits(v.price) + balance + suffix + ' · ' + t('video.sum') + ' ¥' + cny + ' (' + credits(v.total_cost) + balance + ')'
}
export function assetLabel(a: AssetRule, t: Translate) {
  return [t('video.roles.' + a.role) + ' · ' + t('video.types.' + a.type),
    a.min === a.max ? a.min : a.min + '–' + a.max, a.max_bytes && '≤ ' + a.max_bytes + ' B',
    a.max_seconds && '≤ ' + a.max_seconds + ' s', a.mime_types?.join(', ')].filter(Boolean).join(' · ')
}
export function material(v: Variant, lines: string[], key: string) {
  const assets = []
  for (const [i, rule] of v.assets.entries()) {
    const urls = (lines[i] || '').split('\n').map(url => url.trim()).filter(Boolean)
    if (urls.length < rule.min || urls.length > rule.max || urls.some(url => !https(url) || url.includes(key))) return
    for (const url of urls) assets.push({ type: rule.type, role: rule.role, url })
  }
  return assets
}

export function payload(o: Product, v: Sale, prompt: string, assets: ReturnType<typeof material>) {
  if (!assets) throw new Error('Missing assets')
  const base = o.unit === 'image'
    ? { model: o.model, prompt, size: v.size, quality: v.quality, aspect_ratio: v.ratio, n: v.n, response_format: 'b64_json' }
    : serialize(o, prompt, v.seconds!, v.ratio, v.resolution!, '')
  return { ...base, variant_id: v.id, ...(assets.length ? { assets } : {}) }
}

function signature(v: Sale) {
  return JSON.stringify([v.id, v.mode, v.resolution, v.size, v.quality, v.ratio, v.seconds, v.n,
    v.assets.map(a => [a.type, a.role, a.min, a.max, a.max_bytes, a.max_seconds, a.mime_types]),
    v.unit, v.price, v.total_cost, v.total_cny, legacyCnyTotal(v)])
}
export function matchesKey(o: Product, v: Sale, rows: Product[]) {
  if (!Array.isArray(rows) || !o.media_type) return false
  const matches = rows.filter(row => row?.model === o.model && row.group_id === o.group_id && row.media_type === o.media_type)
  if (matches.length !== 1) return false
  // Key catalogs may omit the display label. Identity was checked above.
  const fresh = normalize({ ...matches[0], group_name: o.group_name }, o.media_type)
  if (!fresh || (o.unit !== 'image' && (fresh.unit === 'image' || o.format !== fresh.format))) return false
  return options(fresh).some(candidate => signature(candidate) === signature(v))
}

// Public and bindable listings have no transport format and cannot create a submission.
export interface Listing {
  model: string
  media_type: Media
  unit: Variant['unit']
  available: boolean
  variants: Variant[]
  disabled_reason?: string
}

export function listedSales(row: Partial<Listing>): Sale[] {
  const kind = row.media_type
  if ((kind !== 'video' && kind !== 'image') || row.available !== true || row.disabled_reason) return []
  try {
    const variants = validatedVariants(row.variants, kind)
    if (variants.some(v => v.unit !== row.unit)) return []
    return variants.filter((v): v is Sale => !legacyCnyTotal(v) && sellable({ available: true }, v))
  } catch {
    return []
  }
}

export function restrictProduct<T extends Product>(offer: T, listings: Listing[] | undefined): T | undefined {
  if (!offer.variants || !Array.isArray(listings)) return
  const rows = listings.filter(row => row?.model === offer.model)
  if (rows.length !== 1 || rows[0].media_type !== offer.media_type || rows[0].unit !== offer.unit) return
  const allowed = new Set(listedSales(rows[0]).map(signature))
  const variants = options(offer).filter(v => allowed.has(signature(v)))
  if (variants.length) return { ...offer, variants }
}
