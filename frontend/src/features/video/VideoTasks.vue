<template>
  <section class="space-y-4 text-sm" :aria-label="t('video.tasks')">
    <form class="card grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4" @submit.prevent="load(1)">
      <label>{{ t('video.orderStatus') }}
        <select v-model="status" class="input" @change="load(1)">
          <option value="">{{ t('video.allOrders') }}</option>
          <option v-for="name in states.filter(state => state !== 'submitting')" :key="name" :value="name">{{ t('video.states.' + name) }}</option>
        </select>
      </label>
      <label>{{ t('keys.apiKey') }}
        <select v-model="keyId" class="input" @change="load(1)">
          <option value="">{{ t('video.byKey') }}</option>
          <option v-for="item in keys" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
      <label>{{ t('video.model') }}
        <input v-model.trim="model" type="search" class="input" maxlength="128" autocomplete="off" />
      </label>
      <label>{{ t('video.taskId') }}
        <input v-model.trim="task" type="search" class="input" maxlength="128" autocomplete="off" placeholder="vid_…" />
      </label>
      <div class="col-span-full flex flex-wrap gap-2">
        <button type="submit" class="btn btn-primary">{{ t('video.search') }}</button>
        <button v-if="filtered" class="btn btn-secondary" type="button" @click="reset">{{ t('video.reset') }}</button>
        <button class="btn btn-secondary" type="button" :disabled="busy" @click="load(dirty ? 1 : page)">{{ t('common.refresh') }}</button>
        <RouterLink to="/model-plaza?embedded=1&kind=video" class="btn btn-secondary sm:ms-auto">{{ t('video.newFromPlaza') }}</RouterLink>
      </div>
    </form>
    <p v-if="busy" class="card p-5" role="status">{{ t('video.orderLoading') }}</p>
    <p v-else-if="invalid" class="card p-5" role="alert">{{ t('video.idError') }}</p>
    <p v-else-if="failed" class="card p-5" role="alert">{{ t('video.taskError') }}
      <button class="btn btn-secondary" type="button" @click="load(page)">{{ t('common.tryAgain') }}</button>
    </p>
    <p v-else-if="dirty" class="card p-5" role="status">{{ t('video.searchHint') }}</p>
    <p v-else-if="!rows.length" class="card p-5" role="status">{{ t(filtered ? 'video.noMatch' : 'video.noTasks') }}</p>
    <ul v-else class="grid gap-3">
      <li v-for="row in rows" :key="row.id" class="card min-w-0 space-y-3 p-4 [overflow-wrap:anywhere]">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <h3 class="text-base font-semibold"><MediaIcon kind="video" /> {{ publicName(row.model, t('video.videoUse')) }}</h3>
          <strong class="rounded-lg bg-[var(--well)] px-3 py-1 text-[var(--link)]">{{ t('video.states.' + row.status) }}</strong>
        </div>
        <div class="flex flex-wrap gap-x-4 gap-y-1 tabular-nums">
          <span>{{ publicName(row.resolution, '—') }} · {{ row.seconds }} s {{ row.ratio ? ' · ' + row.ratio : '' }}</span>
          <span>{{ keys.find(k => k.id === row.api_key_id)?.name || '—' }}</span>
          <span v-if="usageUnit({ media_type: 'video', unit: row.unit }, t)">{{ t('video.units.' + row.unit) }}</span>
          <strong>{{ t('video.' + payment(row.status), { price: credits(row.cost) }) }}</strong>
        </div>
        <p class="text-xs text-[var(--muted)]">{{ t('video.createdCN') }} {{ date(row.created_at) }}
          · {{ t('video.id') }} <code class="select-all">{{ row.id }}</code>
        </p>
        <p v-if="row.status === 'unknown'" role="status">{{ t('video.pendingHint') }}</p>
        <div v-if="row.status === 'completed' || row.status === 'failed'" class="flex flex-wrap items-center gap-2">
          <template v-if="row.status === 'completed'">
            <VideoMedia :id="row.id" :expires-at="row.expires_at" :path="row.url" :model="row.model" />
          </template>
          <RouterLink v-if="groupFor(row) && publicName(row.model, '')" :to="{ path: '/keys', query: { video: row.model, group: groupFor(row), resolution: row.resolution, ...(row.variant_id ? { variant: row.variant_id } : {}) } }"
            class="btn btn-secondary">{{ t(row.status === 'failed' ? 'video.retry' : 'video.again') }}</RouterLink>
        </div>
      </li>
    </ul>
    <div v-if="!dirty && !busy && !failed && (total > size || page > 1)" class="flex flex-wrap items-center justify-between gap-2">
      <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="load(page - 1)">{{ t('video.previous') }}</button>
      <span role="status">{{ t('video.page', { page, total }) }}</span>
      <button type="button" class="btn btn-secondary" :disabled="page * size >= total" @click="load(page + 1)">{{ t('video.next') }}</button>
    </div>
  </section>
