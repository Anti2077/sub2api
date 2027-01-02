import { onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { apiClient } from '@/api/client'
import { validModel, type VideoModel } from './pricing'

export interface Offer extends VideoModel {
  group_id: number
  group_name: string
  unit: 'request'
  durations: number[]
  ratios: string[]
  supports_image: boolean
  price_cny?: number
}

export function validOffer(item: Offer) {
  return validModel(item) && (item.price_cny == null || (Number.isFinite(item.price_cny) && item.price_cny > 0)) && item.unit === 'request' &&
    Number.isSafeInteger(item.group_id) && item.group_id > 0 &&
    typeof item.group_name === 'string' && !!item.group_name.trim() &&
    Array.isArray(item.durations) && item.durations.length > 0 &&
    item.durations.every(n => Number.isInteger(n) && n >= 1 && n <= 60) &&
    Array.isArray(item.ratios) && item.ratios.length > 0 &&
    item.ratios.every(r => /^\d{1,3}:\d{1,3}$/.test(r)) &&
    typeof item.supports_image === 'boolean'
}

export function useVideoDirectory(enabled: Ref<boolean>) {
  const offers = ref<Offer[]>([])
  const busy = ref(false)
  const failed = ref(false)
  let active: AbortController | undefined
  async function reload() {
    active?.abort()
    offers.value = []
    failed.value = false
    busy.value = enabled.value
    if (!enabled.value) return
    const controller = active = new AbortController()
    try {
      const { data } = await apiClient.get<{ data: Offer[] } | Offer[]>('/video/models', { signal: controller.signal })
      if (controller.signal.aborted) return
      const rows = Array.isArray(data) ? data : data.data
      if (!Array.isArray(rows) || !rows.every(validOffer)) throw new Error('Invalid offers')
      offers.value = rows
    } catch {
      if (!controller.signal.aborted) failed.value = true
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  }
  watch(enabled, reload, { immediate: true })
  onBeforeUnmount(() => active?.abort())
  return { offers, busy, failed, reload }
}
