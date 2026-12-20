import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { motionOverride, toggleReducedMotion } from '../motionPreference'
import SmokeBackdrop from '../SmokeBackdrop.vue'
import SmokeToggle from '../SmokeToggle.vue'
import * as smokeField from '../smokeField'
import { smokeAvailable, smokePaused } from '../smokeMotion'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const noPreference = vi.hoisted(() => {
  const media = Object.assign(new EventTarget(), { matches: true })
  vi.stubGlobal('matchMedia', () => media)
  return media
})

function snapshot(field: ReturnType<typeof smokeField.createSmokeField>, dark: boolean) {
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
    const field = smokeField.createSmokeField(1280, 800)
    const idle = smokeField.createSmokeField(1280, 800)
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
    const field = smokeField.createSmokeField(360, 720)
    const before = snapshot(field, false)
    field.stir(180, 290, 0, 0, true)
    const added = [...snapshot(field, false).keys()].filter(point => !before.has(point))
    expect(added.length).toBeGreaterThan(120)
  })
})

describe('smoke controls', () => {
  let scheduled: FrameRequestCallback | undefined
  const draw = vi.fn()
  const contrast = Object.assign(new EventTarget(), { matches: false })
  const context = { scale: vi.fn(), clearRect: draw, fillText: () => undefined }
  beforeEach(() => {
    smokePaused.value = false
    contrast.matches = false
    noPreference.matches = true
    noPreference.dispatchEvent(new Event('change'))
    draw.mockClear()
    vi.stubGlobal('ResizeObserver', undefined)
    vi.stubGlobal('matchMedia', (query: string) => query.includes('reduce') ? noPreference : contrast)
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => { scheduled = callback; return 4 })
    vi.stubGlobal('cancelAnimationFrame', () => { scheduled = undefined })
    vi.spyOn(HTMLCanvasElement.prototype, 'clientWidth', 'get').mockReturnValue(360)
    vi.spyOn(HTMLCanvasElement.prototype, 'clientHeight', 'get').mockReturnValue(580)
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D)
  })
  afterEach(() => {
    document.documentElement.classList.remove('dark')
    localStorage.removeItem('anti2077:smoke-paused')
    localStorage.removeItem('anti2077:reduce-motion')
    motionOverride.value = null
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('lets the pointer stir exposed panes without reacting to cards, controls or tables', () => {
    const stir = vi.fn()
    vi.spyOn(smokeField, 'createSmokeField').mockReturnValue({ advance: vi.fn(), draw, stir })
    const view = mount(SmokeBackdrop)
    const host = document.createElement('main')
    host.innerHTML = `<div class="prism-plane"><section class="card" data-smoke-pane>
      <span>Reading</span><button>Filter</button><table><tbody><tr><td>Result</td></tr></tbody></table>
      <div role="slider"></div><div class="plot"></div><div data-smoke-quiet></div>
    </section></div><div class="card"></div>`
    document.body.append(host)
    let time = performance.now()
    function move(selector: string) {
      const event = new MouseEvent('pointermove', { bubbles: true, clientX: 100, clientY: 80 })
      Object.assign(event, { isPrimary: true, pointerType: 'mouse' })
      host.querySelector(selector)!.dispatchEvent(event)
      time += 100
      scheduled?.(time)
    }
    try {
      for (const selector of ['button', 'td', '[role="slider"]', '.plot', '[data-smoke-quiet]', '.card:not([data-smoke-pane])']) {
        move(selector)
      }
      const click = () => new MouseEvent('click', { bubbles: true, detail: 1 })
      host.querySelector('span')!.dispatchEvent(click())
      expect(stir).not.toHaveBeenCalled()
      move('span')
      expect(stir).toHaveBeenCalledExactlyOnceWith(100, 80, 0, 0, false)
      host.dispatchEvent(click())
      expect(stir).toHaveBeenLastCalledWith(0, 0, 0, 0, true)
    } finally {
      view.unmount()
      host.remove()
    }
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

  it.each([['reduced motion', noPreference, false], ['more contrast', contrast, true]] as const)('disables drawing for %s', async (_, media, disabled) => {
    media.matches = disabled
    media.dispatchEvent(new Event('change'))
    const view = mount(SmokeBackdrop)
    const button = mount(SmokeToggle)
    expect(draw).not.toHaveBeenCalled()
    expect(button.find('button').exists()).toBe(false)
    media.matches = !disabled
    media.dispatchEvent(new Event('change'))
    await nextTick()
    expect(button.find('button').exists()).toBe(true)
    media.matches = disabled
    media.dispatchEvent(new Event('change'))
    expect(scheduled).toBeUndefined()
    expect(view.element.getAttribute('width')).toBe('0')
    button.unmount()
    view.unmount()
  })

  it('restores smoke under system reduction without overriding increased contrast', () => {
    noPreference.matches = false
    noPreference.dispatchEvent(new Event('change'))
    const view = mount(SmokeBackdrop)
    expect(smokeAvailable.value).toBe(false)
    toggleReducedMotion()
    expect(scheduled).toBeTypeOf('function')
    contrast.matches = true
    contrast.dispatchEvent(new Event('change'))
    expect(smokeAvailable.value).toBe(false)
    expect(scheduled).toBeUndefined()
    view.unmount()
  })

  it('holds the background without discarding an independent pause choice', async () => {
    const view = mount(SmokeBackdrop)
    try {
      expect(scheduled).toBeTypeOf('function')
      motionOverride.value = true
      await nextTick()
      expect(scheduled).toBeUndefined()
      expect(view.attributes('width')).toBe('0')
      expect(smokeAvailable.value).toBe(false)
      motionOverride.value = false
      await nextTick()
      expect(scheduled).toBeTypeOf('function')
      smokePaused.value = true
      await nextTick()
      motionOverride.value = true
      await nextTick()
      motionOverride.value = false
      await nextTick()
      expect(smokePaused.value).toBe(true)
      expect(scheduled).toBeUndefined()
    } finally {
      view.unmount()
      motionOverride.value = null
      smokePaused.value = false
    }
  })
})
