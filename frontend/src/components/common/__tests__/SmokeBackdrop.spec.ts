import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SmokeBackdrop from '../SmokeBackdrop.vue'
import SmokeToggle from '../SmokeToggle.vue'
import { createSmokeField } from '../smokeField'
import { smokeAvailable, smokePaused } from '../smokeMotion'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

function snapshot(field: ReturnType<typeof createSmokeField>, dark: boolean) {
  const cells = new Map<string, string>()
  const paint = {
    clearRect() { cells.clear() },
    fillStyle: '',
    fillText(glyph: string, left: number, top: number) {
      cells.set(`${left},${top}`, `${glyph}:${this.fillStyle}`)
    }
  }
  field.draw(paint as unknown as CanvasRenderingContext2D, dark)
  return cells
}

describe('wide smoke', () => {
  it('widens a horizontal sweep without changing the shape on theme switch', () => {
    const field = createSmokeField(1280, 800)
    const idle = createSmokeField(1280, 800)
    for (let step = 0; step < 9; step++) {
      field.stir(512 + 32 * step, 392, step ? 32 : 0, 0, false)
      field.advance(0.05)
      idle.advance(0.05)
    }
    const before = snapshot(idle, false)
    const day = snapshot(field, false)
    const night = snapshot(field, true)
    const changed = [...day.keys()].filter(point => !before.has(point))
    const rows = changed.map(point => Number(point.split(',')[1]))
    expect(changed.length).toBeGreaterThan(500)
    expect(Math.max(...rows) - Math.min(...rows)).toBeGreaterThan(150)
    expect([...day.keys()]).toEqual([...night.keys()])
    expect([...day.values()].some(value => value.endsWith('#224671'))).toBe(true)
    expect([...night.values()].some(value => value.endsWith('#9fdcec'))).toBe(true)
  })

  it('lets a single tap spread on small screens', () => {
    const field = createSmokeField(360, 720)
    const before = snapshot(field, false)
    field.stir(180, 290, 0, 0, true)
    const added = [...snapshot(field, false).keys()].filter(point => !before.has(point))
    expect(added.length).toBeGreaterThan(120)
  })
})

describe('smoke controls', () => {
  let scheduled: FrameRequestCallback | undefined
  const draw = vi.fn()
  const reduced = Object.assign(new EventTarget(), { matches: false })
  const contrast = Object.assign(new EventTarget(), { matches: false })
  const context = { scale: vi.fn(), clearRect: draw, fillText: () => undefined }
  beforeEach(() => {
    smokePaused.value = false
    contrast.matches = reduced.matches = false
    draw.mockClear()
    vi.stubGlobal('ResizeObserver', undefined)
    vi.stubGlobal('matchMedia', (query: string) => query.includes('reduce') ? reduced : contrast)
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => { scheduled = callback; return 4 })
    vi.stubGlobal('cancelAnimationFrame', () => { scheduled = undefined })
    vi.spyOn(HTMLCanvasElement.prototype, 'clientWidth', 'get').mockReturnValue(360)
    vi.spyOn(HTMLCanvasElement.prototype, 'clientHeight', 'get').mockReturnValue(580)
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D)
  })
  afterEach(() => {
    document.documentElement.classList.remove('dark')
    localStorage.removeItem('anti2077:smoke-paused')
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('pauses, repaints the palette when paused, and suspends for the drawer', async () => {
    const view = mount(SmokeBackdrop)
    const button = mount(SmokeToggle)
    expect(view.attributes('aria-hidden')).toBe('true')
    expect(scheduled).toBeTypeOf('function')
    await button.get('button').trigger('click')
    expect(scheduled).toBeUndefined()
    expect(button.get('button').attributes('aria-label')).toBe('accessPanel.playArt')
    expect(localStorage.getItem('anti2077:smoke-paused')).toBe('1')
    draw.mockClear()
    document.documentElement.classList.add('dark')
    await nextTick()
    expect(draw).toHaveBeenCalledOnce()
    await view.setProps({ suspended: true })
    await button.get('button').trigger('click')
    expect(scheduled).toBeUndefined()
    await view.setProps({ suspended: false })
    expect(scheduled).toBeTypeOf('function')
    view.unmount()
    expect(scheduled).toBeUndefined()
    expect(smokeAvailable.value).toBe(false)
    button.unmount()
  })

  it.each([['reduced motion', reduced], ['more contrast', contrast]] as const)('disables drawing for %s', async (_, media) => {
    media.matches = true
    const view = mount(SmokeBackdrop)
    const button = mount(SmokeToggle)
    expect(draw).not.toHaveBeenCalled()
    expect(button.find('button').exists()).toBe(false)
    media.matches = false
    media.dispatchEvent(new Event('change'))
    await nextTick()
    expect(button.find('button').exists()).toBe(true)
    media.matches = true
    media.dispatchEvent(new Event('change'))
    expect(scheduled).toBeUndefined()
    expect(view.element.getAttribute('width')).toBe('0')
    button.unmount()
    view.unmount()
  })
})
