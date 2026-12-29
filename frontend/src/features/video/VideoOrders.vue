<template>
  <BaseDialog :show="true" :title="t('video.orders')" width="wide" @close="emit('close')">
    <div ref="panel" class="space-y-4 text-sm text-gray-800 dark:text-dark-100">
      <form class="grid items-end gap-3 sm:grid-cols-[1fr_10rem_auto]" @submit.prevent="load('')">
        <label>{{ t('video.searchBy') }}
          <input v-model.trim="query" type="search" maxlength="128" class="input" autocomplete="off" />
        </label>
        <label>{{ t('video.orderStatus') }}
          <select v-model="status" class="input" @change="load('')">
            <option value="">{{ t('video.allOrders') }}</option>
            <option v-for="s in states" :key="s" :value="s">{{ t('video.states.' + s) }}</option>
          </select>
        </label>
        <button type="submit" class="btn btn-primary">{{ t('video.search') }}</button>
      </form>
      <p v-if="loading" role="status">{{ t('video.orderLoading') }}</p>
      <p v-else-if="failed" role="alert">{{ t('video.orderError') }}</p>
      <p v-else-if="dirty" role="status">{{ t('video.searchHint') }}</p>
      <p v-else-if="!items.length" role="status">{{ t('video.noOrders') }}</p>
      <ul v-else class="space-y-3" :aria-label="t('video.orders')">
        <li v-for="o in items" :key="o.id" class="space-y-2 rounded-xl border border-gray-300 p-3 dark:border-dark-600 [overflow-wrap:anywhere]">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <strong>{{ o.username || '—' }} · {{ t('video.states.' + o.status) }}</strong>
            <span class="font-semibold tabular-nums">{{ t('video.' + payment(o.status), { price: o.amount.replace(/\.?0+$/, '') }) }}</span>
          </div>
          <p>{{ o.account || '—' }} · {{ o.model }} · {{ o.resolution }} · {{ o.seconds }} s</p>
          <code class="block select-all text-xs">{{ o.id }}</code>
          <p class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-700 dark:text-dark-200">
            <span>{{ t('video.createdCN') }} {{ date(o.created_at) }}</span>
            <span>{{ t('video.updatedCN') }} {{ date(o.updated_at) }}</span>
          </p>
          <p v-if="o.status === 'unknown'" class="font-medium">{{ t('video.holdNotice') }}</p>
        </li>
      </ul>
      <div v-if="next || history.length" class="flex items-center justify-between gap-2">
        <button class="btn btn-secondary" :disabled="!history.length" @click="previous">{{ t('video.previous') }}</button>
        <button class="btn btn-secondary" :disabled="!next" @click="forward">{{ t('video.next') }}</button>
      </div>
    </div>
  </BaseDialog>
</template>
<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { apiClient } from '@/api/client'

const states = ['unknown', 'submitting', 'queued', 'in_progress', 'completed', 'failed'] as const
type State = typeof states[number]
type Order = {
  id: string; username: string; account: string; model: string; resolution: string
  seconds: number; amount: string; status: State; created_at: string; updated_at: string
}
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const query = ref('')
const status = ref('')
const items = ref<Order[]>([])
const next = ref('')
const history = ref<string[]>([])
const panel = ref<HTMLElement>()
const dirty = ref(false)
const loading = ref(false)
const failed = ref(false)
let cursor = ''
let request: AbortController | undefined
function payment(s: State) {
  return s === 'completed' ? 'charged' : s === 'failed' ? 'returned' : 'held'
}
function date(value: string) {
  return new Date(value).toLocaleString(locale.value, { timeZone: 'Asia/Shanghai', hour12: false })
}
watch(query, () => {
  dirty.value = true
  request?.abort()
  next.value = ''
  history.value = []
  loading.value = false
  items.value = []
  failed.value = false
}, { flush: 'sync' })
async function load(before: string, stack: string[] = []) {
  request?.abort()
  const controller = request = new AbortController()
  dirty.value = false
  loading.value = true
  failed.value = false
  items.value = []
  next.value = ''
  history.value = []
  try {
    const { data } = await apiClient.get<{ items: Order[]; next: string }>('/admin/video-orders', {
      params: { q: query.value, status: status.value, before }, signal: controller.signal
    })
    if (controller.signal.aborted) return
    items.value = data.items
    next.value = data.next
    history.value = stack
    cursor = before
    panel.value?.closest('.modal-body')?.scrollTo?.(0, 0)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
function changePage(before: string, stack: string[]) {
  // The pagination controls disappear while loading. Keep filters and search focused otherwise.
  panel.value?.querySelector('input')?.focus({ preventScroll: true })
  void load(before, stack)
}
function forward() { changePage(next.value, [...history.value, cursor]) }
function previous() { changePage(history.value[history.value.length - 1], history.value.slice(0, -1)) }
function trap(event: KeyboardEvent) {
  if (event.key !== 'Tab') return
  const dialog = panel.value?.closest('[role="dialog"]')
  if (!dialog || !dialog.contains(document.activeElement)) return
  const nodes = dialog.querySelectorAll<HTMLElement>('button:enabled, input:enabled, select:enabled')
  const first = nodes[0], last = nodes[nodes.length - 1]
  if (document.activeElement === (event.shiftKey ? first : last)) {
    event.preventDefault()
    const target = event.shiftKey ? last : first
    target.focus()
  }
}
onMounted(() => { document.addEventListener('keydown', trap); void load('') })
onUnmounted(() => { request?.abort(); document.removeEventListener('keydown', trap) })
</script>
