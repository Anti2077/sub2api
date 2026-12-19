import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import UsageStatsCards from '../UsageStatsCards.vue'

const messages: Record<string, string> = {
  'usage.totalRequests': 'Total Requests',
  'usage.inSelectedRange': 'in selected range',
  'usage.totalTokens': 'Total Tokens',
  'usage.in': 'In',
  'usage.out': 'Out',
  'usage.cacheTotal': 'Cache',
  'usage.cacheBreakdown': 'Cache Token Breakdown',
  'usage.cacheCreationTokensLabel': 'Cache Creation',
  'usage.cacheReadTokensLabel': 'Cache Read',
  'usage.totalCost': 'Total Cost',
  'usage.accountCost': 'Cost',
  'usage.standardCost': 'Standard',
  'usage.avgDuration': 'Avg Duration',
}

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

const stats = {
  total_requests: 1,
  total_input_tokens: 100,
  total_output_tokens: 50,
  total_cache_tokens: 34,
  total_cache_creation_tokens: 12,
  total_cache_read_tokens: 22,
  total_tokens: 184,
  total_cost: 0.001,
  total_actual_cost: 0.001,
  total_account_cost: 0.001,
  average_duration_ms: 250,
}

describe('UsageStatsCards', () => {
  it('separates the icon, label, value, meter and each breakdown without nesting a tooltip in a paragraph', () => {
    const wrapper = mount(UsageStatsCards, { props: { stats } })
    const cards = wrapper.findAll('.metric')
    for (const card of cards) {
      const layers = ['.metric-icon', '.metric-label', '.metric-value'].map(selector => card.get(selector).attributes('data-depth'))
      expect(layers).toEqual(['icon', 'label', 'near'])
    }
    expect(cards[0].get('[data-depth="middle"]').text()).toBe('in selected range')
    expect(cards[1].get('.tokens').attributes('data-depth')).toBe('meter')
    expect(cards[1].get('[data-depth="middle"]').text()).toBe('In: 100')
    expect(cards[1].get('[data-depth="detail"]').text()).toBe('Out: 50')
    expect(cards[1].get('[data-depth="hint"]').text()).toContain('Cache: 34')
    expect(cards[1].find('p div').exists()).toBe(false)
    expect(cards[2].get('[data-depth="hint"]').text()).toContain('Cost $0.0010')
    expect(cards[2].get('[data-depth="middle"]').text()).toContain('Standard $0.0010')
    wrapper.unmount()
  })

  it('preserves proportions and the colour of a lone segment and omits an empty bar', async () => {
    const wrapper = mount(UsageStatsCards, { props: { stats } })
    expect(wrapper.findAll('.tokens span').map(part => (part.element as HTMLElement).style.flexGrow)).toEqual(['100', '50', '34'])
    const onlyCache = { ...stats, total_input_tokens: 0, total_output_tokens: 0 }
    await wrapper.setProps({ stats: onlyCache })
    expect(wrapper.findAll('.tokens span')).toHaveLength(1)
    expect(wrapper.get('.tokens span').attributes('style')).toContain('var(--foam)')
    await wrapper.setProps({ stats: { ...onlyCache, total_cache_tokens: 0 } })
    expect(wrapper.find('.tokens').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps each reading separately focusable without exposing account cost to users', () => {
    const wrapper = mount(UsageStatsCards, {
      props: { stats: { ...stats, total_actual_cost: 0.1234, total_account_cost: 12.34 }, showAccountCost: false, strikeStandardCost: true },
      global: { stubs: { Icon: true, Teleport: true } },
    })
    const cards = wrapper.findAll('.prism-hit[role="group"][tabindex="0"]')
    expect(cards.map(card => card.attributes('aria-label'))).toEqual(['Total Requests', 'Total Tokens', 'Total Cost', 'Avg Duration'])
    expect(cards[2].get('[data-depth="near"]').text()).toBe('$0.1234')
    expect(cards[2].get('.line-through').text()).toBe('$0.0010')
    expect(cards[2].text()).not.toContain('12.3400')
    wrapper.unmount()
  })

  it('shows cache token breakdown values', () => {
    const wrapper = mount(UsageStatsCards, {
      props: {
        stats,
      },
      global: {
        stubs: {
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('Cache: 34')
    expect(text).toContain('Cache Token Breakdown')
    expect(text).toContain('Cache Creation')
    expect(text).toContain('12')
    expect(text).toContain('Cache Read')
    expect(text).toContain('22')
  })

  it('keeps the cache tooltip out of the layout while it is hidden', () => {
    const wrapper = mount(UsageStatsCards, {
      props: {
        stats,
      },
      global: {
        stubs: {
          Icon: true,
          Teleport: true,
        },
      },
    })

    // 浮层挂到 body 且默认 display: none，固定宽度不会撑宽窄屏页面
    const tooltip = wrapper.get('[role="tooltip"]')
    expect(tooltip.isVisible()).toBe(false)
  })
})
