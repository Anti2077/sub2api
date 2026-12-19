import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { getUserBreakdown } from '@/api/admin/dashboard'
import EndpointDistributionChart from '../EndpointDistributionChart.vue'
import ModelDistributionChart from '../ModelDistributionChart.vue'
import GroupDistributionChart from '../GroupDistributionChart.vue'
import TokenUsageTrend from '../TokenUsageTrend.vue'
import { money, share } from '../usageChart'

vi.mock('@/api/admin/dashboard', () => ({ getUserBreakdown: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-chartjs', () => ({
  Doughnut: { name: 'Doughnut', props: ['data', 'options'], template: '<div class="ring-data" />' },
  Line: { props: ['data', 'options'], template: '<div class="lines">{{ JSON.stringify(data) }}</div>' }
}))

const stat = { requests: 3, total_tokens: 700, actual_cost: .015, account_cost: .008, cost: .021 }
const endpoints = [{ ...stat, endpoint: '/alpha' }, { ...stat, endpoint: '/beta', total_tokens: 300, actual_cost: 2 }]
const response = (email: string) => ({ start_date: '', end_date: '', users: [{ ...stat, email, user_id: 2, input_tokens: 600, output_tokens: 100, cache_tokens: 0 }] })
const points = [0, 1, 2].map(index => ({ ...stat, date: `2026-12-18 0${index}:00`, input_tokens: index * 100,
  output_tokens: index * 50, cache_read_tokens: index * 300, cache_creation_tokens: index * 100 }))
const breakdown = vi.mocked(getUserBreakdown)
beforeEach(() => { breakdown.mockReset() })

