import { describe, it, expect, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'

// t() 回显 key；带参数时附上 JSON，便于断言计数
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key,
    }),
  }
})

import UserDashboardStats from '../UserDashboardStats.vue'
import type { UserDashboardStats as UserStatsType, PlatformDashboardStats } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'

function makeStats(over: Partial<UserStatsType> = {}): UserStatsType {
  return {
    total_api_keys: 1,
    active_api_keys: 1,
    total_requests: 0,
    total_input_tokens: 0,
    total_output_tokens: 0,
    total_cache_creation_tokens: 0,
    total_cache_read_tokens: 0,
    total_tokens: 0,
    total_cost: 0,
    total_actual_cost: 0,
    today_requests: 0,
    today_input_tokens: 0,
    today_output_tokens: 0,
    today_cache_creation_tokens: 0,
    today_cache_read_tokens: 0,
    today_tokens: 0,
    today_cost: 0,
    today_actual_cost: 0,
    average_duration_ms: 0,
    rpm: 0,
    tpm: 0,
    by_platform: [],
    ...over,
  }
}

function usage(platform: string, cost: number): PlatformDashboardStats {
  return {
    platform,
    total_requests: 1,
    total_tokens: 10,
    total_actual_cost: cost,
    today_requests: 1,
    today_tokens: 10,
    today_actual_cost: cost,
  }
}

function quota(over: Partial<PlatformQuotaItem> & { platform: string }): PlatformQuotaItem {
  return {
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    daily_usage_usd: 0,
    weekly_usage_usd: 0,
    monthly_usage_usd: 0,
    ...over,
  } as PlatformQuotaItem
}

function mountStats(stats: UserStatsType, platformQuotas: PlatformQuotaItem[] | null = null, isSimple = false) {
  return mount(UserDashboardStats, {
    props: { stats, balance: 0, isSimple, platformQuotas },
    global: { stubs: { Icon: true } },
  })
}

/** 渲染出的平台卡片，按 DOM 顺序返回 data-platform */
function cardPlatforms(w: VueWrapper): string[] {
  return w.findAll('[data-testid="platform-card"]').map((c) => c.attributes('data-platform') ?? '')
}

