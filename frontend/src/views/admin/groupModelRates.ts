export interface ModelRateRow { model: string; rate: number | '' }

export function modelRateRows(rates?: Record<string, number> | null): ModelRateRow[] {
  return Object.entries(rates ?? {}).map(([model, rate]) => ({ model, rate }))
}

// null means invalid input. An empty object is a deliberate reset.
export function serializeModelRates(rows: ModelRateRow[]): Record<string, number> | null {
  if (rows.length > 256) return null
  const rates = new Map<string, number>()
  for (const { model, rate } of rows) {
    const id = model.trim().toLowerCase()
    if (!/^[a-z0-9][a-z0-9._:/@+-]{0,199}$/.test(id) || rates.has(id) ||
      typeof rate !== 'number' || !Number.isFinite(rate) || rate < 0.0001 ||
      rate > 999999.9999 || Math.round(rate * 10000) / 10000 !== rate) return null
    rates.set(id, rate)
  }
  return Object.fromEntries(rates)
}
