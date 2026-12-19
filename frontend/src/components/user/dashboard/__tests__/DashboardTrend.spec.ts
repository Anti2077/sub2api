import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DashboardTrend from '../DashboardTrend.vue'
import { buildPlot, difference, reading } from '../usageLens'
import type { TrendDataPoint } from '@/types'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const points: TrendDataPoint[] = [30, 50, 10].map((value, index) => ({
  date: `2026-12-1${index}`, requests: value / 10, cost: value / 4, actual_cost: value / 20,
  total_tokens: value, input_tokens: value, output_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0,
}))

describe('usage lens', () => {
  it('distinguishes missing data, zero and small amounts', () => {
    expect(reading(NaN, 'actual_cost')).toBe('—')
    expect(reading(0, 'actual_cost')).toBe('$0.0000')
    expect(reading(.000001, 'actual_cost')).toBe('<$0.0001')
    expect(difference(2.9064535, 2.5927344, 'actual_cost')).toBe('+$0.3137191')
    expect(difference(2.5927344, 2.9064535, 'actual_cost')).toBe('−$0.3137191')
    expect(difference(.000000001, 0, 'actual_cost')).toBe('+<$0.00000001')
    expect(difference(0, 0, 'actual_cost')).toBe('$0.0000')
    expect(difference(0, NaN, 'requests')).toBe('—')
  })

  it('tracks only the active touch and stops on cancellation', async () => {
    const view = mount(DashboardTrend, { props: { points } })
    const plot = view.get('.plot')
    vi.spyOn(plot.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(20, 0, 100, 100))
    const touch = { pointerType: 'touch', pointerId: 7, isPrimary: true, button: 0 }
    await plot.trigger('pointerdown', { ...touch, clientX: 5 })
    expect(view.get('time').text()).toBe(points[0].date)
    await plot.trigger('pointermove', { ...touch, pointerId: 8, clientX: 120 })
    expect(view.get('time').text()).toBe(points[0].date)
    await plot.trigger('pointermove', { ...touch, clientX: 70 })
    expect(view.get('time').text()).toBe(points[1].date)
    await plot.trigger('pointercancel', touch)
    await plot.trigger('pointermove', { ...touch, clientX: 120 })
    expect(view.get('time').text()).toBe(points[1].date)
    view.unmount()
  })

  it('does not offer a missing sample as a baseline and still allows genuine zero', async () => {
    const samples = [{ ...points[0], total_tokens: 0 }, { ...points[1], total_tokens: NaN }]
    const view = mount(DashboardTrend, { props: { points: samples } })
    expect(view.get('.pin').attributes('disabled')).toBeDefined()
    expect(view.find('.marker').exists()).toBe(false)
    await view.get('input').setValue('0')
    await view.get('.pin').trigger('click')
    await view.get('input').setValue('1')
    expect(view.get('.comparison').text()).toContain('—')
    await view.get('.pin').trigger('click')
    expect(view.find('.comparison').exists()).toBe(false)
    view.unmount()
  })

  it('leaves a visible gap between disjoint samples', () => {
    const plot = buildPlot([points[0], { ...points[1], total_tokens: NaN }, points[2]], 'total_tokens')
    expect(plot.isolated).toEqual([0, 2])
    expect(plot.line).toBe('')
    expect(plot.area).toBe('')
    expect(plot.coordinates[1].top).toBeNull()
  })

  it('keeps the chosen point and baseline across metrics and clears with Escape', async () => {
    const view = mount(DashboardTrend, { props: { points } })
    await view.get('.pin').trigger('click')
    await view.get('input').setValue('1')
    expect(view.get('.comparison').text()).toContain('+40')
    await view.get('[data-metric="actual_cost"]').trigger('click')
    expect(view.get('.comparison').text()).toContain('+$2.0000')
    expect(view.get('.comparison').text()).toContain(points[2].date)
    expect(view.get('input').attributes('aria-valuetext')).toContain(points[1].date)
    await view.get('input').trigger('keydown', { key: 'Escape' })
    expect(view.find('.comparison').exists()).toBe(false)
    view.unmount()
  })

  it('resets an old selection on replacement and never stretches a lone sample into a line', async () => {
    const view = mount(DashboardTrend, { props: { points } })
    await view.get('.pin').trigger('click')
    await view.setProps({ points: [points[0]] })
    expect(view.find('.pin, input, .comparison, .curve').exists()).toBe(false)
    expect(view.get('.marker').attributes('style')).toContain('left: 50%')
    await view.setProps({ points: [] })
    expect(view.find('figure').exists()).toBe(false)
    view.unmount()
  })
})