describe('linked distribution panels', () => {
  it('keeps both doughnut containers clear of the global ring utility', () => {
    const groupStats = [1, 2].map(id => ({ ...stat, group_id: id, group_name: `Group ${id}` }))
    const modelStats = ['A', 'B'].map(model => ({ ...stat, model, input_tokens: 400, output_tokens: 300, cache_read_tokens: 0, cache_creation_tokens: 0 }))
    for (const panel of [mount(GroupDistributionChart, { props: { groupStats } }), mount(ModelDistributionChart, { props: { modelStats } })]) {
      expect(panel.find('.ring').exists()).toBe(false)
      const anchor = panel.get('.distribution-donut[data-depth="base"]:not([data-space])')
      expect(anchor.get('strong[data-depth="focal"]').text()).toBe('50.0%')
      expect(anchor.find('.share-relief:not([data-depth]) .ring-data').exists()).toBe(true)
      const plane = panel.get('.summary-card .prism-plane')
      expect(plane.findAll('.summary [data-depth]')).toHaveLength(6)
      expect(plane.find('.distribution-donut .prism-hit, .matrix-frame').exists()).toBe(false)
      expect(panel.findAll('.matrix-frame .weight')).toHaveLength(2)
      panel.unmount()
    }
  })

  it('keeps endpoint segments proportional for sub-dollar totals and lifts only the summary', async () => {
    const endpointStats = endpoints.map((row, index) => ({ ...row, actual_cost: index ? .01 : .03 }))
    const wrapper = mount(EndpointDistributionChart, { props: { endpointStats, metric: 'actual_cost' } })
    const plane = wrapper.get('.summary-card .prism-plane')
    const bar = plane.get('.segments[data-depth="meter"]')
    expect(plane.find('.matrix-frame').exists()).toBe(false)
    expect(plane.findAll('.readout [data-depth], .aggregate [data-depth]')).toHaveLength(5)
    expect(wrapper.findAll('.matrix-frame .weight')).toHaveLength(2)
    expect(bar.findAll('span').map(segment => (segment.element as HTMLElement).style.flexGrow)).toEqual(['75', '25'])
    await bar.findAll('span')[1].trigger('pointerenter')
    expect(plane.get('.ratio').text()).toBe('25.0%')
    await bar.trigger('pointercancel')
    expect(plane.get('.ratio').text()).toBe('75.0%')
    wrapper.unmount()
  })

  it('links nonzero sectors to their rows, keeping the original chart as the hit target', async () => {
    const groupStats = [700, 300, 0].map((total_tokens, index) => ({ ...stat, group_id: index + 1, group_name: `Group ${index}`, total_tokens }))
    const wrapper = mount(GroupDistributionChart, { props: { groupStats } })
    const donut = wrapper.get('.distribution-donut')
    const rows = wrapper.findAll('.data-row')
    expect(donut.find('.laminate').exists()).toBe(false)
    expect(donut.findAll('.side circle')).toHaveLength(2)
    expect(donut.get('.relief').attributes('aria-hidden')).toBe('true')
    expect(donut.findAll('.face')).toHaveLength(2)
    for (const [enter, exit] of [['pointerenter', 'pointerleave'], ['focusin', 'focusout']]) {
      await rows[1].trigger(enter)
      expect(donut.get('.share-relief').classes()).toContain('linked')
      expect(donut.findAll('.face')[1].classes()).toContain('elevated')
      expect(donut.get('strong').text()).toBe('30.0%')
      await rows[1].trigger(exit)
      expect(donut.get('.share-relief').classes()).not.toContain('linked')
      expect(donut.get('strong').text()).toBe('70.0%')
    }
    const options = wrapper.getComponent({ name: 'Doughnut' }).props('options')
    options.onHover({}, [{ index: 1 }])
    await flushPromises()
    expect(rows[1].classes()).toContain('active')
    options.onClick({}, [{ index: 1 }])
    await donut.trigger('pointerleave')
    expect(donut.get('strong').text()).toBe('30.0%')
    expect(donut.get('.share-relief').classes()).not.toContain('linked')
    expect(breakdown).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps hover, keyboard preview and selected shares in sync', async () => {
    const wrapper = mount(EndpointDistributionChart, { props: { endpointStats: endpoints, enableBreakdown: false } })
    const rows = wrapper.findAll('.data-row')
    expect(wrapper.get('.ratio').text()).toBe('70.0%')
    await rows[1].trigger('pointerenter')
    expect(wrapper.get('.ratio').text()).toBe('30.0%')
    await rows[1].trigger('pointerleave')
    expect(wrapper.get('.ratio').text()).toBe('70.0%')
    await rows[1].trigger('focusin')
    expect(wrapper.get('.chosen').text()).toBe('/beta')
    await rows[1].get('button').trigger('click')
    await rows[1].trigger('focusout')
    expect(wrapper.get('.chosen').text()).toBe('/beta')
    expect(breakdown).not.toHaveBeenCalled()
  })

  it('never renders account costs or user drilldown for ordinary users', async () => {
    const wrapper = mount(EndpointDistributionChart, {
      props: { endpointStats: endpoints, showAccountCost: false, enableBreakdown: false }
    })
    await wrapper.get('.data-row').trigger('click')
    expect(wrapper.findAll('th')).toHaveLength(5)
    expect(wrapper.text()).not.toContain('$0.0080')
    expect(wrapper.find('[aria-expanded]').exists()).toBe(false)
    expect(breakdown).not.toHaveBeenCalled()
  })

  it('selects the requested source, sorts by spend and forwards date and filter scope', async () => {
    breakdown.mockResolvedValueOnce(response('test@example.invalid'))
    const wrapper = mount(EndpointDistributionChart, {
      props: { endpointStats: [], endpointPathStats: endpoints, showSourceToggle: true, showMetricToggle: true,
        source: 'path', metric: 'actual_cost', filters: { user_id: 4 }, startDate: '2026-12-18', endDate: '2026-12-19' }
    })
    expect(wrapper.get('th[aria-sort="descending"]').classes()).toContain('actual_cost')
    expect(wrapper.get('.chosen').text()).toBe('/beta')
    await wrapper.get('.data-row button').trigger('click')
    await flushPromises()
    expect(breakdown).toHaveBeenCalledWith({ endpoint: '/beta', endpoint_type: 'path', user_id: 4, start_date: '2026-12-18', end_date: '2026-12-19' })
    expect(wrapper.get('.detail-row').text()).toContain('test@example.invalid')
    await wrapper.findAll('.chart-switch button')[1].trigger('click')
    expect(wrapper.emitted('update:source')).toEqual([['upstream']])
    await wrapper.findAll('.chart-switch button')[3].trigger('click')
    expect(wrapper.emitted('update:metric')).toEqual([['tokens']])
    await wrapper.setProps({ source: 'upstream' })
    expect(wrapper.find('.detail-row').exists()).toBe(false)
    expect(wrapper.text()).toContain('noDataAvailable')
  })

  it('ignores a late response from a previously selected row', async () => {
    let finish!: (value: ReturnType<typeof response>) => void
    breakdown.mockImplementationOnce(() => new Promise(resolve => { finish = resolve })).mockResolvedValueOnce(response('new@example.invalid'))
    const wrapper = mount(EndpointDistributionChart, { props: { endpointStats: endpoints } })
    const buttons = wrapper.findAll('.data-row button')
    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    await flushPromises()
    finish(response('old@example.invalid'))
    await flushPromises()
    expect(wrapper.get('.detail-row').text()).toContain('new@example.invalid')
    expect(wrapper.text()).not.toContain('old@example.invalid')
    await buttons[1].trigger('click')
    expect(wrapper.find('.detail-row').exists()).toBe(false)
  })

  it('offers retry on a failed request and does not confuse an empty result with failure', async () => {
    breakdown.mockRejectedValueOnce(new Error('sample')).mockResolvedValueOnce({ users: [], start_date: '', end_date: '' })
    const wrapper = mount(GroupDistributionChart, { props: { groupStats: [{ ...stat, group_id: 3, group_name: 'Test' }] } })
    await wrapper.get('.data-row').trigger('click')
    await flushPromises()
    await wrapper.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(breakdown).toHaveBeenCalledTimes(2)
    expect(breakdown).toHaveBeenLastCalledWith(expect.objectContaining({ group_id: 3 }))
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
    expect(wrapper.get('.detail-row').text()).toContain('noDataAvailable')
  })

  it('does not query an unassigned group or show a fabricated percentage for a zero total', async () => {
    const wrapper = mount(GroupDistributionChart, { props: { groupStats: [{ ...stat, group_id: 0, group_name: '', total_tokens: 0 }] } })
    await wrapper.get('.data-row').trigger('click')
    expect(breakdown).not.toHaveBeenCalled()
    expect(wrapper.get('.ratio').text()).toBe('—')
    expect(wrapper.find('.weight').exists()).toBe(false)
    expect(money(null)).toBe('—')
    expect(money(0)).toBe('$0.0000')
    expect(share(0, 9)).toBe('0.0%')
  })

  it('reveals the entire tail and closes details when collapsing it again', async () => {
    const groups = Array.from({ length: 16 }, (_, index) => ({ ...stat, group_id: index + 1, group_name: `Group ${index}` }))
    breakdown.mockResolvedValueOnce(response('tail@example.invalid'))
    const wrapper = mount(GroupDistributionChart, { props: { groupStats: groups } })
    expect(wrapper.findAll('.data-row')).toHaveLength(4)
    await wrapper.get('.reveal').trigger('click')
    expect(wrapper.findAll('.data-row')).toHaveLength(16)
    await wrapper.findAll('.data-row')[15].trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('tail@example.invalid')
    await wrapper.get('.reveal').trigger('click')
    expect(wrapper.get('.chosen').text()).toBe('Group 0')
    expect(wrapper.find('.detail-row').exists()).toBe(false)
  })

  it('preserves the model source and clears the selection on date change', async () => {
    breakdown.mockResolvedValueOnce(response('member@example.invalid'))
    const model = { ...stat, model: 'mapped', input_tokens: 400, output_tokens: 300, cache_read_tokens: 0, cache_creation_tokens: 0 }
    const wrapper = mount(ModelDistributionChart, { props: { modelStats: [], mappingModelStats: [model], source: 'mapping' } })
    await wrapper.get('.data-row').trigger('click')
    await flushPromises()
    expect(breakdown).toHaveBeenCalledWith(expect.objectContaining({ model_source: 'mapping', model: 'mapped' }))
    await wrapper.setProps({ startDate: '2026-12-18' })
    expect(wrapper.find('.detail-row').exists()).toBe(false)
  })

  it('preserves ranking click and keeps Others non-navigating', async () => {
    const user = { user_id: 9, email: 'demo@example.invalid', username: 'demo', actual_cost: 8, requests: 2, tokens: 500 }
    const wrapper = mount(ModelDistributionChart, { props: { modelStats: [], enableRankingView: true, rankingItems: [user], rankingTotalActualCost: 9 } })
    await wrapper.findAll('.chart-switch button')[1].trigger('click')
    const rows = wrapper.findAll('.data-row')
    await rows[0].trigger('click')
    await rows[1].trigger('click')
    expect(wrapper.emitted('ranking-click')).toEqual([[user]])
    expect(breakdown).not.toHaveBeenCalled()
  })
})

