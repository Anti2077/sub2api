import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AdminOrdersView from '../AdminOrdersView.vue'

enableAutoUnmount(afterEach)
const api = vi.hoisted(() => ({ getOrders: vi.fn(), getOrder: vi.fn(), cancelOrder: vi.fn(), retryRecharge: vi.fn(), refundOrder: vi.fn() }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: api, default: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn(), showInfo: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))

const order = { id: 21, status: 'PENDING', order_type: 'balance', amount: 10, pay_amount: 71, currency: 'CNY', out_trade_no: 'demo-21', created_at: '2026-01-01', expires_at: '2026-01-02', payment_type: 'alipay' }
function mountView() {
  return mount(AdminOrdersView, { global: { stubs: {
    AppLayout: { template: '<main><slot /></main>' },
    TablePageLayout: { template: '<section><slot name="filters"/><slot name="table"/><slot name="pagination"/></section>' },
    OrderTable: { props: ['orders', 'loading', 'showUser'], template: '<article v-for="row in orders" :key="row.id">{{ row.out_trade_no }}<slot name="actions" :row="row" /></article>' },
    BaseDialog: { props: ['show'], template: '<section v-if="show" role="dialog"><slot/><slot name="footer"/></section>' },
    Pagination: true, Select: true, AdminRefundDialog: true, Icon: true, OrderStatusBadge: true
  } } })
}
beforeEach(() => {
  vi.resetAllMocks()
  api.getOrders.mockResolvedValue({ data: { items: [order], total: 1 } })
})

describe('admin order actions', () => {
  it('shows both amount units and never cancels on dismissal', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.findAll('article button')[1].trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain('demo-21')
    expect(dialog.text()).toContain('71.00 CNY')
    expect(dialog.text()).toContain('$10.00')
    await dialog.findAll('button')[0].trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(api.cancelOrder).not.toHaveBeenCalled()
  })

  it('submits only the confirmed failed order once and refreshes after a lost response', async () => {
    api.getOrders.mockResolvedValueOnce({ data: { items: [{ ...order, status: 'FAILED' }], total: 1 } })
    api.retryRecharge.mockRejectedValue(new Error('timeout'))
    const wrapper = mountView()
    await flushPromises()
    await wrapper.findAll('article button')[1].trigger('click')
    expect(api.retryRecharge).not.toHaveBeenCalled()
    const confirm = wrapper.findAll('[role="dialog"] button')[1]
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
    await flushPromises()
    expect(api.retryRecharge.mock.calls).toEqual([[21]])
    expect(api.cancelOrder).not.toHaveBeenCalled()
    expect(api.getOrders).toHaveBeenCalledTimes(2)
  })

  it('ignores a stale list response after changing the quick filter', async () => {
    let finish!: (result: unknown) => void
    api.getOrders.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountView()
    await wrapper.get('[aria-pressed]').trigger('click')
    await flushPromises()
    finish({ data: { items: [], total: 0 } })
    await flushPromises()
    expect(api.getOrders.mock.lastCall?.[0]).toMatchObject({ page: 1, status: 'PENDING' })
    expect(wrapper.get('article').text()).toContain('demo-21')
  })

  it('marks the cached detail when loading fails and retries the same ID', async () => {
    api.getOrder.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ data: { order, auditLogs: [] } })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('article button').trigger('click')
    await flushPromises()
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(api.getOrder.mock.calls).toEqual([[21], [21]])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
