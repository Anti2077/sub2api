import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import VideoMedia from '../VideoMedia.vue'
import { mediaPath, videoClient } from '../client'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (k: string) => k }) }))
const id = 'vid_a7066b0c-312e-4f52-a98a-38795616adc5'
const model = 'muse-video-2.0'
const userPath = '/api/v1/video/tasks/' + id + '/content'
const keyPath = '/v1/videos/' + id + '/content'
afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('auth_token')
})

it.each([true, false])('fetches media with only the matching credential, via key = %s', async viaKey => {
  const path = viaKey ? keyPath : userPath
  const credential = viaKey ? 'test-key' : undefined
  localStorage.setItem('auth_token', 'test-session')
  const request = vi.fn().mockResolvedValue({ ok: true, headers: new Headers({ 'Content-Type': 'video/mp4' }),
    blob: async () => new Blob(['0000ftypisom']) })
  const revoke = vi.fn()
  vi.stubGlobal('fetch', request)
  vi.stubGlobal('URL', { createObjectURL: () => 'blob:demo', revokeObjectURL: revoke })
  const wrapper = mount(VideoMedia, { props: { path, id, model, credential } })
  expect(request).not.toHaveBeenCalled()
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(request).toHaveBeenCalledWith(path, expect.objectContaining({
    headers: { Authorization: 'Bearer ' + (credential ?? 'test-session') },
    mode: 'same-origin', credentials: 'omit', redirect: 'error', cache: 'no-store'
  }))
  expect(wrapper.get('video').attributes('src')).toBe('blob:demo')
  expect(wrapper.get('a').attributes('href')).toBe('blob:demo')
  expect(wrapper.html()).not.toMatch(/test-(key|session)|\/content/)
  wrapper.unmount()
  expect(revoke).toHaveBeenCalledWith('blob:demo')
})

it('rejects credentials on foreign paths and refuses an upstream URL for Muse', async () => {
  for (const path of [keyPath, userPath + '?auth', userPath + '/../', 'https://example.org', '//external.example']) {
    expect(mediaPath(id, path)).toBe(false)
  }
  const request = vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ id, model, cost: 3, status: 'completed', url: keyPath }) })
    .mockResolvedValueOnce({ ok: true, json: async () => ({ id, model, cost: 3, status: 'completed', url: 'https://example.org/result.mp4' }) })
  vi.stubGlobal('fetch', request)
  const api = videoClient('test-key')
  const signal = new AbortController().signal
  expect((await api.job(signal, id)).url).toBe(keyPath)
  expect((await api.job(signal, id)).url).toBeUndefined()
})

it('shows expiry without a URL and never retries a gone response', async () => {
  const request = vi.fn().mockResolvedValue({ status: 410 })
  vi.stubGlobal('fetch', request)
  const wrapper = mount(VideoMedia, { props: { id, model, expiresAt: 1700000000, credential: 'test-key' } })
  expect(wrapper.text()).toContain('video.expired')
  expect(wrapper.find('button').exists()).toBe(false)
  await wrapper.setProps({ expiresAt: new Date(Date.now() + 60000).toISOString(), path: keyPath })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('video.expired')
  expect(wrapper.find('button').exists()).toBe(false)
  expect(request).toHaveBeenCalledTimes(1)
  wrapper.unmount()
})

it('revokes an already loaded MAGI video when its Unix expiry is reached', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
  const revoke = vi.fn()
  vi.stubGlobal('URL', { createObjectURL: () => 'blob:local', revokeObjectURL: revoke })
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, headers: new Headers({ 'Content-Type': 'video/mp4' }),
    blob: async () => new Blob(['0000ftypisom']) }))
  const wrapper = mount(VideoMedia, { props: { id, model: 'magi-2-pack', credential: 'example',
    path: keyPath, expiresAt: Math.floor(Date.now() / 1000) + 4 } })
  try {
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('video').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(4000)
    expect(wrapper.text()).toContain('video.expired')
    expect(wrapper.find('button,video,a').exists()).toBe(false)
    expect(revoke).toHaveBeenCalledWith('blob:local')
  } finally {
    wrapper.unmount()
    vi.useRealTimers()
  }
})