describe('usage trend navigation', () => {
  it('links keyboard, time controls, cache ratio and date changes', async () => {
    const wrapper = mount(TokenUsageTrend, { props: { trendData: points } })
    const plot = wrapper.get('[role=slider]')
    expect(plot.attributes('aria-valuenow')).toBe('2')
    await plot.trigger('keydown', { key: 'ArrowLeft' })
    expect(plot.attributes('aria-valuetext')).toContain(points[1].date)
    expect(plot.attributes('aria-valuetext')).toContain('60.0%')
    await plot.trigger('keydown', { key: 'Home' })
    expect(plot.attributes('aria-valuenow')).toBe('0')
    await wrapper.findAll('.time-picker button')[1].trigger('click')
    expect(plot.attributes('aria-valuenow')).toBe('1')
    await plot.trigger('keydown', { key: 'End' })
    expect(plot.attributes('aria-valuenow')).toBe('2')
    await wrapper.setProps({ trendData: points.slice(0, 1) })
    expect(plot.attributes('aria-valuenow')).toBe('0')
  })

  it('can hide a series but never leaves the plot entirely blank', async () => {
    const wrapper = mount(TokenUsageTrend, { props: { trendData: points } })
    const controls = wrapper.findAll('.series button')
    for (const button of controls.slice(0, 4)) await button.trigger('click')
    expect(controls[4].attributes('disabled')).toBeDefined()
    expect(JSON.parse(wrapper.get('.lines').text()).datasets.map((line: { hidden: boolean }) => line.hidden)).toEqual([true, true, true, true, false])
    await controls[0].trigger('click')
    expect(controls[4].attributes('disabled')).toBeUndefined()
  })

  it('does not present an empty state while the trend is loading', async () => {
    const wrapper = mount(TokenUsageTrend, { props: { trendData: [], loading: true } })
    expect(wrapper.get('[role=status]').attributes('aria-label')).toBe('common.loading')
    await wrapper.setProps({ loading: false })
    expect(wrapper.get('[role=status]').text()).toContain('noDataAvailable')
  })
})
