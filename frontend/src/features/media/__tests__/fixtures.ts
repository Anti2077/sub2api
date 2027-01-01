import type { Listing } from '../variants'

const reference = { type: 'image', role: 'reference', min: 1, max: 1 } as const
const shared = { available: true, assets: [reference], ratio: '5:4' }
export const fixtures: Listing[] = [
  { model: 'quartz7', media_type: 'image', available: true, unit: 'image',
    variants: [{ ...shared, id: 'slot_A', mode: 'image_to_image', size: '640x512', quality: 'fine', n: 1,
      unit: 'image', price: 0.47, price_cny: 0.47, total_cost: 0.47, total_cny: 0.47, cost: 0.47 }] },
  { model: 'basalt8', media_type: 'video', available: true, unit: 'second',
    variants: [{ ...shared, id: 'slot_B', mode: 'image_to_video', resolution: '320p', seconds: 3,
      unit: 'second', price: 0.19, price_cny: 0.19, total_cost: 0.57, total_cny: 0.57, cost: 0.57 }] }
]

export const loginRow = (listing: Listing, id = 3) => ({
  ...listing, group_id: id, group_name: '内部线路', ...(listing.media_type === 'video' ? { format: 'prompt' } : {}),
  brand: 'private-brand', purchase_fen: 37, account: 'private-account', protocol: 'private-protocol'
})
