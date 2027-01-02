import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import type { ApiKey } from '@/types'
import VideoDialog from '../VideoDialog.vue'
import { https } from '../pricing'
import { videoClient } from '../client'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: false }) }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string, values?: object) => key + (values ? JSON.stringify(values) : '') })
}))
const key = { user_id: 1, id: 2, name: 'Demo', key: 'synthetic-secret' } as ApiKey
const model = { model: 'demo', format: 'prompt', unit: 'request', prices: { default: 3 } }
const job = { id: 'vid_11111111-1111-4111-8111-111111111111', model: 'demo', cost: 3, status: 'queued' }
const fetchMock = vi.fn()
function reply(data: unknown) {
  fetchMock.mockResolvedValueOnce({ ok: true, json: async () => data })
}
let wrapper: VueWrapper
async function open() {
  wrapper = mount(VideoDialog, {
    props: { apiKey: key }, attachTo: document.body, global: { stubs: { teleport: true, RouterLink: true } }
  })
  await flushPromises()
}
const field = (name: string) => wrapper.get('[data-testid="' + name + '"]')
async function review() {
  await field('prompt').setValue('  sunrise  ')
  await field('image').setValue('https://example.org/sample.jpg')
  await wrapper.get('form').trigger('submit.prevent')
  expect(wrapper.text()).toContain('video.charge')
}
const posts = () => fetchMock.mock.calls.filter(([, options]) => options.method === 'POST')

