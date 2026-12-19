import type { TrendDataPoint } from '@/types'

export const metrics = [
  { key: 'actual_cost', label: 'dashboard.shareCost' },
  { key: 'total_tokens', label: 'dashboard.tokens' },
  { key: 'requests', label: 'dashboard.shareRequests' },
] as const
export type UsageMetric = typeof metrics[number]['key']

export function reading(value: number, metric: UsageMetric, precise = false) {
  if (!Number.isFinite(value)) return '—'
  if (metric !== 'actual_cost') return value.toLocaleString()
  const digits = precise ? 8 : 4
  if (value !== 0 && Math.abs(value) < 10 ** -digits) return `${value < 0 ? '−' : ''}<$${(10 ** -digits).toFixed(digits)}`
  return `$${value.toFixed(digits).replace(/(\.\d{4}\d*?)0+$/, '$1')}`
}

export function difference(current: number, base: number, metric: UsageMetric) {
  if (!Number.isFinite(current) || !Number.isFinite(base)) return '—'
  const delta = metric === 'actual_cost' ? Number((current - base).toFixed(8)) : current - base
  if (!delta && current !== base) return `${current > base ? '+' : '−'}<$0.00000001`
  return `${delta > 0 ? '+' : delta < 0 ? '−' : ''}${reading(Math.abs(delta), metric, true)}`
}

export function buildPlot(points: TrendDataPoint[], metric: UsageMetric) {
  const values = points.map(point => point[metric])
  const peak = values.reduce((high, value) => Number.isFinite(value) ? Math.max(high, value) : high, 0)
  const floor = values.reduce((low, value) => Number.isFinite(value) ? Math.min(low, value) : low, 0)
  const span = peak - floor || 1
  const baseline = 148 + 136 * floor / span
  const coordinates = values.map((value, position) => ({
    left: values.length === 1 ? 250 : position * 500 / (values.length - 1),
    top: Number.isFinite(value) ? baseline - 136 * value / span : null,
  }))
  const lines: string[] = []
  const fills: string[] = []
  const isolated: number[] = []
  let start = 0
  let commands: string[] = []
  coordinates.forEach(({ left, top }, position) => {
    if (top === null) return
    if (!commands.length) start = position
    commands.push(`${commands.length ? 'L' : 'M'}${left} ${top}`)
    if (coordinates[position + 1]?.top != null) return
    if (start === position) isolated.push(position)
    else {
      lines.push(commands.join(' '))
      fills.push(`${commands.join(' ')} V${baseline} H${coordinates[start].left}Z`)
    }
    commands = []
  })
  return { coordinates, line: lines.join(' '), area: fills.join(' '), isolated, baseline }
}
