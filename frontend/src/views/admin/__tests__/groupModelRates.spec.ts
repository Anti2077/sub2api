import { reactive } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { modelRateRows, serializeModelRates } from '../groupModelRates'
import GroupModelRates from '../GroupModelRates.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('group model rates', () => {
  it('creates an independent rate and restores inheritance on removal', async () => {
    const rows = reactive(modelRateRows())
    const wrapper = mount(GroupModelRates, { props: { modelValue: rows, defaultRate: 0.3 } })
    await wrapper.get('button').trigger('click')
    await wrapper.findAll('input')[0].setValue(' GPT-6.3-Astra ')
    await wrapper.findAll('input')[1].setValue('0.12')
    expect(serializeModelRates(rows)).toEqual({ 'gpt-6.3-astra': 0.12 })
    await wrapper.findAll('button')[1].trigger('click')
    expect(serializeModelRates(rows)).toEqual({})
  })
  it('rejects duplicate names, wildcard, zero, excess precision and blanks', () => {
    const rows = modelRateRows({ a: 0.12 })
    expect(serializeModelRates([...rows, { model: ' A ', rate: 1 }])).toBeNull()
    expect(serializeModelRates([{ model: '*', rate: 1 }])).toBeNull()
    for (const rate of [0, -1, 0.00001, Infinity, NaN, '' as const]) {
      expect(serializeModelRates([{ model: 'a', rate }])).toBeNull()
    }
  })
})
