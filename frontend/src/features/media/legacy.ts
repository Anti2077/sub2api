import type { Group } from '@/types'
import type { Media } from './catalog'

// Only pre-catalog responses can use these display hints and old group permissions.
export function legacyImage(name: string) {
  return /^(?:gpt-image-|dall-e-)/i.test(name)
}

export function legacyLabel(name: string): Media | undefined {
  if (legacyImage(name) || /图片生成|生成图片|image generation/i.test(name)) return 'image'
  if (/视频生成|生成视频|video generation/i.test(name)) return 'video'
}

export function supportsExistingImages(group: Pick<Group, 'allow_image_generation' | 'model_allowlist' | 'media_models'>) {
  const list = group.model_allowlist
  return !('media_models' in group) && !!group.allow_image_generation && (!list?.enabled || !!list.models?.some(legacyImage))
}

// Earlier gateway catalogs duplicated the whole CNY total in price_cny.
// Never use this alias for the balance charge or for new group/plaza declarations.
export function legacyCnyTotal(v: import('./variants').Variant) {
  return v.unit === 'second' && (v.seconds ?? 0) > 1 && v.price_cny === v.total_cny
}
