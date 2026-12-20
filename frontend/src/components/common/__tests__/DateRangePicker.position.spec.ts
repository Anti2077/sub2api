import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import DateRangePicker from '../DateRangePicker.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }))
enableAutoUnmount(afterEach)
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

async function openPicker(left: number, top: number) {
  vi.stubGlobal('innerWidth', 1816)
  vi.stubGlobal('innerHeight', 800)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return Math.min(352, parseFloat(this.style.maxWidth))
  })
  vi.spyOn(Element.prototype, 'scrollHeight', 'get').mockReturnValue(266)
  const wrapper = mount(DateRangePicker, {
    attachTo: document.body,
    props: { startDate: '2026-12-19', endDate: '2026-12-20' }
  })
  const bounds = vi.spyOn(wrapper.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(left, top, 136, 38))
  const trigger = wrapper.get('.date-picker-trigger')
  await trigger.trigger('click')
  const panel = wrapper.get<HTMLElement>('.date-picker-dropdown').element
  return { wrapper, trigger, panel, bounds }
}

describe('DateRangePicker viewport placement', () => {
  it('aligns with the right edge of the usage filter and keeps Apply reachable', async () => {
    const { wrapper, trigger, panel } = await openPicker(1622, 124)
    expect(panel.style.left).toBe('-216px')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    await wrapper.get('.date-picker-apply').trigger('click')
    expect(wrapper.emitted('change')).toHaveLength(1)
    expect(document.activeElement).toBe(trigger.element)
  })

  it('keeps the left alignment when possible and clamps both edges on resize', async () => {
    const { panel, bounds } = await openPicker(40, 124)
    expect(panel.style.left).toBe('0px')
    vi.stubGlobal('innerWidth', 320)
    bounds.mockReturnValue(new DOMRect(112, 124, 136, 38))
    window.dispatchEvent(new Event('resize'))
    expect(panel.style.maxWidth).toBe('304px')
    expect(panel.style.left).toBe('-104px')
  })

  it('flips above the trigger, limits height and stops tracking after Escape', async () => {
    const { wrapper, trigger, panel, bounds } = await openPicker(40, 720)
    expect(panel.style.top).toBe('auto')
    vi.stubGlobal('innerHeight', 320)
    bounds.mockReturnValue(new DOMRect(40, 70, 136, 38))
    window.dispatchEvent(new Event('scroll'))
    expect(panel.style.bottom).toBe('auto')
    expect(panel.style.maxHeight).toBe('196px')
    await wrapper.get('input').trigger('keydown', { key: 'Escape' })
    expect(document.activeElement).toBe(trigger.element)
    expect(wrapper.emitted('change')).toBeUndefined()
    bounds.mockClear()
    window.dispatchEvent(new Event('resize'))
    expect(bounds).not.toHaveBeenCalled()
  })
})
