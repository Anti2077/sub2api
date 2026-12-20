import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import PrismCard from '../PrismCard.vue'
import { motionOverride } from '../motionPreference'

afterEach(() => {
  motionOverride.value = null
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('PrismCard', () => {
  it('flattens a live card, cancels pending motion and re-enables tilt without remounting', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }))
    let pending: FrameRequestCallback | undefined
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => { pending = callback; return 1 })
    vi.stubGlobal('cancelAnimationFrame', () => { pending = undefined })
    const wrapper = mount(PrismCard, { props: { reading: 'Tokens' } })
    vi.spyOn(wrapper.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 200, 100))
    const plane = wrapper.get('.prism-plane')
    const move = () => wrapper.trigger('pointermove', { pointerType: 'mouse', clientX: 120, clientY: 35 })
    await move()
    pending?.(0)
    expect(plane.classes()).toContain('lit')
    await move()
    motionOverride.value = true
    expect(plane.classes()).not.toContain('lit')
    expect(pending).toBeUndefined()
    await move()
    expect(pending).toBeUndefined()
    expect(wrapper.classes()).toContain('is-static')
    expect(wrapper.attributes('tabindex')).toBe('0')
    motionOverride.value = false
    await move()
    pending?.(0)
    expect(plane.classes()).toContain('lit')
    wrapper.unmount()
  })

  it('brings the pointed edge forward and scales perspective without moving the hit area', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }))
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => { callback(0); return 1 })
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
    const wrapper = mount(PrismCard)
    const bounds = vi.spyOn(wrapper.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(10, 20, 200, 100))
    const style = (wrapper.get('.prism-plane').element as HTMLElement).style
    const point = async (clientX: number, clientY: number) => {
      await wrapper.trigger('pointermove', { pointerType: 'mouse', clientX, clientY })
      return ['--yaw', '--pitch', '--prism-lens'].map(name => style.getPropertyValue(name))
    }
    expect(await point(10, 20)).toEqual(['6.5deg', '-6deg', '760px'])
    expect(await point(110, 70)).toEqual(['0deg', '0deg', '760px'])
    expect(await point(250, 150)).toEqual(['-6.5deg', '6deg', '760px'])
    bounds.mockReturnValue(new DOMRect(10, 20, 600, 250))
    expect(await point(310, 145)).toEqual(['0deg', '0deg', '1350px'])
    expect(wrapper.attributes('style')).toBeUndefined()
    wrapper.unmount()
  })

  it('releases depth on leave and cancellation, including a pending frame', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true }))
    let nextFrame: FrameRequestCallback | undefined
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => { nextFrame = callback; return 7 })
    vi.stubGlobal('cancelAnimationFrame', () => { nextFrame = undefined })
    const wrapper = mount(PrismCard, { props: { reading: 'Tokens' } })
    vi.spyOn(wrapper.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 200, 100))
    const plane = wrapper.get('.prism-plane')
    for (const exit of ['pointerleave', 'pointercancel']) {
      await wrapper.trigger('pointerenter', { pointerType: 'mouse', clientX: 100, clientY: 50 })
      nextFrame?.(0)
      expect(plane.classes()).toContain('lit')
      await wrapper.trigger('pointermove', { pointerType: 'mouse', clientX: 170, clientY: 70 })
      await wrapper.trigger(exit)
      expect(nextFrame).toBeUndefined()
      expect(plane.classes()).not.toContain('lit')
    }
    wrapper.unmount()
  })

  it('keeps the shine on the card and resets when motion preferences change', async () => {
    const media = new EventTarget()
    const preferences = Object.assign(media, { matches: true })
    vi.stubGlobal('matchMedia', () => preferences)
    const request = vi.fn((callback: FrameRequestCallback) => { callback(0); return 1 })
    vi.stubGlobal('requestAnimationFrame', request)
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
    const wrapper = mount(PrismCard)
    vi.spyOn(wrapper.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(10, 20, 200, 100))
    const plane = wrapper.get('.prism-plane')
    const move = (pointerType: string) => wrapper.trigger('pointermove', { pointerType, clientX: 160, clientY: 45 })
    await move('touch')
    expect(request).not.toHaveBeenCalled()
    await move('mouse')
    expect(plane.classes()).toContain('lit')
    expect((plane.element as HTMLElement).style.getPropertyValue('--prism-x')).toBe('75%')
    expect((plane.element as HTMLElement).style.getPropertyValue('--prism-y')).toBe('25%')
    expect(wrapper.get('.laminate').attributes('aria-hidden')).toBe('true')
    expect(wrapper.find('.folds, .facets, .glint').exists()).toBe(false)
    expect(wrapper.find('.rim').exists()).toBe(true)
    preferences.matches = false
    media.dispatchEvent(new Event('change'))
    await move('mouse')
    expect(plane.classes()).not.toContain('lit')
    expect(request).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})
