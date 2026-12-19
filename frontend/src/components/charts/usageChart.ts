import type { UserBreakdownParams } from '@/api/admin/dashboard'
import type { UserSpendingRankingItem } from '@/types'

export type DistributionMetric = 'tokens' | 'actual_cost'
export type DistributionKind = 'model' | 'group' | 'endpoint' | 'ranking'

export interface DistributionRow {
  id: string | number
  name: string
  requests: number
  total_tokens: number
  actual_cost: number
  account_cost?: number
  cost?: number
  query?: UserBreakdownParams
  user?: UserSpendingRankingItem
  other?: boolean
}

const palette = ['#3b82f6', '#13ad9b', '#f49d45', '#8973dc', '#e26786', '#42b9df', '#799b47', '#6771c8']

export function swatch(index: number) {
  return palette[index] ?? `hsl(${Math.round((index * 137.508) % 360)}, 63%, 54%)`
}

export function finite(value: unknown) {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

export function tokens(value: number) {
  const count = finite(value)
  if (count >= 1e9) return `${(count / 1e9).toFixed(2)}B`
  if (count >= 1e6) return `${(count / 1e6).toFixed(2)}M`
  if (count >= 1e3) return `${(count / 1e3).toFixed(2)}K`
  return count.toLocaleString()
}

export function money(value?: number | null) {
  if (value == null || !Number.isFinite(value)) return '—'
  if (value >= 1000) return `$${(value / 1000).toFixed(2)}K`
  return `$${value.toFixed(value >= 1 ? 2 : value >= .01 ? 3 : 4)}`
}

export function share(value: number, total: number) {
  return total > 0 ? `${(100 * value / total).toFixed(1)}%` : '—'
}
