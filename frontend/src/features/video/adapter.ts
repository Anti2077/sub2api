import { credits, https, isVideoGroup, resolutions, validModel, validRates } from './pricing'
import type { Adapter, Tariff, Tier, VideoModel } from './pricing'
import type { Group } from '@/types'

export function newModel() {
  return {
    model: '', format: 'prompt' as VideoModel['format'], unit: 'request' as VideoModel['unit'],
    tiered: false,
    rows: (['default', ...resolutions] as Tier[]).map(tier => ({ tier, selected: false, price: '', cost: '' }))
  }
}

export function readAdapter(raw?: unknown) {
  const saved = raw as Adapter | undefined
  const models = Array.isArray(saved?.models) ? saved.models.map(m => {
    const draft = newModel()
    if (!validModel(m) || !m.costs || !validRates(m.prices, m.costs)) return draft
    draft.model = m.model
    draft.unit = m.unit
    draft.format = m.format
    draft.tiered = !m.prices.default
    // Preserve catalog tiers unknown to the older account editor on round trips.
    for (const tier of Object.keys(m.prices)) {
      if (!draft.rows.some(row => row.tier === tier)) draft.rows.push({ tier, selected: false, price: '', cost: '' })
    }
    for (const row of draft.rows) {
      const price = m.prices[row.tier]
      const cost = m.costs[row.tier]
      if (price && cost) {
        row.selected = true
        row.price = credits(price)
        row.cost = credits(cost)
      }
    }
    return draft
  }) : []
  return { enabled: saved?.enabled === true, configured: !!saved, models: models.length ? models : [newModel()] }
}

export type VideoDraft = ReturnType<typeof readAdapter>

function amount(input: string) {
  const value = Number(input)
  return /^\d+(?:\.\d{1,8})?$/.test(input) && Number.isFinite(value) && value > 0 &&
    credits(value) === input.replace(/^0+(?=\d)/, '').replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '')
    ? value : null
}

export function buildAdapter(draft: VideoDraft, base: string, ids: number[], groups: Group[]):
  { error: string; index?: number } | { adapter?: Adapter } {
  if (!draft.enabled && !draft.configured) return {}
  const models: Tariff[] = []
  const off = { adapter: { enabled: false } }
  if (draft.enabled) {
    if (!https(base.trim()) || !/^https:\/\/[^/?#]+(?:\/v1)?\/?$/i.test(base.trim())) return { error: 'base' }
    if (ids.length !== 1 || !isVideoGroup(groups.find(g => g.id === ids[0]))) return { error: 'group' }
  }
  for (const [index, m] of draft.models.entries()) {
    const model = m.model.trim()
    if (!model || model.includes('*') || models.some(item => item.model === model)) {
      return draft.enabled ? { error: 'unique', index } : off
    }
    const item: Tariff = { model, unit: m.unit, format: m.format, prices: {}, costs: {} }
    for (const row of m.rows) {
      if (!(m.tiered ? row.tier !== 'default' && row.selected : row.tier === 'default')) continue
      const price = amount(row.price.trim())
      const cost = amount(row.cost.trim())
      if (!price || !cost) return draft.enabled ? { error: 'amount', index } : off
      item.prices[row.tier] = price
      item.costs[row.tier] = cost
    }
    if (!validModel(item)) return draft.enabled ? { error: 'tiers', index } : off
    models.push(item)
  }
  if (!models.length) return draft.enabled ? { error: 'unique', index: 0 } : off
  return { adapter: { enabled: draft.enabled, models } }
}

export function applyAdapter(adapter: Adapter | undefined, credentials: Record<string, unknown>, extra?: Record<string, unknown>) {
  if (!adapter) return extra
  if (adapter.enabled && adapter.models) {
    credentials.model_mapping = Object.fromEntries(adapter.models.map(m => [m.model, m.model]))
  }
  return { ...extra, video_adapter: adapter }
}
