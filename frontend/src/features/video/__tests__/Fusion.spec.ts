import { fixtures, loginRow } from '../../media/__tests__/fixtures'
import type { ModelPlazaResponse } from '@/api/modelPlaza'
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
const refreshUser = vi.hoisted(() => vi.fn(async () => undefined))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, refreshUser }) }))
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
  it('shows a new tier and selects the advertised specification without a provider rule', async () => {
    const product = { ...offer, model: 'new-motion', prices: { '6K': 0.17 }, unit: 'second' as const,
      resolutions: ['6K'], durations: [13], ratios: ['7:3'] }
    get.mockImplementation(async path => ({ data: path === '/video/models' ? [product] : [] }))
    wrapper = mount(ModelPlazaContent, { props: { response: null, loading: false, embedded: true },
      global: { stubs, provide: { [routeLocationKey as symbol]: { query: { kind: 'video' } } } } })
    await flushPromises()
    expect(wrapper.get('article').text()).toContain('0.17 video.balance / video.units.second')
    expect(JSON.parse(wrapper.get('article a').attributes('href')).query).toEqual({ video: product.model, group: 8, resolution: '6K' })
    wrapper.unmount()
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [product] }) })
    vi.stubGlobal('fetch', fetchMock)
    wrapper = mount(VideoDialog, { props: { apiKey: key, offers: [product], initialModel: product.model }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('7:3')
    expect(wrapper.text()).toContain('"total":"2.21"')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('blocks a disjoint key directory even at the same price', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [{ ...offer, ratios: ['7:3'] }] }) }))
    wrapper = mount(VideoDialog, { props: { apiKey: key, offers: [offer] }, global: { stubs } })
    await flushPromises()
    await wrapper.get('[data-testid=prompt]').setValue('demo')
    expect(wrapper.get('[data-testid=review]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('video.priceConflict')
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
    expect(refreshUser).toHaveBeenCalled()
    expect(wrapper.text()).toContain('video.unsafe')
    expect(wrapper.html()).not.toContain('javascript:')
    await wrapper.findAll('input')[1].setValue('sk-secret')
    await wrapper.get('form').trigger('submit')
    expect(get).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('video.idError')
  })
})

describe('public media declarations', () => {
  async function show(items: object[], logged: object[]) {
    get.mockImplementation(async path => ({ data: logged.filter(o => path === '/' + Reflect.get(o, 'media_type') + '/models') }))
    const response = { groups: [{ id: 8, name: '内部线路', description: 'private-account', rate_multiplier: 9,
      models: [...items, { name: 'ordinary', pricing: { billing_mode: 'token' } }] }] }
    wrapper = mount(ModelPlazaContent, { props: { response: response as ModelPlazaResponse, loading: false, embedded: true },
      global: { stubs: { ...stubs, PlazaGroupSection: { props: ['group'], template: '<aside>{{ group.name }} {{ group.description }} {{ group.models.map(m => m.name) }}</aside>' } } } })
    await flushPromises()
  }
  it.each(fixtures)('shows one read-only $model retail listing without format, keeping ordinary models', async m => {
    await show([{ ...m, name: m.model, brand: 'private-brand', purchase_fen: 37 }], [])
    expect(wrapper.findAll('article')).toHaveLength(1)
    expect(wrapper.get('article').text()).toContain(m.media_type === 'image' ? '0.47 video.balance' : '0.57 video.balance')
    expect(wrapper.find('article a').exists()).toBe(false)
    expect(wrapper.get('aside').text()).toContain('ordinary')
    expect(wrapper.get('aside').text()).not.toContain(m.model)
    expect(wrapper.html()).not.toMatch(/private-|purchase_fen|内部线路/)
  })
  it.each(fixtures)('deduplicates matching $model and keeps its variant identity', async m => {
    await show([{ ...m, name: m.model }], [loginRow(m, 8)])
    expect(wrapper.findAll('article')).toHaveLength(1)
    expect(JSON.parse(wrapper.get('article a').attributes('href')).query).toEqual({ group: 8, [m.media_type]: m.model, variant: m.variants[0].id })
  })
  it.each([{ available: false }, { variants: [] }, { variants: null }, { media_type: 'unknown' },
    { unit: 'request' }, { variants: [{ ...fixtures[1].variants[0], price: 0.21 }] }])('rejects a conflicting public declaration %#', async diff => {
    const m = fixtures[1]
    await show([{ ...m, name: m.model, ...diff, pricing: { billing_mode: 'image', per_request_price: 123 } }], [loginRow(m, 8)])
    expect(wrapper.find('article a').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('123')
    expect(wrapper.get('aside').text()).not.toContain(m.model)
  })
  it.each(['second', 'request', undefined, 'future'])('renders only recorded units for tasks %s', async unit => {
    get.mockResolvedValue({ data: { items: [{ ...row, unit, cost: 0.57, seconds: 3, resolution: '320p' }], total: 1 } })
    wrapper = mount(VideoTasks, { props: { keys: [key] }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('0.57')
    expect(wrapper.text()).toContain('320p')
    if (unit === 'request' || unit === 'second') expect(wrapper.text()).toContain('video.units.' + unit)
    else expect(wrapper.text()).not.toContain('video.units.')
  })
})
