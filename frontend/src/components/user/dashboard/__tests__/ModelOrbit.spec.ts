import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ModelOrbit from '../ModelOrbit.vue'
import type { ModelStat } from '@/types'

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))

const common = { input_tokens: 0, output_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0, cost: 12 }
const models: ModelStat[] = [
  { ...common, model: 'North', total_tokens: 20, actual_cost: 9, requests: 2 },
  { ...common, model: 'South', total_tokens: 60, actual_cost: 1, requests: 3 }
]

describe('ModelOrbit', () => {
  it('lifts the chart, percentage and four model readings independently', () => {
    const wrapper = mount(ModelOrbit, { props: { models } })
    const depths = wrapper.findAll('.spotlight [data-depth]').map(item => item.attributes('data-depth'))
    expect(depths).toHaveLength(6)
    expect(new Set(depths).size).toBe(6)
    const anchor = wrapper.get('.orbit-ring[data-depth="base"]:not([data-space])')
    expect(anchor.get('[data-depth="focal"]').text()).toBe('90%')
    expect(anchor.find('.share-relief:not([data-depth]) svg').exists()).toBe(true)
    expect(wrapper.find('.prism-plane .spotlight .focus-model').exists()).toBe(true)
    expect(wrapper.find('.prism-plane .items').exists()).toBe(false)
    expect(wrapper.findAll('.items .share-line')).toHaveLength(models.length)
    wrapper.unmount()
  })

  it('never draws a complete share from a partial response', async () => {
    const wrapper = mount(ModelOrbit, { props: { models: [models[0], { ...models[1], actual_cost: NaN }] } })
    expect(wrapper.get('.incomplete').attributes('role')).toBe('status')
    expect(wrapper.find('.relief, circle[data-model]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="share-percent"]').text()).toBe('—')
    await wrapper.get('[data-metric="total_tokens"]').trigger('click')
    expect(wrapper.findAll('.face')).toHaveLength(2)
    expect(wrapper.get('[data-testid="share-percent"]').text()).toBe('75%')
    wrapper.unmount()
  })

  it('restarts the sweep on metric change but not when inspecting another model', async () => {
    const wrapper = mount(ModelOrbit, { props: { models } })
    const sweep = wrapper.get('mask .reveal').element
    expect(wrapper.get('g[mask]').attributes('mask')).toBe(`url(#${wrapper.get('mask').attributes('id')})`)
    await wrapper.get('[data-model="South"]').trigger('pointerenter')
    expect(wrapper.get('mask .reveal').element).toBe(sweep)
    await wrapper.findAll('.measure button')[1].trigger('click')
    expect(wrapper.get('mask .reveal').element).not.toBe(sweep)
    wrapper.unmount()
  })
  it('previews, pins and changes metric without losing the selected model', async () => {
    const wrapper = mount(ModelOrbit, { props: { models } })
    const percent = () => wrapper.get('[data-testid="share-percent"]').text()
    expect(percent()).toBe('90%')
    await wrapper.get('[data-model="South"]').trigger('pointerenter')
    expect(percent()).toBe('10%')
    expect(wrapper.findAll('.face')[1].classes()).toContain('elevated')
    expect(wrapper.get('.share-relief').classes()).toContain('linked')
    await wrapper.get('svg').trigger('pointerleave')
    expect(percent()).toBe('90%')
    expect(wrapper.get('.share-relief').classes()).not.toContain('linked')
    await wrapper.findAll('.items button')[1].trigger('focus')
    expect(percent()).toBe('10%')
    await wrapper.findAll('.items button')[1].trigger('click')
    await wrapper.findAll('.measure button')[1].trigger('click')
    expect(percent()).toBe('75%')
    expect(wrapper.get('.items [aria-pressed="true"]').text()).toContain('South')
    await wrapper.findAll('.measure button')[2].trigger('click')
    expect(percent()).toBe('60%')
    wrapper.unmount()
  })

  it('does not invent a share when there is no spend', () => {
    const wrapper = mount(ModelOrbit, { props: { models: models.map(row => ({ ...row, actual_cost: 0 })) } })
    expect(wrapper.findAll('circle[data-model]')).toHaveLength(0)
    expect(wrapper.find('.has-arcs, .relief').exists()).toBe(false)
    expect(wrapper.get('[data-testid="share-percent"]').text()).toBe('—')
    wrapper.unmount()
  })
})
