import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaGroupSection from '../PlazaGroupSection.vue'
import PlazaModelPricingTable from '../PlazaModelPricingTable.vue'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: null })
}))

function ladderModel(tiers: number): PlazaModel {
  const intervals = Array.from({ length: tiers }, (_, i) => ({
    min_tokens: i * 272000,
    max_tokens: i === tiers - 1 ? null : (i + 1) * 272000,
    tier_label: '',
    input_price: 5e-6,
    output_price: 3e-5,
    cache_write_price: null,
    cache_read_price: null,
    per_request_price: null
  }))
  return {
    name: 'gpt-5.6-sol',
    platform: 'openai',
    pricing: {
      billing_mode: 'token',
      input_price: 5e-6,
      output_price: 3e-5,
      cache_write_price: null,
      cache_read_price: null,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: 5e-6,
      output_price: 3e-5,
      cache_write_price: null,
      cache_read_price: null,
      intervals
    }
  }
}

function group(overrides: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id: 1,
    name: 'g',
    description: '',
    platform: 'openai',
    subscription_type: 'standard',
    rate_multiplier: 1,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: true,
    models: [ladderModel(2)],
    ...overrides
  }
}

function mountSection(g: ModelPlazaGroup) {
  return mount(PlazaGroupSection, {
    props: { group: g },
    global: {
      stubs: {
        GroupBadge: true,
        Icon: true,
        PlazaModelPricingTable: true
      }
    }
  })
}

describe('PlazaGroupSection perimeter', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('projects table and header motion onto all four edges on wide and tall groups', async () => {
    const preferences = Object.assign(new EventTarget(), { matches: true })
    vi.stubGlobal('matchMedia', () => preferences)
    vi.stubGlobal('requestAnimationFrame', (paint: FrameRequestCallback) => { paint(0); return 1 })
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
    const wrapper = mountSection(group())
    const bounds = vi.spyOn(wrapper.element, 'getBoundingClientRect')
    const rim = wrapper.get<HTMLElement>('.plaza-rim').element
    expect(rim.getAttribute('aria-hidden')).toBe('true')
    for (const [width, height] of [[960, 180], [320, 1040]]) {
      bounds.mockReturnValue(new DOMRect(40, 80, width, height))
      for (const [left, top, edgeX, edgeY] of [
        [.5, 0, 50, 0], [.5, .75, 50, 100], [0, .75, 0, 75], [1, .25, 100, 25],
        [0, 0, 0, 0], [1, 1, 100, 100], [.75, 1, 75, 100], [.25, 1, 25, 100],
      ]) {
        await wrapper.get(top === 0 ? 'header' : 'plaza-model-pricing-table-stub').trigger('pointermove', {
          pointerType: 'mouse', clientX: 40 + left * width, clientY: 80 + top * height,
        })
        expect(rim.style.getPropertyValue('--beam-x')).toBe(`${edgeX}%`)
        expect(rim.style.getPropertyValue('--beam-y')).toBe(`${edgeY}%`)
        expect(rim.style.opacity).toBe('1')
      }
    }
    preferences.matches = false
    preferences.dispatchEvent(new Event('change'))
    expect(rim.style.opacity).toBe('')
    await wrapper.trigger('pointermove', { pointerType: 'mouse', clientX: 80, clientY: 100 })
    expect(rim.style.opacity).toBe('')
    wrapper.unmount()
  })

  it('ignores touch and cancels pending paint on exit or disposal', async () => {
    const preferences = Object.assign(new EventTarget(), { matches: true })
    vi.stubGlobal('matchMedia', () => preferences)
    const request = vi.fn(() => 42)
    const cancel = vi.fn()
    vi.stubGlobal('requestAnimationFrame', request)
    vi.stubGlobal('cancelAnimationFrame', cancel)
    const wrapper = mountSection(group())
    await wrapper.trigger('pointermove', { pointerType: 'touch' })
    expect(request).not.toHaveBeenCalled()
    for (const exit of ['pointercancel', 'pointerleave', 'unmount']) {
      await wrapper.trigger('pointermove', { pointerType: 'mouse' })
      cancel.mockClear()
      if (exit === 'unmount') wrapper.unmount()
      else await wrapper.trigger(exit)
      expect(cancel).toHaveBeenCalledWith(42)
    }
  })
})

const NOTE = 'modelPlaza.detail.longContextDisabledNote'

describe('PlazaGroupSection 长上下文说明', () => {
  it('passes video-specific rates to the pricing table', () => {
    const wrapper = mountSection(group({ video_rate_independent: true, video_rate_multiplier: 0 }))
    expect(wrapper.findComponent(PlazaModelPricingTable).props()).toMatchObject({
      videoRateIndependent: true,
      videoRateMultiplier: 0
    })
    wrapper.unmount()
  })
  it('分组关闭阶梯且组内有官方阶梯模型时显示说明', () => {
    const wrapper = mountSection(group({ long_context_pricing_enabled: false }))
    expect(wrapper.text()).toContain(NOTE)
  })

  it('分组开启阶梯时不显示', () => {
    const wrapper = mountSection(group({ long_context_pricing_enabled: true }))
    expect(wrapper.text()).not.toContain(NOTE)
  })

  it('分组关闭但没有官方阶梯模型时不显示', () => {
    const wrapper = mountSection(
      group({ long_context_pricing_enabled: false, models: [ladderModel(1)] })
    )
    expect(wrapper.text()).not.toContain(NOTE)
  })

  it('旧后端缺少开关字段时不显示', () => {
    const g = group()
    delete (g as Partial<ModelPlazaGroup>).long_context_pricing_enabled
    const wrapper = mountSection(g)
    expect(wrapper.text()).not.toContain(NOTE)
  })
})

describe('PlazaGroupSection 高峰配置传递', () => {
  it('分组启用高峰时把窗口描述与倍率传给价格表', () => {
    const wrapper = mountSection(
      group({
        subscription_type: 'subscription',
        peak_rate_enabled: true,
        peak_start: '14:00',
        peak_end: '18:00',
        peak_rate_multiplier: 1.5
      })
    )
    const table = wrapper.findComponent(PlazaModelPricingTable)
    // appStore mock 无 server_utc_offset,窗口描述不带时区标注
    expect(table.props('peakWindow')).toBe('14:00-18:00 ×1.5')
    expect(table.props('peakRateMultiplier')).toBe(1.5)
  })

  it('分组未启用高峰时窗口描述为空串', () => {
    const wrapper = mountSection(group())
    expect(wrapper.findComponent(PlazaModelPricingTable).props('peakWindow')).toBe('')
  })
})
