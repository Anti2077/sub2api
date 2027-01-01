import { onBeforeUnmount, shallowRef, ref, watch, type Ref } from 'vue'
import { normalize, options } from '../media/variants'
import type { Product } from '../media/catalog'
import { apiClient } from '@/api/client'
import { validModel, type VideoModel } from './pricing'
import { validImage, validMeta, videoSizes, type Metadata, type ImageOffer } from '../media/catalog'

export interface Offer extends VideoModel, Metadata {
  durations: number[]
  ratios: string[]
  resolutions?: string[]
  supports_image: boolean
}

export function validOffer(item: Offer) {
  return validMeta(item, 'video') && validModel(item) &&
    (item.resolutions == null || (Array.isArray(item.resolutions) &&
      new Set(item.resolutions).size === item.resolutions.length)) &&
    videoSizes(item).length > 0 &&
    Array.isArray(item.durations) && item.durations.length > 0 &&
    item.durations.every(n => Number.isInteger(n) && n >= 1 && n <= 60) &&
    Array.isArray(item.ratios) && item.ratios.length > 0 &&
    item.ratios.every(r => typeof r === 'string' && /^[1-9]\d{0,2}:[1-9]\d{0,2}$/.test(r)) &&
    typeof item.supports_image === 'boolean'
}

function directory<T extends Product>(enabled: Ref<boolean>, path: string, valid: (item: T) => boolean) {
  const offers = shallowRef<T[]>([])
  const catalog = shallowRef<T[]>([])
  const busy = ref(false)
  const failed = ref(false)
  const legacy = ref(false)
  let active: AbortController | undefined
  async function reload() {
    active?.abort()
    catalog.value = offers.value = []
    failed.value = legacy.value = false
    busy.value = enabled.value
    if (!enabled.value) return
    const controller = active = new AbortController()
    try {
      const { data } = await apiClient.get<{ data: T[] } | T[]>(path, { signal: controller.signal })
      if (controller.signal.aborted) return
      const rows = Array.isArray(data) ? data : data.data
      if (!Array.isArray(rows)) throw new Error('Invalid directory')
      const ids = new Set<string>()
      for (const row of rows) {
        const id = JSON.stringify([row?.group_id, row?.model])
        if (ids.has(id)) throw new Error('Ambiguous price')
        ids.add(id)
      }
      const kind = path === '/image/models' ? 'image' : 'video'
      const items: T[] = []
      for (const row of rows) {
        if (row && typeof row === 'object' && 'variants' in row) {
          const item = normalize(row, kind)
          if (item) items.push(item as T)
          else failed.value = true
        } else if (valid(row)) items.push(row)
        else if (row?.available !== false) failed.value = true
      }
      catalog.value = items
      offers.value = items.filter(o => !o.variants || options(o).length > 0)
    } catch (error) {
      if (!controller.signal.aborted) {
        legacy.value = path === '/image/models' && (error as { status?: number })?.status === 404
        failed.value = !legacy.value
      }
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  }
  watch(enabled, reload, { immediate: true })
  onBeforeUnmount(() => active?.abort())
  return { offers, catalog, busy, failed, legacy, reload }
}

export const useImageDirectory = (enabled: Ref<boolean>) => directory<ImageOffer>(enabled, '/image/models', validImage)
export const useVideoDirectory = (enabled: Ref<boolean>) => directory<Offer>(enabled, '/video/models', validOffer)