</template>
<script setup lang="ts">
import { useMediaBalance } from '@/features/media/balance'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import type { ApiKey } from '@/types'
import MediaIcon from '../media/MediaIcon.vue'
import { usageUnit } from '../media/usage'
import { publicName } from '../media/catalog'
import VideoMedia from './VideoMedia.vue'
import { validId } from './client'
import { credits } from './pricing'

const states = ['submitting', 'queued', 'in_progress', 'completed', 'failed', 'unknown'] as const
type State = typeof states[number]
interface Task {
  id: string; model: string; api_key_id: number; status: State; cost: number
  unit?: 'second' | 'request'
  variant_id?: string; resolution: string; seconds: number; ratio?: string; created_at: string; url?: string; expires_at?: string | number
}
const refreshBalance = useMediaBalance()
const props = defineProps<{ keys: ApiKey[]; initialTask?: string; initialKey?: number }>()
const { t, locale } = useI18n()
const status = ref('')
const task = ref(props.initialTask ?? '')
const model = ref('')
const keyId = ref<number | ''>(props.initialKey ?? '')
const rows = ref<Task[]>([])
const busy = ref(false)
const failed = ref(false)
const dirty = ref(false)
const page = ref(1)
const size = 10
const total = ref(0)
const filtered = computed(() => !!(task.value || model.value || keyId.value || status.value))
const invalid = computed(() => !!task.value && !validId(task.value))
let request: AbortController | undefined

function payment(state: State) {
  return state === 'completed' ? 'charged' : state === 'failed' ? 'returned' : 'held'
}
function groupFor(row: Task) {
  return props.keys.find(k => k.id === row.api_key_id)?.group_id
}
function date(value: string) {
  return new Date(value).toLocaleString(locale.value, { timeZone: 'Asia/Shanghai', hour12: false })
}
watch([task, model, keyId, status], () => {
  request?.abort()
  dirty.value = true
  failed.value = busy.value = false
  rows.value = []
}, { flush: 'sync' })
function reset() {
  status.value = task.value = model.value = keyId.value = ''
  void load(1)
}
async function load(number: number) {
  request?.abort()
  if (invalid.value) return
  const controller = request = new AbortController()
  busy.value = true
  dirty.value = failed.value = false
  rows.value = []
  page.value = number
  try {
    const { data } = await apiClient.get<{ items: Task[]; total: number }>('/video/tasks', {
      params: { page: number, page_size: size, api_key_id: keyId.value || undefined, status: status.value || undefined,
        model: model.value || undefined, task_id: task.value || undefined },
      signal: controller.signal
    })
    if (controller.signal.aborted) return
    if (!Array.isArray(data.items) || !Number.isSafeInteger(data.total) || data.total < 0 ||
        !data.items.every(r => typeof r.model === 'string' && validId(r.id) && states.includes(r.status) && Number.isFinite(r.cost) && r.cost >= 0 &&
          (!task.value || r.id === task.value) && (!keyId.value || r.api_key_id === keyId.value) &&
          (!status.value || r.status === status.value))) throw new Error('Invalid tasks')
    rows.value = data.items
    total.value = data.total
    if (data.items.some(r => r.status === 'completed' || r.status === 'failed')) refreshBalance()
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
onMounted(() => load(1))
onBeforeUnmount(() => request?.abort())
</script>
<style scoped>
label { min-width: 0; font-weight: 500; }
.input { display: block; width: 100%; min-width: 0; margin-top: .35rem; }
.btn { min-height: 2.75rem; white-space: normal; }
</style>
