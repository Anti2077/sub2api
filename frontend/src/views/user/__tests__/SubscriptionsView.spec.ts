import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import SubscriptionsView from '../SubscriptionsView.vue'

const list = vi.hoisted(() => vi.fn())
const settings = vi.hoisted(() => ({ payment_enabled: true, subscription_enabled: true }))
vi.mock('@/api/subscriptions', () => ({ default: { getMySubscriptions: list } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: settings }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string, params?: object) => key + (params ? JSON.stringify(params) : '') })
}))

const subscription = {
  id: 1, status: 'active', group_id: 7, group: { name: 'Demo', daily_limit_usd: 10 },
  starts_at: new Date().toISOString(), expires_at: new Date(Date.now() + 3600000).toISOString(),
  daily_usage_usd: 12, daily_window_start: null
}
function render() {
  return mount(SubscriptionsView, { global: { stubs: {
    AppLayout: { template: '<div><slot /></div>' }, Icon: true,
    RouterLink: { name: 'RouterLink', props: ['to'], template: '<a><slot /></a>' }
  } } })
}

describe('subscription journeys', () => {
  it('distinguishes an error from an empty list and retries into the correct group', async () => {
    settings.payment_enabled = true
    list.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([subscription])
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).not.toContain('userSubscriptions.noActiveSubscriptions')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('100')
    expect(wrapper.text()).toContain('$0.00')
    expect(wrapper.text()).toContain('userSubscriptions.quotaEndsIn')
    expect(wrapper.text()).not.toContain('userSubscriptions.resetIn')
    expect(wrapper.findAllComponents({ name: 'RouterLink' }).at(-1)?.props('to')).toEqual({ path: '/purchase', query: { tab: 'subscription', group: '7' } })
    wrapper.unmount()
  })

  it('never presents missing group data as unlimited or offers payment when disabled', async () => {
    settings.payment_enabled = false
    list.mockResolvedValueOnce([{ ...subscription, group: undefined }])
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('userSubscriptions.missingQuota')
    expect(wrapper.text()).not.toContain('userSubscriptions.unlimitedDesc')
    expect(wrapper.find('a').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows expired and suspended plans without active renewal controls', async () => {
    settings.payment_enabled = true
    list.mockResolvedValueOnce([{ ...subscription, expires_at: '2000-01-01' }, { ...subscription, id: 2, status: 'suspended' }])
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('userSubscriptions.status.expired')
    expect(wrapper.text()).toContain('userSubscriptions.status.suspended')
    expect(wrapper.text()).not.toContain('payment.renewNow')
    wrapper.unmount()
  })
})
