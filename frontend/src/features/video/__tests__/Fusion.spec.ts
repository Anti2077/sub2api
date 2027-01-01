import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { routeLocationKey } from 'vue-router'
import VideoTasks from '../VideoTasks.vue'
import VideoDialog from '../VideoDialog.vue'
import { validOffer, type Offer } from '../directory'
import ModelPlazaContent from '@/components/modelPlaza/ModelPlazaContent.vue'
import type { ApiKey } from '@/types'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ apiClient: { get } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({
  t: (key: string, values?: object) => key + (values ? JSON.stringify(values) : ''), locale: { value: 'zh' }
}) }))
const offer: Offer = {
  model: 'example', group_id: 8, group_name: 'Demo', format: 'prompt', prices: { '720p': 3 }, unit: 'request',
  ratios: ['16:9'], durations: [5, 10], supports_image: false
}
const key = { id: 10, group_id: 8, key: 'test-private', name: 'Demo key', user_id: 1 } as ApiKey
const row = { model: 'example', id: 'vid_11111111-1111-4111-8111-111111111111', status: 'completed', cost: 3, resolution: '720p',
  seconds: 5, api_key_id: 10, created_at: '2026-12-31T23:00:00Z' }
const stubs = {
  RouterLink: { props: ['to'], template: '<a :href="JSON.stringify(to)"><slot /></a>' },
  teleport: true, ModelServiceNav: true, PlazaFilterBar: true, PlazaGroupSection: true
}
let wrapper: VueWrapper
afterEach(() => {
  wrapper?.unmount()
  vi.unstubAllGlobals()
  get.mockReset()
  sessionStorage.clear()
})
describe('video purchase flow', () => {
  it('accepts per-second offers with valid sizes and rejects unconfirmed rates', () => {
    expect(validOffer(offer)).toBe(true)
    expect(validOffer({ ...offer, unit: 'second' })).toBe(true)
    for (const mismatch of [{ available: false }, { media_type: 'image' }, { resolutions: ['1080p'] }, { durations: [] }, { ratios: ['any'] }, { prices: { default: 0 } }]) {
      expect(validOffer({ ...offer, ...mismatch } as Offer)).toBe(false)
    }
  })
  it('routes the selected model, tier and group without credentials', async () => {
    get.mockResolvedValue({ data: [offer] })
    wrapper = mount(ModelPlazaContent, {
      props: { response: null, loading: false, embedded: true },
      global: { stubs, provide: { [routeLocationKey as symbol]: { query: { kind: 'video' } } } }
    })
    await flushPromises()
    expect(wrapper.get('article').text()).toContain('720p')
    expect(JSON.parse(wrapper.get('article a').attributes('href'))).toEqual({
      path: '/keys', query: { video: 'example', group: 8, resolution: '720p' }
    })
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    expect(wrapper.find('article').exists()).toBe(true)
    await wrapper.findAll('button').find(b => b.text() === 'video.images')!.trigger('click')
    expect(wrapper.find('article').exists()).toBe(false)
  })
  it.each([3, 4])('checks live cost %s and never multiplies by seconds', async cost => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [{ ...offer, prices: { '720p': cost } }] }) })
    vi.stubGlobal('fetch', fetchMock)
    wrapper = mount(VideoDialog, { props: { apiKey: key, offers: [offer], initialModel: 'example' }, global: { stubs } })
    await flushPromises()
    await wrapper.get('[data-testid=seconds]').setValue('10')
    await wrapper.get('[data-testid=prompt]').setValue('synthetic')
    expect(wrapper.find('[data-testid=image]').exists()).toBe(false)
    expect(wrapper.get('[data-testid=review]').attributes('disabled') !== undefined).toBe(cost !== 3)
    expect(wrapper.text()).toContain(cost === 3 ? '"total":"3"' : 'video.priceConflict')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
  it.each(['unknown', 'queued', 'in_progress', 'submitting'])('does not reissue or play a %s task', async status => {
    get.mockResolvedValue({ data: { items: [{ ...row, status, url: 'https://example.org' }], total: 1 } })
    wrapper = mount(VideoTasks, { props: { keys: [key] }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('video.held')
    expect(wrapper.find('li a').exists()).toBe(false)
    expect(wrapper.html()).not.toContain(key.key)
  })
  it('ignores delayed results, rejects unsafe links and does not send pasted key material', async () => {
    let resolve!: (v: unknown) => void
    get.mockImplementationOnce(() => new Promise(done => { resolve = done }))
      .mockResolvedValue({ data: { items: [{ ...row, url: 'javascript:alert(1)' }], total: 1 } })
    wrapper = mount(VideoTasks, { props: { keys: [key] }, global: { stubs } })
    await wrapper.get('select').setValue('completed')
    await flushPromises()
    resolve({ data: { items: [], total: 0 } })
    await flushPromises()
    expect(wrapper.text()).toContain('video.unsafe')
    expect(wrapper.html()).not.toContain('javascript:')
    await wrapper.findAll('input')[1].setValue('sk-secret')
    await wrapper.get('form').trigger('submit')
    expect(get).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('video.idError')
  })
})
