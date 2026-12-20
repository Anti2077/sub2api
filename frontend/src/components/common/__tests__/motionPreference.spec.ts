import { afterEach, describe, expect, it, vi } from 'vitest'

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('anti2077:reduce-motion')
  vi.resetModules()
})

describe('motion preference', () => {
  it('requires an explicit opt-in for full motion on a reduced system and remembers it', async () => {
    const system = Object.assign(new EventTarget(), { matches: false })
    vi.stubGlobal('matchMedia', () => system)
    localStorage.setItem('anti2077:reduce-motion', '0')
    const first = await import('../motionPreference')
    expect(first.followingReducedSystem.value).toBe(true)
    expect(first.useMotionAllowed().value).toBe(false)
    first.toggleReducedMotion()
    vi.resetModules()
    const second = await import('../motionPreference')
    expect(second.reduceMotion.value).toBe(false)
    expect(second.followingReducedSystem.value).toBe(false)
    expect(second.useMotionAllowed().value).toBe(true)
    second.toggleReducedMotion()
    expect(second.followingReducedSystem.value).toBe(true)
  })

  it('restores the browser choice on the next load', async () => {
    const first = await import('../motionPreference')
    expect(first.reduceMotion.value).toBe(false)
    first.toggleReducedMotion()
    vi.resetModules()
    const second = await import('../motionPreference')
    expect(second.reduceMotion.value).toBe(true)
    second.toggleReducedMotion()
    expect(localStorage.getItem('anti2077:reduce-motion')).toBe('0')
  })

  it('still toggles in memory when browser storage is blocked', async () => {
    const blocked = () => { throw new DOMException('Storage unavailable', 'SecurityError') }
    vi.stubGlobal('localStorage', { getItem: blocked, setItem: blocked })
    const preference = await import('../motionPreference')
    expect(preference.reduceMotion.value).toBe(false)
    preference.toggleReducedMotion()
    expect(preference.reduceMotion.value).toBe(true)
    preference.toggleReducedMotion()
    expect(preference.reduceMotion.value).toBe(false)
  })
})
