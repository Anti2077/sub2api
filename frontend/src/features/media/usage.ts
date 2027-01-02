import { credits } from '../video/pricing'
import { mediaKind, publicName, type Media } from './catalog'

export interface MediaUsage {
  media_type?: string | null
  billing_mode?: string | null
  video_task_id?: string
  image_count?: number
  model?: string
  media_unit?: string | null
  video_count?: number
  video_resolution?: string | null
  video_duration_seconds?: number | null
  image_size?: string | null
  unit?: string
  actual_cost?: number | null
}

// Historical records are snapshots. Never apply current offers to a past charge.
export function usageMedia(row: MediaUsage): Media | undefined {
  if (row.billing_mode === 'token') return
  if (row.media_type) return mediaKind('', row.media_type)
  if (row.video_task_id || (row.video_count ?? 0) > 0) return 'video'
  return mediaKind('', undefined, row.billing_mode, row.media_unit ?? row.unit) ?? ((row.image_count ?? 0) > 0 ? 'image' : undefined)
}

type Translate = (key: string) => string
export function usageName(row: MediaUsage, t: Translate) {
  const kind = usageMedia(row)
  return kind ? publicName(row.model || '', '') || t('video.' + kind + 'Use') : row.model || '—'
}

export function usageCharge(value: number | null | undefined, t: Translate) {
  return value != null && Number.isFinite(value) && value >= 0 ? credits(value) + ' ' + t('video.balance') : '—'
}

export function usageUnit(row: MediaUsage, t: Translate) {
  const kind = usageMedia(row)
  const unit = 'media_unit' in row ? row.media_unit : row.unit
  if (!kind || !unit || (unit !== 'request' && unit !== (kind === 'video' ? 'second' : 'image'))) return ''
  return t('video.units.' + unit)
}

export function usageDetails(row: MediaUsage) {
  const kind = usageMedia(row)
  if (!kind) return ''
  const count = kind === 'video' ? row.video_count : row.image_count
  const size = kind === 'video' ? row.video_resolution : row.image_size
  const duration = kind === 'video' && row.video_duration_seconds
  return [count && Number.isSafeInteger(count) && count > 0 && '×' + count,
    typeof size === 'string' && /^[a-z0-9._-]{1,64}$/i.test(size) && publicName(size, ''),
    duration && Number.isSafeInteger(duration) && duration > 0 && duration + ' s'].filter(Boolean).join(' · ')
}
