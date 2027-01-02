import { describe, expect, it } from 'vitest'
import { groupKind, priceLabel, publicName, sizes, validImage, type ImageOffer } from '../catalog'
import { validOffer, type Offer } from '../../video/directory'
import { credits } from '../../video/pricing'
const t = (s: string) => s.split('.').pop()!
const image: ImageOffer = {
  model: 'demo', media_type: 'image', unit: 'image', available: true, group_id: 3, group_name: 'Images',
  prices: { default: 0.2 }, price_cny: 0.2, sizes: ['square', 'wide']
}
const video: Offer = {
  model: 'example', unit: 'second', format: 'prompt', media_type: 'video', available: true, group_id: 2,
  group_name: 'Video', prices: { default: 0.1 }, resolutions: ['1080p'], ratios: ['9:16'], durations: [7], supports_image: false
}
describe('media catalogs', () => {
  it('selects only enabled, priced image sizes', () => {
    expect(validImage(image)).toBe(true)
    expect(sizes({ ...image, prices: { wide: 0.3 } })).toEqual(['wide'])
    for (const change of [{ available: undefined }, { available: false }, { prices: { square: -1 } },
      { prices: { unknown: 1 } }, { prices: {} }, { sizes: [] }, { sizes: ['https://example.org'] }]) {
      expect(validImage({ ...image, ...change } as ImageOffer)).toBe(false)
    }
  })
  it('shows only the billed credits even when retail CNY differs', () => {
    expect(priceLabel(image, 'wide', t)).toBe('0.2 balance / image')
    expect(priceLabel({ ...image, price_cny: undefined }, 'wide', t)).toBe('0.2 balance / image')
    expect(priceLabel({ ...image, price_cny: 0.3 }, 'wide', t)).toBe('0.2 balance / image')
    expect(priceLabel(video, '1080p', t)).toBe('0.1 balance / second')
    expect(credits(video.prices.default!, 7)).toBe('0.7')
    expect(validOffer(video)).toBe(true)
    expect(validOffer({ ...video, resolutions: [] })).toBe(false)
    expect(priceLabel(video, '720p', t)).toBe('noQuote')
  })
  it('keeps general groups separate and hides internal labels', () => {
    expect(groupKind({ id: 2, media_type: 'text' }, [video], [])).toBeUndefined()
    expect(groupKind({ id: 2, platform: 'anthropic' }, [video], [])).toBeUndefined()
    expect(groupKind({ id: 2, platform: 'openai' }, [video], [])).toBe('video')
    expect(groupKind({ id: 1, allow_image_generation: true }, [], [])).toBeUndefined()
    expect(groupKind({ id: 3 }, [], [image])).toBe('image')
    expect(publicName('内部线路', 'Video')).toBe('Video')
  })
})
