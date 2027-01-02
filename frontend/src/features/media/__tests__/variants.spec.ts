import { fixtures, loginRow } from './fixtures'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { listedSales, normalize, options, matchesKey, material, payload, quote, type Variant } from '../variants'
import type { Product } from '../catalog'
import type { ApiKey } from '@/types'
import VideoOffer from '../../video/VideoOffer.vue'
import VariantDialog from '../VariantDialog.vue'
import video from '@/i18n/locales/zh/video'
import english from '@/i18n/locales/en/video'
import { usageCharge } from '../usage'

const refreshUser = vi.hoisted(() => vi.fn(async () => undefined))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, captureSession: () => () => true, refreshUser }) }))

const base = { id: 'a', mode: 'text_to_video', ratio: '16:9', seconds: 7, assets: [], resolution: '768p',
  unit: 'second', price: 0.2, total_cost: 1.4, total_cny: 1.1, available: true } as Variant
const rules = ['first_frame', 'last_frame'].map(role => ({ type: 'image', role, min: 1, max: 1 }))
const vid = { group_id: 3, group_name: '内部线路', model: 'sample', media_type: 'video', format: 'prompt', available: true,
  variants: [base, { ...base, id: 'b', ratio: '21:9', seconds: 10, resolution: '2K', total_cost: 2 },
    { ...base, id: 'c', mode: 'first_last_frame', resolution: '4K', assets: rules },
    { ...base, id: 'd', available: false, disabled_reason: 'price_pending' }] } as Product
const img = { ...vid, media_type: 'image', model: 'image-a', variants: [{ id: 'p', mode: 'text_to_image', ratio: '3:2',
  size: '1536x1024', quality: '1k', assets: [], n: 1, unit: 'image', price: 0.2, total_cost: 0.2, total_cny: 0.2, available: true }] } as Product
const key = { name: 'Demo', id: 1, group_id: 3, user_id: 5, status: 'active', key: 'demo-private' } as ApiKey
const normalizeRow = (o: Product) => normalize(o, o.media_type!)!
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { video } } })],
  stubs: { teleport: true, RouterLink: { props: ['to'], template: '<a :href="JSON.stringify(to)"><slot /></a>' } } }
