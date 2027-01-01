import { listedSales, matchesKey, normalize, options, restrictProduct } from '../variants'
import { fixtures, loginRow } from './fixtures'
import type { Product } from '../catalog'
import { describe, expect, it } from 'vitest'
import { groupKind, mediaKind, sizes, validImage, type ImageOffer } from '../catalog'
import { usageCharge, usageDetails, usageMedia, usageName, usageUnit } from '../usage'
import { imageExample, activeMediaKey } from '../protocol'
import { validOffer, type Offer } from '../../video/directory'
import { buildAdapter, readAdapter } from '../../video/adapter'
import type { ApiKey, Group } from '@/types'

const t = (key: string) => key
const img: ImageOffer = { model: 'novel.canvas-v7', media_type: 'image', unit: 'image',
  group_id: 97, group_name: 'Canvas', available: true, prices: { default: 0.19 },
  sizes: ['1760x880'], qualities: ['ultra'], max_images: 2 }
const vid: Offer = { model: 'novel.motion-v7', media_type: 'video', unit: 'second', format: 'prompt',
  group_id: 99, group_name: 'Motion', available: true, prices: { '1440p': 0.17, '6K': 0.34 },
  resolutions: ['6K', '1440p'], ratios: ['7:3'], durations: [13], supports_image: false }

describe('configuration only media', () => {
  it('uses explicit kind and billing metadata before legacy labels', () => {
    expect(mediaKind('muse-video-test', 'image')).toBe('image')
    expect(mediaKind('sr-5.5', 'text')).toBeUndefined()
    expect(mediaKind('magi-2-pack')).toBeUndefined()
    expect(mediaKind(img.model, undefined, 'image')).toBe('image')
    expect(groupKind({ id: 99 }, [vid], [])).toBe('video')
    expect(groupKind({ id: 97 }, [], [img])).toBe('image')
  })
  it('generates a legacy image example using the declared quality', () => {
    expect(validImage(img)).toBe(true)
    expect(imageExample(img, sizes(img)[0], 'demo')).toEqual({
      model: img.model, size: '1760x880', prompt: 'demo', quality: 'ultra', n: 1, response_format: 'b64_json'
    })
    expect(validImage({ ...img, disabled_reason: 'hold' })).toBe(false)
  })
  it('retains new video price tiers in directory order and round trips saved tariffs', () => {
    expect(validOffer(vid)).toBe(true)
    expect(sizes(vid)).toEqual(['6K', '1440p'])
    const costs = { '6K': 0.21, '1440p': 0.1 }
    const draft = readAdapter({ enabled: true, models: [{ ...vid, costs }] })
    const group = { id: 99, platform: 'openai', subscription_type: 'standard' } as Group
    expect(buildAdapter(draft, 'https://example.invalid/v1', [99], [group])).toMatchObject({
      adapter: { models: [{ prices: vid.prices, costs }] }
    })
  })
  it.each(['', 'constructor', 'toString', '__proto__', 'https://example.org', 'default'])('rejects unsafe tiers %s', tier => {
    expect(validOffer({ ...vid, prices: { default: 2 }, resolutions: [tier] })).toBe(false)
  })
  it('does not infer prices or units from a current offer', () => {
    const row = { media_type: 'video', model: vid.model, unit: 'second', image_count: 2 }
    expect(usageMedia(row)).toBe('video')
    expect(usageUnit(row, t)).toBe('video.units.second')
    expect(usageUnit({ ...row, unit: 'bad' }, t)).toBe('')
    expect(usageUnit({ ...row, unit: 'image' }, t)).toBe('')
    expect(usageMedia({ media_type: 'image', billing_mode: 'token' })).toBeUndefined()
    expect(usageCharge(0, t)).toBe('0 video.balance')
    expect(usageCharge(null, t)).toBe('—')
    expect(usageCharge(1e-8, t)).toBe('0.00000001 video.balance')
    expect(usageName({ ...row, model: '内部线路' }, t)).toBe('video.videoUse')
    expect(usageMedia({ model: img.model })).toBeUndefined()
    expect(usageMedia({ image_count: 1, billing_mode: 'token' })).toBeUndefined()
  })
  it('rejects inactive, expired, mismatched and exhausted keys for both kinds', () => {
    const key = { group_id: 99, status: 'active', key: 'synthetic' } as ApiKey
    expect(activeMediaKey(key)).toBe(true)
    for (const diff of [{ status: 'inactive' }, { group_ids: [99, 2] }, { group: { id: 2 } },
      { expires_at: '2020-01-01' }, { quota: 1, quota_used: 1 }]) {
      expect(activeMediaKey({ ...key, ...diff } as ApiKey)).toBe(false)
    }
  })
})

it('uses only a historical unit and actual output metadata, never a current catalog rate', () => {
  const item = { media_type: 'video', video_duration_seconds: 3, video_count: 1, video_resolution: '320p' }
  expect(usageDetails(item)).toBe('×1 · 320p · 3 s')
  expect(usageUnit(item, t)).toBe('')
  expect(usageUnit({ ...item, media_unit: 'second', unit: 'request' }, t)).toBe('video.units.second')
  expect(usageUnit({ ...item, media_unit: 'future', unit: 'second' }, t)).toBe('')
  expect(usageDetails({ media_type: 'image', image_count: 1, image_size: '640x512' })).toBe('×1 · 640x512')
  expect(usageDetails({ ...item, video_resolution: 'https://example.invalid' })).not.toContain('https')
})

it('restricts the old total alias to matching legacy directories, rejecting it for new declarations', () => {
  const m = fixtures[1]
  const legacy = { ...m, variants: [{ ...m.variants[0], price_cny: 0.57 }] }
  const row = normalize(loginRow(m) as Product, 'video')!
  const old = normalize(loginRow(legacy) as Product, 'video')!
  expect(listedSales(legacy)).toEqual([])
  expect(restrictProduct(old, [m])).toBeUndefined()
  expect(matchesKey(row, options(row)[0], [loginRow(legacy) as Product])).toBe(false)
  expect(matchesKey(old, options(old)[0], [loginRow(legacy) as Product])).toBe(true)
})