describe('UserDashboardStats 按平台拆分', () => {
  it('金额图标、标题、读数、波浪和每组图例分层', () => {
    const wrapper = mountStats(makeStats({ today_tokens: 100, today_input_tokens: 60, today_output_tokens: 40 }))
    for (const card of wrapper.findAll('.reading')) {
      expect(card.findAll('h2 > [data-depth]').map(item => item.attributes('data-depth'))).toEqual(['icon', 'label'])
      expect(card.get('.amount').attributes('data-depth')).toBe('near')
    }
    expect(wrapper.get('.standard').attributes('data-depth')).toBe('detail')
    expect(wrapper.get('.waves').attributes('data-depth')).toBe('base')
    expect(wrapper.findAll('.legend > button[data-space]')).toHaveLength(3)
    expect(wrapper.findAll('.legend .label[data-depth] span[data-depth]')).toHaveLength(3)
    expect(wrapper.findAll('.legend strong[data-depth]')).toHaveLength(3)
    wrapper.unmount()
  })

  it('图例可以固定和取消，切换周期不会残留选中态', async () => {
    const wrapper = mountStats(makeStats({ today_tokens: 100, today_input_tokens: 60, today_output_tokens: 40 }))
    const [input, output, cache] = wrapper.findAll('.legend button')
    expect(cache.attributes('disabled')).toBeDefined()
    await input.trigger('click')
    expect(input.attributes('aria-pressed')).toBe('true')
    await output.trigger('focus')
    expect(output.classes()).toContain('lit')
    await output.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('.legend .lit, .waves .dim').exists()).toBe(false)
    await output.trigger('click')
    await wrapper.get('.scope button:last-child').trigger('click')
    expect(wrapper.find('.legend [aria-pressed="true"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('只给变化的读数换帧，金额无中间值或重叠副本', async () => {
    const wrapper = mountStats(makeStats({ today_actual_cost: 1.5 }))
    const readings = wrapper.findAll('.spend [role="group"][tabindex="0"]')
    expect(readings.map(card => card.attributes('aria-label'))).toEqual(['dashboard.availableBalance', 'dashboard.todayActual'])
    expect(readings[0].get('[data-depth="near"]').attributes('data-testid')).toBe('primary-amount')
    expect(readings[1].get('[data-depth="near"]').attributes('data-testid')).toBe('today-actual')
    expect(wrapper.find('.prism-hit .refresh').exists()).toBe(false)
    const charge = () => wrapper.get('[data-testid="today-actual"] .tide-reading')
    const original = charge().element
    await wrapper.setProps({ balance: 24, stats: makeStats({ today_actual_cost: 1.5, today_requests: 5 }) })
    expect(charge().element).toBe(original)
    await wrapper.setProps({ stats: makeStats({ today_actual_cost: 2.74 }) })
    expect(charge().element).not.toBe(original)
    expect(wrapper.get('[data-testid="today-actual"]').text()).toBe('$2.7400')
    expect(wrapper.get('[data-testid="primary-amount"]').text()).toBe('$24.00')
    await wrapper.setProps({ stats: null, balance: null })
    expect(charge().text()).toBe('—')
    expect(wrapper.get('[data-testid="primary-amount"]').text()).toBe('—')
    wrapper.unmount()
  })
  it('按输入、输出和两种缓存的占比堆叠，切换周期不改变右侧金额', async () => {
    const wrapper = mountStats(makeStats({
      today_tokens: 100, today_input_tokens: 60, today_output_tokens: 25,
      today_cache_creation_tokens: 5, today_cache_read_tokens: 10,
      total_tokens: 250, total_input_tokens: 250, today_actual_cost: 4.86, today_cost: 24.3,
    }))
    await wrapper.setProps({ balance: 128.46 })
    expect(wrapper.get('.legend').text()).toContain('15%')
    expect(wrapper.get('textPath').attributes('href')).toBe(`#${wrapper.get('defs path').attributes('id')}`)
    expect(wrapper.get('.signal').attributes('pointer-events')).toBe('none')
    expect(wrapper.findAll('[data-layer]').map(layer => (layer.element as SVGElement).style.transform))
      .toEqual(['scaleY(1)', 'scaleY(0.4)', 'scaleY(0.15)'])
    await wrapper.get('.scope button:last-child').trigger('click')
    expect(wrapper.get('.volume').text()).toBe('250')
    expect(wrapper.findAll('[data-layer]')).toHaveLength(1)
    expect(wrapper.get('.spend [data-testid="primary-amount"]').text()).toBe('$128.46')
    expect(wrapper.get('.spend [data-testid="today-actual"]').text()).toBe('$4.8600')
    expect(wrapper.get('.spend .standard').text()).toContain('$24.3000')
    wrapper.unmount()
  })

  it('零用量、明细不一致和请求失败时不绘制虚假波浪，简易模式不显示余额', async () => {
    const wrapper = mountStats(makeStats(), null, true)
    expect(wrapper.get('.volume').text()).toBe('0')
    expect(wrapper.find('.waves').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('dashboard.availableBalance')
    await wrapper.setProps({ stats: makeStats({ today_tokens: 20, today_input_tokens: 10 }) })
    expect(wrapper.get('.notice').text()).toBe('dashboard.waveUnavailable')
    expect(wrapper.find('.waves').exists()).toBe(false)
    await wrapper.setProps({ stats: null })
    expect(wrapper.get('.volume').text()).toBe('—')
    expect(wrapper.find('.legend').exists()).toBe(false)
    wrapper.unmount()
  })

  it('以今日请求和标准费用为分母，零分母显示缺值且保留手动刷新', async () => {
    const wrapper = mountStats(makeStats({ today_requests: 4, today_actual_cost: 1, today_cost: 5 }))
    expect(wrapper.get('[data-testid="unit-cost"]').text()).toBe('$0.2500')
    expect(wrapper.get('[data-testid="billed-ratio"]').text()).toBe('20%')
    expect(wrapper.find('.sample').exists()).toBe(false)
    await wrapper.get('.refresh').trigger('click')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    await wrapper.setProps({ stats: makeStats() })
    expect(wrapper.get('[data-testid="unit-cost"]').text()).toBe('—')
    expect(wrapper.get('[data-testid="billed-ratio"]').text()).toBe('—')
    wrapper.unmount()
  })
  it('只有用量的平台才产生卡片；三档全空的限额记录不产生卡片', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 0.03, today_actual_cost: 0.03, by_platform: [usage('grok', 0.03)] }),
      [
        quota({ platform: 'anthropic' }),
        quota({ platform: 'openai' }),
        quota({ platform: 'gemini' }),
        quota({ platform: 'grok' }),
      ]
    )
    expect(cardPlatforms(w)).toEqual(['grok'])
    expect(w.text()).toContain('dashboard.platformCount:{"count":1}')
    expect(w.html()).not.toContain('dashboard.platformQuota.title')
  })

  it('配置了限额但没有用量的平台也产生卡片，并渲染配额区', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 0.03, today_actual_cost: 0.03, by_platform: [usage('grok', 0.03)] }),
      [quota({ platform: 'openai', daily_limit_usd: 10, daily_usage_usd: 2.5 }), quota({ platform: 'anthropic' })]
    )
    // 固定顺序：openai 排在 grok 前
    expect(cardPlatforms(w)).toEqual(['openai', 'grok'])
    expect(w.text()).toContain('dashboard.platformQuota.title')
    expect(w.text()).toContain('dashboard.platformCount:{"count":2}')
  })

  it('同一平台既有用量又有限额只产生一张卡片', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 1, today_actual_cost: 1, by_platform: [usage('openai', 1)] }),
      [quota({ platform: 'openai', daily_limit_usd: 10, daily_usage_usd: 1 })]
    )
    expect(cardPlatforms(w)).toEqual(['openai'])
    expect(w.text()).toContain('dashboard.platformQuota.title')
  })

  it('限额为 0 的平台视为已配置，渲染禁用态', () => {
    const w = mountStats(makeStats(), [quota({ platform: 'gemini', weekly_limit_usd: 0 })])
    expect(cardPlatforms(w)).toEqual(['gemini'])
    expect(w.text()).toContain('dashboard.platformQuota.disabled')
    expect(w.text()).toContain('dashboard.platformCount:{"count":1}')
  })

  it('固定顺序之外的平台也产生卡片，并排在固定顺序之后', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 0.5, today_actual_cost: 0, by_platform: [usage('kimi', 0.3), usage('anthropic', 0.2)] })
    )
    expect(cardPlatforms(w)).toEqual(['anthropic', 'kimi'])
    expect(w.text()).toContain('Kimi')
  })

  it('TypeSafe 使用 Jev 标签并位于未知平台之前', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 0.5, today_actual_cost: 0, by_platform: [usage('kimi', 0.3), usage('typesafe', 0.2)] })
    )
    expect(cardPlatforms(w)).toEqual(['typesafe', 'kimi'])
    expect(w.text()).toContain('TypeSafe / Jev')
  })

  it('总值大于各平台之和时追加"其他"卡片，且不计入平台计数', () => {
    const w = mountStats(
      makeStats({ total_actual_cost: 1.0, today_actual_cost: 0, by_platform: [usage('anthropic', 0.4)] })
    )
    expect(cardPlatforms(w)).toEqual(['anthropic', '__other__'])
    expect(w.text()).toContain('dashboard.platformOther')
    expect(w.text()).toContain('dashboard.platformCount:{"count":1}')
  })

  it('没有任何用量也没有配置限额时不渲染整块', () => {
    const w = mountStats(makeStats(), [quota({ platform: 'anthropic' }), quota({ platform: 'openai' })])
    expect(w.html()).not.toContain('dashboard.platformBreakdown')
    expect(cardPlatforms(w)).toEqual([])
  })

  it('简易模式不渲染整块', () => {
    const w = mountStats(makeStats({ by_platform: [usage('openai', 1)] }), null, true)
    expect(w.html()).not.toContain('dashboard.platformBreakdown')
  })
})
