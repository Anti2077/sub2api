import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import type { UsageLog, UserErrorRequest } from '@/types'
import UserDashboardRecentUsage from '../UserDashboardRecentUsage.vue'

const { clipboard } = vi.hoisted(() => ({ clipboard: vi.fn() }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: clipboard }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/utils/format', () => ({ formatDateTime: (value: string) => value }))

const base = {
  id: 11, model: 'Atlas', created_at: '2026-12-18T18:42:06+08:00', input_tokens: 40, output_tokens: 0,
  request_id: 'demo-alpha', actual_cost: .00000452, total_cost: .0000226,
} as UsageLog
const failure = { id: 22, model: 'Lyra', status_code: 429, category: 'rate', key_name: 'Studio' } as unknown as UserErrorRequest
const props = {
  mode: 'usage' as const, allowErrors: true, failed: false, loading: false,
  startDate: '2026-12-12', endDate: '2026-12-18', data: [base, failure],
}
const RouterLink = { props: ['to'], template: '<a><slot /></a>' }
const render = () => mount(UserDashboardRecentUsage, { props, global: { stubs: { RouterLink } } })

afterEach(() => { clipboard.mockReset(); vi.useRealTimers() })

it('keeps date and request mode on drill-through, never displaying disallowed errors', async () => {
  const view = render()
  await view.get('.request-modes button:last-child').trigger('click')
  expect(view.emitted('update:mode')).toEqual([['errors']])
  await view.setProps({ mode: 'errors' })
  expect(view.get('summary').text()).toContain('429')
  expect(view.find('.request-id').exists()).toBe(false)
  expect(view.getComponent(RouterLink).props('to')).toEqual({ path: '/usage', query: { start_date: props.startDate, end_date: props.endDate, tab: 'errors' } })
  await view.setProps({ allowErrors: false })
  expect(view.find('.request-modes, .issue').exists()).toBe(false)
  expect(view.text()).not.toContain('Studio')
  expect(view.getComponent(RouterLink).props('to').query.tab).toBe('usage')
  view.unmount()
})

it('does not expose stale records during loading, errors or recovery', async () => {
  const view = render()
  await view.setProps({ loading: true, failed: true })
  expect(view.attributes('aria-busy')).toBe('true')
  expect(view.find('details, [role=alert]').exists()).toBe(false)
  await view.setProps({ loading: false })
  await view.get('[role=alert] button').trigger('click')
  expect(view.emitted('retry')).toHaveLength(1)
  expect(view.find('details').exists()).toBe(false)
  await view.setProps({ failed: false, data: [] })
  expect(view.get('[role=status]').text()).toBe('dashboard.noUsageRecords')
  await view.setProps({ mode: 'errors' })
  expect(view.get('[role=status]').text()).toBe('usage.errors.empty')
  view.unmount()
})

it('keeps tiny charges and true zero distinct from unavailable values', async () => {
  const view = render()
  expect(view.get('summary').text()).toContain('$0.00000452')
  await view.setProps({ data: [{ ...base, actual_cost: NaN, total_cost: 0, input_tokens: NaN }] })
  expect(view.get('.text-right strong').text()).toBe('dashboard.actual —')
  expect(view.get('.text-right .caption').text()).toContain('$0.0000')
  expect(view.get('dl').text()).not.toContain('NaN')
  expect(view.get('dl').text()).toContain('— / 0')
  view.unmount()
})

it('copies the full request ID and expires only the latest feedback', async () => {
  vi.useFakeTimers()
  const view = render()
  const other = { ...base, id: 12, request_id: 'demo-' + 'a'.repeat(80) }
  await view.setProps({ data: [base, other] })
  let finish!: (value: boolean) => void
  clipboard.mockReturnValueOnce(new Promise<boolean>(resolve => { finish = resolve })).mockResolvedValueOnce(true)
  const buttons = view.findAll('.tide-copy')
  await buttons[0].trigger('click')
  await buttons[1].trigger('click')
  finish(false)
  await flushPromises()
  expect(clipboard).toHaveBeenLastCalledWith(other.request_id)
  expect(buttons[0].text()).toBe('common.copy')
  expect(buttons[1].text()).toBe('dashboard.lens.copied')
  await vi.advanceTimersByTimeAsync(1800)
  expect(view.find('.is-copied').exists()).toBe(false)
  view.unmount()
})

it('clears a refused copy when switching modes and ignores late completions', async () => {
  const view = render()
  clipboard.mockRejectedValueOnce(new Error('denied'))
  await view.get('.tide-copy').trigger('click')
  await flushPromises()
  expect(view.get('.tide-copy').text()).toBe('common.copyFailed')
  let finish!: (value: boolean) => void
  clipboard.mockReturnValueOnce(new Promise<boolean>(resolve => { finish = resolve }))
  await view.get('.tide-copy').trigger('click')
  await view.setProps({ mode: 'errors' })
  finish(true)
  await view.setProps({ mode: 'usage' })
  await flushPromises()
  expect(view.get('.tide-copy').text()).toBe('common.copy')
  view.unmount()
})