let w: VueWrapper
const send = vi.fn()
function open(o: Product, id?: string, apiKey = key) {
  vi.stubGlobal('fetch', send)
  w = mount(VariantDialog, { props: { apiKey, products: [normalizeRow(o)], initialModel: o.model, initialVariant: id }, global })
}
function reply(raw: unknown, status = 200) {
  send.mockResolvedValueOnce({ ok: status === 200, status, json: async () => raw })
}
async function review() {
  await w.get('[data-testid=prompt]').setValue('meadow')
  await w.get('form').trigger('submit')
  await flushPromises()
}
afterEach(() => {
  w?.unmount()
  send.mockReset()
  sessionStorage.clear()
  vi.unstubAllGlobals()
})
describe('bound media combinations', () => {
  it.each([null, [], undefined, [{ ...base, available: false }], [{ ...base, assets: null }], [{ ...base, price: 0 }],
    [{ ...base, total_cost: Infinity }], [{ ...base, total_cny: null }], [{ ...base, disabled_reason: 'unknown' }]].map(variants => ({ variants })))(
    'blocks missing authority or incomplete money %#', ({ variants }) => {
      expect(options(normalizeRow({ ...vid, variants } as Product))).toEqual([])
    })
  it('rejects duplicate identities and guarded model rows', () => {
    expect(() => normalizeRow({ ...vid, variants: [base, base] })).toThrow()
    expect(options(normalizeRow({ ...vid, available: false }))).toEqual([])
    expect(options(normalizeRow({ ...vid, available: undefined }))).toEqual([])
    expect(options(normalizeRow({ ...vid, disabled_reason: 'new_code' }))).toEqual([])
    expect(normalizeRow({ ...vid, model: 'internal-https://example.org' })).toBeUndefined()
  })
  it('filters the next field by exact prefix and carries only public identifiers', async () => {
    w = mount(VideoOffer, { props: { offer: normalizeRow(vid) }, global })
    expect(w.text()).not.toContain('内部线路')
    expect(w.text()).toContain('售价待定')
    expect(w.text()).toContain('1.4 余额')
    await w.get('[data-field=resolution]').setValue('2K')
    expect(w.get('[data-field=ratio]').text()).toBe('21:9')
    expect(w.get('[data-field=seconds]').text()).toBe('10 s')
    expect(JSON.parse(w.get('a').attributes('href')).query).toEqual({ video: 'sample', group: 3, variant: 'b' })
    await w.get('[data-field=mode]').setValue('first_last_frame')
    expect(w.get('[data-field=resolution]').text()).toBe('4K')
    expect(w.text()).toContain('尾帧')
    await w.get('button').trigger('click')
    expect(w.get('pre').text()).toContain('"variant_id": "c"')
  })
  it('keeps a disabled card non-actionable and masks unknown reasons', () => {
    w = mount(VideoOffer, { props: { offer: normalizeRow({ ...img, disabled_reason: 'private supplier' }) }, global })
    expect(w.text()).toContain('暂不可用')
    expect(w.html()).not.toContain('private supplier')
    expect(w.find('a,button,select').exists()).toBe(false)
  })
  it('checks live scope, unit, format, assets and totals exactly', () => {
    const o = normalizeRow(vid)
    const v = options(o)[0]
    expect(matchesKey(o, v, [vid])).toBe(true)
    const keyRow = { ...vid }
    Reflect.deleteProperty(keyRow, 'group_name')
    expect(normalizeRow(keyRow)).toBeUndefined()
    expect(matchesKey(o, v, [keyRow])).toBe(true)
    expect(matchesKey(o, v, [{ ...keyRow, group_id: 4 }])).toBe(false)
    expect(quote(v, x => x)).toContain('1.4')
    for (const diff of [{ group_id: 4 }, { media_type: 'image' }, { format: 'content' }, { available: false }, { model: 'b' }]) {
      expect(matchesKey(o, v, [{ ...vid, ...diff } as Product])).toBe(false)
    }
    for (const diff of [{ unit: 'request' }, { total_cost: 9 }, { total_cny: 1 }, { available: false }, { ratio: '1:1' }, { assets: rules }]) {
      expect(matchesKey(o, v, [{ ...vid, variants: [{ ...v, ...diff }] } as Product])).toBe(false)
    }
  })
  it('retains content format and enforces role, type, count and HTTPS', () => {
    const v = { ...options(normalizeRow(vid))[0], mode: 'reference_to_video',
      assets: ['video', 'audio'].map(type => ({ type, role: 'reference', min: 1, max: 1 })) } as ReturnType<typeof options>[number]
    const a = 'https://example.org/x'
    for (const lines of [[a], [a, a + '\n' + a], [a, 'http://example.org'], [a, a + key.key]]) {
      expect(material(v, lines, key.key)).toBeUndefined()
    }
    const assets = material(v, [a, a], key.key)
    expect(payload({ ...vid, format: 'content' } as Product, v, 'sea', assets)).toMatchObject({
      seconds: 7, content: [{ type: 'text', text: 'sea' }], assets: [{ type: 'video' }, { type: 'audio' }]
    })
  })
  it.each(['image', 'video'] as const)('carries a new %s combination from card through key review to one POST', async kind => {
    const image = kind === 'image'
    const spec = image
      ? { ...img.variants![0], id: 'panorama', size: '1760x880', ratio: '2:1', quality: 'ultra',
          price: 0.19, total_cost: 0.19, total_cny: 0.15 }
      : { ...base, id: 'cinema', resolution: '6K', ratio: '7:3', seconds: 13,
          price: 0.17, total_cost: 2.21, total_cny: 1.93 }
    const product = { ...(image ? img : vid), model: image ? 'novel.canvas-v7' : 'novel.motion-v7', variants: [spec] }
    w = mount(VideoOffer, { props: { offer: normalizeRow(product) }, global })
    const { query } = JSON.parse(w.get('a').attributes('href'))
    expect(query).toEqual({ [kind]: product.model, group: key.group_id, variant: spec.id })
    await w.get('button').trigger('click')
    const example = JSON.parse(w.get('pre').text())
    expect(example).toMatchObject(image ? { size: '1760x880', aspect_ratio: '2:1', quality: 'ultra' }
      : { resolution: '6K', duration: '13', ratio: '7:3' })
    w.unmount()
    open(product, query.variant)
    reply({ data: [product] })
    reply(image ? {} : { error: { code: 'video_price_changed' } }, 412)
    await review()
    expect(w.text()).toContain(String(spec.total_cost) + ' 余额')
    expect(w.text()).not.toContain(String(spec.total_cny))
    const confirm = w.get('[data-testid=confirm]')
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
    await flushPromises()
    expect(send.mock.calls.map(([path]) => path)).toEqual(image
      ? ['/v1/images/models', '/v1/images/generations'] : ['/v1/videos/models', '/v1/videos'])
    const init = send.mock.calls[1][1]
    expect(init.headers[image ? 'X-Image-Expected-Cost' : 'X-Video-Expected-Cost']).toBe(String(spec.total_cost))
    expect(JSON.parse(init.body)).toEqual({ ...example, prompt: 'meadow' })
    expect(w.text()).toContain('价格已变化')
    expect(w.find('[data-testid=confirm]').exists()).toBe(false)
  })
  it('treats video 412 without an explicit price error as an unconfirmed order', async () => {
    open(vid)
    reply({ data: [vid] })
    reply({}, 412)
    await review()
    await w.get('[data-testid=confirm]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('核对账单')
    expect(w.find('[data-testid=confirm]').exists()).toBe(false)
    expect(send).toHaveBeenCalledTimes(2)
  })
  it('submits the full frame pair once after key verification with exact total', async () => {
    refreshUser.mockClear()
    open(vid, 'c')
    reply({ data: [vid] })
    reply({ id: 'vid_11111111-1111-4111-8111-111111111111', model: 'sample', status: 'queued', cost: 1.4 })
    await w.get('[data-role=first_frame]').setValue('https://example.org/start')
    await review()
    expect(send).not.toHaveBeenCalled()
    await w.get('[data-role=last_frame]').setValue('https://example.org/end')
    await review()
    expect(send.mock.calls[0][0]).toBe('/v1/videos/models')
    const confirm = w.get('[data-testid=confirm]')
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(2)
    const [path, init] = send.mock.calls[1]
    expect(path).toBe('/v1/videos')
    expect(JSON.parse(init.body)).toMatchObject({ variant_id: 'c', duration: '7', resolution: '4K',
      assets: [{ role: 'first_frame' }, { role: 'last_frame' }] })
    expect(init.headers['X-Video-Expected-Cost']).toBe('1.4')
    expect(refreshUser).toHaveBeenCalledTimes(1)
    expect(w.text()).toContain('排队中')
    expect(w.html()).not.toContain(key.key)
  })
  it.each(['png', 'jpeg', 'webp', 'bad-size', 'invalid', 'animated', 'wrong-riff', 'truncated', 'decode-error', 'apng', 'multiple'])('accepts only a decoded, correctly sized image (%s)', async kind => {
    vi.stubGlobal('Image', class {
      naturalWidth = kind === 'bad-size' ? 1024 : 1536
      naturalHeight = 1024
      decode = async () => { if (kind === 'decode-error') throw new Error() }
    })
    open(img)
    reply({ data: [img] })
    const webp = 'UklGRjgAAABXRUJQVlA4ICwAAACQAQCdASoQABAAAgA0JaACdLoAA5gA/u8pR8TxdvIb/6MP/xpH/GkfDmAAAA=='
    const png = 'iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAACXBIWXMAAAABAAAAAQBPJcTWAAAAFUlEQVR4nGNgqKsnDY1qGNUwfDUAAAK9/QGeD6RhAAAAAElFTkSuQmCC'
    const samples: Record<string, string> = {
      png, jpeg: '/9j/', invalid: 'not-image', animated: btoa(atob(webp).replace('VP8 ', 'ANMF')),
      'wrong-riff': btoa(atob(webp).replace('WEBP', 'WAVE')), truncated: webp.slice(0, -4),
      apng: btoa(atob(png).replace('IDAT', 'acTL'))
    }
    const item = { b64_json: samples[kind] ?? webp }
    reply({ data: kind === 'multiple' ? [item, item] : [item] })
    await review()
    await w.get('[data-testid=confirm]').trigger('click')
    await flushPromises()
    expect(send).toHaveBeenCalledTimes(2)
    if (!['png', 'jpeg', 'webp'].includes(kind)) {
      expect(w.find('a[download], [data-testid=confirm]').exists()).toBe(false)
      expect(w.text()).toContain(send.mock.calls[1][1].headers['X-Image-Request-Id'])
      expect(w.find('img').exists()).toBe(false)
      expect(w.text()).toContain('核对账单')
    } else {
      expect(w.text()).toContain(video.syncingBalance)
      expect(w.get('img').attributes('src')).toContain('data:image/' + kind)
      expect(w.get('a').attributes('download')).toBe(kind === 'jpeg' ? 'image.jpg' : 'image.' + kind)
    }
  })
  it.each([409, 412, 500])('image response %s does not retry', async status => {
    open(img)
    reply({ data: [img] })
    reply({}, status)
    await review()
    expect(send.mock.calls[0][0]).toBe('/v1/images/models')
    await w.get('[data-testid=confirm]').trigger('click')
    await flushPromises()
    const [path, init] = send.mock.calls[1]
    expect(path).toBe('/v1/images/generations')
    expect(JSON.parse(init.body)).toEqual({ model: img.model, prompt: 'meadow', variant_id: 'p', size: '1536x1024', quality: '1k', aspect_ratio: '3:2', n: 1, response_format: 'b64_json' })
    expect(init.headers['X-Image-Expected-Cost']).toBe('0.2')
    const uuid = init.headers['X-Image-Request-Id']
    expect(uuid).toMatch(/^[0-9a-f-]{36}$/)
    expect(w.text()).toContain(status === 412 ? '价格已变化' : uuid)
    w.unmount()
    open(img, 'p', { ...key, id: 7 })
    expect(w.find('form').exists()).toBe(status === 412)
    expect(send).toHaveBeenCalledTimes(2)
  })
  it.each(['missing', 'changed', 'offline', 'expired', 'multiple'])('blocks confirmation for %s', async mode => {
    open(img, 'p', { ...key, ...(mode === 'expired' ? { expires_at: '2020-01-01' } : mode === 'multiple' ? { group_ids: [3, 4] } : {}) })
    reply({ data: mode === 'missing' ? [] : [{ ...img, variants: [{ ...img.variants![0], total_cost: 10 }] }] }, mode === 'offline' ? 500 : 200)
    await review()
    expect(w.find('[data-testid=confirm]').exists()).toBe(false)
    expect(w.get('[role=alert]').text()).toBeTruthy()
    expect(send.mock.calls.some(([, init]) => init.method === 'POST')).toBe(false)
  })
})

describe('configuration contract with one required reference', () => {
  it.each(fixtures)('uses the declared unit and the full charge for $model', async listing => {
    const row = loginRow(listing) as Product
    const spec = listing.variants[0]
    const image = listing.media_type === 'image'
    expect(normalizeRow(row).unit).toBe(listing.unit)
    open(row, spec.id)
    await review()
    expect(send).not.toHaveBeenCalled()
    const url = 'https://example.invalid/ref.png'
    await w.get('[data-role=reference]').setValue(url)
    reply({ data: [row] })
    reply({ error: { code: 'video_price_changed' } }, 412)
    await review()
    expect(w.text()).toContain(image ? '0.47 余额' : '0.57 余额')
    expect(w.html()).not.toMatch(/private-|purchase_fen|内部线路/)
    await w.get('[data-testid=confirm]').trigger('click')
    await flushPromises()
    expect(send.mock.calls.map(([path]) => path)).toEqual(image
      ? ['/v1/images/models', '/v1/images/generations'] : ['/v1/videos/models', '/v1/videos'])
    const req = send.mock.calls[1][1]
    expect(req.headers[image ? 'X-Image-Expected-Cost' : 'X-Video-Expected-Cost']).toBe(image ? '0.47' : '0.57')
    expect(req.headers[image ? 'X-Image-Request-Id' : 'Idempotency-Key']).toBeTruthy()
    expect(JSON.parse(req.body)).toEqual({ model: listing.model, prompt: 'meadow', variant_id: spec.id,
      assets: [{ type: 'image', role: 'reference', url }],
      ...(image ? { aspect_ratio: '5:4', size: '640x512', quality: 'fine', n: 1, response_format: 'b64_json' }
        : { ratio: '5:4', resolution: '320p', duration: '3' }) })
    expect(w.text()).toContain('价格已变化')
  })
  it.each([{ total_cost: 0.19 }, { total_cny: 0.19 }, { price: 0.22 }, { cost: 0.56 },
    { price_cny: 0.20 }, { unit: 'request' }, { available: false }, { mode: 'future' }])(
    'denies malformed or stale authorization before posting %#', async diff => {
      const row = loginRow(fixtures[1]) as Product
      open(row)
      const changed = { ...row, variants: [{ ...row.variants![0], ...diff }] }
      expect(listedSales({ ...fixtures[1], variants: changed.variants as Variant[] })).toEqual([])
      reply({ data: [changed] })
      await w.get('[data-role=reference]').setValue('https://example.invalid/ref.png')
      await review()
      expect(send).toHaveBeenCalledTimes(1)
      expect(w.find('[data-testid=confirm]').exists()).toBe(false)
    })
})

it.each([
  { messages: video, rate: '0.19 余额 / 秒', settled: '0.57 余额' },
  { messages: english, rate: '0.19 credits / sec', settled: '0.57 credits' }
])('matches the review and recorded charge in both locales %#', ({ messages, rate, settled }) => {
  const i18n = createI18n({ legacy: false, locale: 'test', messages: { test: { video: messages } } })
  const t = (key: string) => i18n.global.t(key)
  const spec = options(normalizeRow(loginRow(fixtures[1]) as Product))[0]
  expect(quote(spec, t)).toContain(rate)
  expect(quote(spec, t)).toContain(settled)
  expect(quote(spec, t)).not.toMatch(/[¥$]/)
  expect(usageCharge(0.57, t)).toBe(settled)
})