describe('video dialog', () => {
  beforeEach(() => {
    fetchMock.mockReset()
    sessionStorage.clear()
    vi.stubGlobal('fetch', fetchMock)
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  })
  afterEach(() => {
    wrapper?.unmount()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })
  it('honors key-only limits when the server supplies them', async () => {
    reply({ data: [{ ...model, resolutions: ['1440p'], ratios: ['7:3'], durations: [13], supports_image: false }] })
    await open()
    expect(field('seconds').text()).toBe('13')
    expect(field('resolution').text()).toBe('1440p')
    expect(wrapper.find('[data-testid=image]').exists()).toBe(false)
    await field('prompt').setValue('demo')
    await wrapper.get('form').trigger('submit.prevent')
    expect(wrapper.text()).toContain('13s · 1440p · 7:3')
    expect(posts()).toHaveLength(0)
  })
  it('confirms once, backs off and resumes with a GET only', async () => {
    reply({ data: [model] })
    reply(job)
    reply({ ...job, status: 'in_progress' })
    reply({ ...job, status: 'completed', url: 'https://example.org/result' })
    await open()
    await review()
    expect(posts()).toHaveLength(0)
    const confirm = field('confirm')
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
    await flushPromises()
    expect(posts()).toHaveLength(1)
    const [path, init] = posts()[0]
    expect(path).toBe('/v1/videos')
    expect(init.headers['Idempotency-Key']).toMatch(/^[\da-f-]{36}$/)
    expect(JSON.parse(init.body)).toEqual({
      model: 'demo', prompt: 'sunrise', duration: '5', ratio: '16:9', resolution: '720p',
      ref_images: ['https://example.org/sample.jpg']
    })
    expect(wrapper.text()).toContain('video.queued')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.text()).toContain('video.in_progress')
    await vi.advanceTimersByTimeAsync(3999)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(60000)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    await open()
    expect(fetchMock.mock.calls[3][0]).toBe('/v1/videos/vid_11111111-1111-4111-8111-111111111111')
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.text()).toContain('video.unsafe')
    for (const [url, options] of fetchMock.mock.calls) {
      expect(url).toMatch(/^\/v1\/videos(\/models|\/vid_11111111-1111-4111-8111-111111111111)?$/)
      expect(options).toMatchObject({ mode: 'same-origin', credentials: 'omit', redirect: 'error', headers: { Authorization: 'Bearer ' + key.key } })
    }
    expect(sessionStorage.getItem('video:1:2')).toBe(job.id)
    expect(wrapper.html()).not.toContain(key.key)
    expect(posts()).toHaveLength(1)
  })
  it('requires confirmation again if the server price changes', async () => {
    reply({ data: [model] })
    fetchMock.mockResolvedValueOnce({ ok: false, status: 412, json: async () => ({ error: { code: 'video_price_changed' } }) })
    reply({ data: [{ ...model, prices: { default: 4 } }] })
    await open()
    await review()
    await field('confirm').trigger('click')
    await flushPromises()
    expect(posts()).toHaveLength(1)
    expect(posts()[0][1].headers['X-Video-Expected-Cost']).toBe('3')
    expect(wrapper.text()).toContain('video.priceChanged')
    expect(wrapper.text()).not.toContain('video.uncertain')
    expect((field('prompt').element as HTMLTextAreaElement).value.trim()).toBe('sunrise')
    expect(sessionStorage.getItem('video:1:2')).toBeNull()
  })
  it('uses final tier rates, validates duration and image, and serializes content', async () => {
    reply({ data: [{ ...model, format: 'content', unit: 'second', prices: { '480p': 0.1, '1080p': 0.5 } }] })
    reply({ ...job, status: 'unknown' })
    await open()
    expect(field('resolution').findAll('option')).toHaveLength(2)
    await field('prompt').setValue('test')
    for (const seconds of [0, 1.5, 61]) {
      await field('seconds').setValue(seconds)
      expect(field('review').attributes('disabled')).toBeDefined()
    }
    await field('seconds').setValue(3)
    await field('image').setValue('http://example.org')
    expect(field('review').attributes('disabled')).toBeDefined()
    await review()
    expect(wrapper.text()).toContain('"total":"0.3"')
    await field('confirm').trigger('click')
    await flushPromises()
    expect(JSON.parse(posts()[0][1].body)).toEqual({
      model: 'demo', ratio: '16:9', seconds: 3, resolution: '480p',
      content: [{ type: 'text', text: 'sunrise' }, { type: 'image_url', image_url: { url: 'https://example.org/sample.jpg' } }]
    })
    expect(wrapper.text()).toContain('video.unknown')
    await vi.advanceTimersByTimeAsync(60000)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
  it('keeps only the UUID on timeout, requires explicit reset, and issues a fresh UUID', async () => {
    reply({ data: [model] })
    fetchMock.mockImplementationOnce((_, init) => new Promise((_, reject) => {
      init.signal.addEventListener('abort', () => reject(new Error('private upstream')))
    }))
    await open()
    await review()
    await field('confirm').trigger('click')
    await vi.advanceTimersByTimeAsync(61000)
    const uuid = posts()[0][1].headers['Idempotency-Key']
    expect(sessionStorage.getItem('video:1:2')).toBe('request:' + uuid)
    wrapper.unmount()
    await open()
    expect(wrapper.text()).toContain(uuid)
    expect(wrapper.text()).not.toContain('private upstream')
    expect(fetchMock).toHaveBeenCalledTimes(2)
    await field('new').trigger('click')
    expect(wrapper.text()).toContain('video.resetHint')
    reply({ data: [model] })
    reply({ ...job, status: 'failed', error: { message: 'private upstream' } })
    await field('new').trigger('click')
    await flushPromises()
    await review()
    await field('confirm').trigger('click')
    await flushPromises()
    expect(posts()[1][1].headers['Idempotency-Key']).not.toBe(uuid)
    expect(wrapper.text()).toContain('video.failed')
    expect(wrapper.text()).not.toContain('private upstream')
  })
  it('does not create another job if closed while the receipt is outstanding', async () => {
    reply({ data: [model] })
    let finish!: (value: unknown) => void
    fetchMock.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await open()
    await field('prompt').setValue('demo')
    await wrapper.get('form').trigger('submit.prevent')
    await field('confirm').trigger('click')
    const [, init] = posts()[0]
    expect(JSON.parse(init.body)).not.toHaveProperty('ref_images')
    wrapper.unmount()
    expect(init.signal.aborted).toBe(true)
    finish({ ok: true, json: async () => job })
    await flushPromises()
    await open()
    expect(wrapper.text()).toContain(init.headers['Idempotency-Key'])
    expect(wrapper.text()).toContain('video.uncertain')
    expect(fetchMock).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(120000)
    expect(posts()).toHaveLength(1)
  })

  it('never sends a selected key as an ID or opens a result containing it', async () => {
    const client = videoClient(key.key)
    const { signal } = new AbortController()
    await expect(client.job(signal, key.key)).rejects.toThrow()
    expect(fetchMock).not.toHaveBeenCalled()
    reply({ ...job, status: 'completed', url: 'https://example.org/' + key.key })
    expect((await client.job(signal, job.id)).url).toBeUndefined()
  })

  it.each([true, false])('allows manual recovery without a usable catalog (empty=%s)', async empty => {
    if (empty) reply({ data: [] })
    else fetchMock.mockResolvedValueOnce({ ok: false })
    await open()
    expect(wrapper.text()).toContain(empty ? 'video.empty' : 'video.catalogError')
    await field('task').setValue(key.key)
    expect(field('lookup').attributes('disabled')).toBeDefined()
    await field('task').setValue('../other')
    expect(field('lookup').attributes('disabled')).toBeDefined()
    await field('task').setValue(job.id)
    fetchMock.mockRejectedValueOnce(new Error('upstream'))
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.text()).toContain('video.lookupError')
    reply({ ...job, status: 'completed', url: 'javascript:alert(1)' })
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.text()).toContain('video.unsafe')
    expect(wrapper.find('a').exists()).toBe(false)
    expect(posts()).toHaveLength(0)
  })
  it('cycles focus, closes on Escape, aborts pending lookup and restores focus', async () => {
    const opener = document.createElement('button')
    document.body.appendChild(opener)
    opener.focus()
    reply({ data: [] })
    await open()
    await field('task').setValue(job.id)
    const first = wrapper.get('button').element
    const last = field('lookup').element
    first.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true }))
    expect(document.activeElement).toBe(last)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }))
    expect(document.activeElement).toBe(first)
    fetchMock.mockImplementationOnce(() => new Promise(() => {}))
    await wrapper.get('form').trigger('submit.prevent')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
    await nextTick()
    expect(fetchMock.mock.calls[1][1].signal.aborted).toBe(true)
    expect(document.activeElement).toBe(opener)
  })
  it('rejects mismatched tasks, duplicate catalog IDs and unsafe links', async () => {
    const client = videoClient('synthetic')
    const { signal } = new AbortController()
    reply({ data: [model, model] })
    await expect(client.catalog(signal)).rejects.toThrow()
    reply(job)
    await expect(client.job(signal, 'vid_other')).rejects.toThrow()
    for (const url of ['http://demo.example', 'data:text/plain,abc', 'https://a:b@demo.example', '//demo.example']) expect(https(url)).toBe(false)
  })
})
