import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AdminPaymentPlansView from '../AdminPaymentPlansView.vue'
import { adminPaymentAPI } from '@/api/admin/payment'

const { getPlans, getConfig, getGroups } = vi.hoisted(() => ({
  getPlans: vi.fn(),
  getConfig: vi.fn(),
  getGroups: vi.fn(),
}))

vi.mock('@/api/admin/payment', () => ({
  adminPaymentAPI: {
    updatePlan: vi.fn(),
    deletePlan: vi.fn(),
    getPlans,
    getConfig,
  },
}))

vi.mock('@/api/admin', () => ({
  default: {
    groups: {
      getAll: getGroups,
    },
  },
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

const DataTableStub = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.id">
        <slot name="cell-price" :value="row.price" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `,
}

describe('AdminPaymentPlansView', () => {
  beforeEach(() => {
    getGroups.mockResolvedValue([])
    getConfig.mockResolvedValue({ data: {} })
    getPlans.mockResolvedValue({
      data: [
        {
          id: 1,
          name: 'CNY plan',
          group_id: 1,
          price: 499,
          original_price: 599,
          currency: 'CNY',
          validity_days: 30,
          validity_unit: 'day',
          sort_order: 0,
          for_sale: true,
          features: [],
        },
        {
          id: 2,
          name: 'Legacy plan',
          group_id: 1,
          price: 10,
          original_price: 0,
          currency: '',
          validity_days: 30,
          validity_unit: 'day',
          sort_order: 0,
          for_sale: false,
          features: [],
        },
      ],
    })
  })

  it('keeps a failed listing change open, supports retry and never deletes on cancel', async () => {
    const update = vi.mocked(adminPaymentAPI.updatePlan)
    update.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(AdminPaymentPlansView, { global: { plugins: [createPinia()], stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Icon: true, PlanEditDialog: true,
      RowActions: { template: '<div data-options><slot /></div>' },
      ConfirmDialog: { props: ['show', 'busy'], template: `<section v-if="show" data-dialog><slot /><button data-yes :disabled="busy" @click="$emit('confirm')" /><button data-no @click="$emit('cancel')" /></section>` }
    } } })
    await flushPromises()
    await wrapper.get('select').setValue('off')
    expect(wrapper.findAll('[data-options]')).toHaveLength(1)
    await wrapper.get('[data-options] button').trigger('click')
    expect(wrapper.get('[data-dialog]').text()).toContain('Legacy plan')
    expect(update).not.toHaveBeenCalled()
    await wrapper.get('[data-yes]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    await wrapper.get('[data-yes]').trigger('click')
    await flushPromises()
    expect(update).toHaveBeenLastCalledWith(2, { for_sale: true })
    expect(wrapper.find('[data-dialog]').exists()).toBe(false)
    await wrapper.findAll('[data-options] button')[1].trigger('click')
    await wrapper.get('[data-no]').trigger('click')
    expect(adminPaymentAPI.deletePlan).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('uses the configured currency symbol and keeps legacy prices in USD', async () => {
    const wrapper = mount(AdminPaymentPlansView, {
      global: {
        plugins: [createPinia()],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          DataTable: DataTableStub,
          ConfirmDialog: true,
          GroupBadge: true,
          Icon: true,
          PlanEditDialog: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('¥499.00CNY')
    expect(wrapper.text()).toContain('¥599.00')
    expect(wrapper.text()).toContain('$10.00')
  })
})
