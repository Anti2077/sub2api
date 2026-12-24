import { it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import Ledger from '../OperatingLedger.vue'
vi.mock('@/i18n', () => ({ getLocale: () => 'zh' }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))
it.each(['LEDGER_UNAVAILABLE', 'LEDGER_READ_UNAVAILABLE', 'ERR_NETWORK'])('handles %s via client', async reason => {
  const old = apiClient.defaults.adapter
  const paths: string[] = []
  apiClient.defaults.adapter = async config => {
    const url = config.url || ''
    paths.push(url)
    if (url.endsWith('/capabilities') || (url.endsWith('/summary') && reason === 'LEDGER_UNAVAILABLE')) {
      const data = url.endsWith('/capabilities')
        ? { capabilities: { schema_version: '0.2-write-1', permissions: ['ledger:read'], features: { summary: true, recorded_monthly_subtotals: true } } }
        : { schema_version: '0.2-read-2', period: Object.fromEntries(config.params), observed_request_count: '1', completeness: { requests: {} }, as_of: '2026-12-24T00:00:00Z' }
      return { config, status: 200, headers: {}, statusText: 'OK', data: { code: 0, data } }
    }
    if (reason === 'ERR_NETWORK') throw { config, code: reason }
    throw { config, response: { status: 503, headers: {}, data: { reason, message: 'private SQL', metadata: { request_id: 'safe-123', retryable: 'true' } } } }
  }
  const app = mount(Ledger, { global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { nav: { ledger: '经营核算' } } } })] } })
  try {
    await flushPromises()
    expect(paths.at(-1)).toContain(reason === 'LEDGER_UNAVAILABLE' ? '/monthly' : '/summary')
    const alert = app.get('[role=alert]').text()
    expect(alert).not.toMatch(/private|SQL|初始化/)
    expect(alert).toContain(reason === 'ERR_NETWORK' ? '读取失败' : '暂不可用')
    if (reason !== 'ERR_NETWORK') expect(alert).toContain('safe-123')
  } finally {
    app.unmount()
    apiClient.defaults.adapter = old
  }
})

it.each(['pending', 'failed', 'stale', 'refreshFailed', 'current', 'readonly'])('read-2 %s', async state => {
  const old = apiClient.defaults.adapter
  const readonly = state === 'readonly'
  let calls = 0
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  apiClient.defaults.adapter = async config => {
    const url = config.url || ''
    const period = Object.fromEntries(config.params)
    const ok = (data: unknown) => ({ config, status: 200, headers: {}, statusText: 'OK', data: { code: 0, data } })
    if (url.endsWith('/capabilities')) return ok({ capabilities: {
      schema_version: readonly ? '0.2-read-2' : '0.2-write-1', read_only: readonly,
      permissions: ['ledger:read','ledger:batches'], features: { summary: true, operation_lookup: true, recorded_monthly_subtotals: !readonly }
    } })
    if (url.endsWith('/summary')) return ok({
      schema_version: '0.2-read-2', period, observed_request_count: '1', completeness: { requests: {} },
      as_of: '2026-12-24T00:00:00Z', runtime: { status: 'active', version: 2, last_success: null },
      financial_cutover_status: 'pending', recorded_subtotals: { complete: false,
        cash_in: { status: 'known', amount: '12.34', currency: 'CNY' },
        cash_out: { status: 'unknown', amount: null, currency: 'CNY' } }
    })
    calls++
    const metadata = { request_id: 'safe-42', retry_after_ms: 2000 }
    if (calls === 1 && state === 'pending') return { ...ok(null), status: 202,
      data: { code: 'LEDGER_REPORT_PENDING', metadata: { ...metadata, reason: 'LEDGER_REPORT_PENDING' } } }
    if (calls === 1 && state === 'failed') throw { config, response: { status: 503, headers: {},
      data: { code: 'LEDGER_REPORT_UNAVAILABLE', metadata: { ...metadata, reason: 'LEDGER_REPORT_GENERATION_FAILED' } } } }
    return ok({ result: { period, snapshot_status: ['stale','refreshFailed'].includes(state) ? 'stale' : 'current',
      refresh_status: state === 'stale' ? 'pending' : state === 'refreshFailed' ? 'failed' : 'idle' } })
  }
  const app = mount(Ledger, { global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { nav: { ledger: '经营核算' } } } })] } })
  try {
    await flushPromises()
    if (state === 'pending' || state === 'failed') {
      expect(app.text()).toContain(state === 'pending' ? '正在生成' : '生成失败')
      expect(app.text()).toContain('safe-42')
      const retry = app.get('header button')
      if (state === 'pending') {
        await vi.advanceTimersByTimeAsync(1999)
        expect(retry.attributes('disabled')).toBeDefined()
        await vi.advanceTimersByTimeAsync(1)
      }
      await retry.trigger('click')
      await flushPromises()
      expect(calls).toBe(2)
      expect(app.text()).not.toContain('safe-42')
    }
    if (readonly) {
      expect(calls).toBe(0)
      expect(app.text()).not.toContain('去发兑换码')
    }
    expect(app.text()).toContain('运行中')
    expect(app.text()).toContain('不代表完整利润')
    expect(app.text()).toContain('¥12.34')
    expect(app.text()).toContain('现金流出 · 待核')
    expect(app.text()).not.toContain('¥0')
    expect(app.text().includes('旧快照')).toBe(['stale','refreshFailed'].includes(state))
    if (state === 'stale') expect(app.text()).toContain('正在刷新')
    if (state === 'refreshFailed') expect(app.text()).toContain('刷新失败')
  } finally {
    app.unmount()
    apiClient.defaults.adapter = old
    vi.useRealTimers()
  }
})
