<template>
  <AppLayout>
    <ModelServiceNav :model="linkedModel(modelNames)" :busy="refreshing" :failed="failed" :stamp="updatedAt"
      :summary="failed ? t('serviceRail.failed') : t('serviceRail.monitor', { up: healthy, count: visible.length })" />
    <div class="flex flex-wrap items-center justify-between gap-x-4">
      <label class="relative mt-3 w-full sm:max-w-xs sm:mt-0">
        <Icon name="search" size="md" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
        <input v-model="searchQuery" class="input pl-10" type="search" :placeholder="t('serviceRail.search')" :aria-label="t('serviceRail.search')" />
      </label>
      <MonitorHero
      :overall-status="overallStatus"
      :interval-seconds="DEFAULT_INTERVAL_SECONDS"
      :window="currentWindow"
      :loading="refreshing"
      :auto-refresh="autoRefresh"
      @update:window="handleWindowChange"
      @refresh="refresh()"
      />
    </div>
    <div class="mb-4 flex flex-wrap items-center gap-3 text-xs text-[var(--muted)]">
      <span v-if="updatedAt">{{ t('serviceRail.synced', { time: new Date(updatedAt).toLocaleTimeString() }) }}</span>
      <button v-if="searchQuery" type="button" class="text-[var(--link)] underline" @click="searchQuery = ''">{{ t('serviceRail.reset') }}</button>
      <span v-if="failed || detailFailed" role="alert" class="text-amber-800 dark:text-amber-300">
        {{ failed ? t('serviceRail.refreshFailed') : t('channelStatus.detailLoadError') }}
        <button type="button" class="ml-2 underline" :disabled="refreshing" @click="refresh()">{{ t('common.tryAgain') }}</button>
      </span>
    </div>
    <p v-if="!loading && !visible.length && query && !failed" class="card p-8 text-center text-sm" role="status">{{ t('serviceRail.noMonitor') }}</p>
    <MonitorCardGrid
      v-else-if="!failed || visible.length"
      :items="visible"
      :window="currentWindow"
      :countdown-seconds="autoRefresh.enabled.value ? countdown : 0"
      :loading="loading"
      :detail-cache="detailCache"
      @card-click="openDetail"
    />

    <MonitorDetailDialog
      :show="showDetail"
      :monitor-id="detailTarget?.id ?? null"
      :title="detailTitle"
      @close="closeDetail"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useModelSearch } from '@/composables/useModelSearch'
import ModelServiceNav from '@/components/modelPlaza/ModelServiceNav.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  list as listChannelMonitorViews,
  status as fetchChannelMonitorDetail,
  type UserMonitorView,
  type UserMonitorDetail,
} from '@/api/channelMonitor'
import AppLayout from '@/components/layout/AppLayout.vue'
import MonitorHero, {
  type MonitorWindow,
  type OverallStatus,
} from '@/components/user/monitor/MonitorHero.vue'
import MonitorCardGrid from '@/components/user/monitor/MonitorCardGrid.vue'
import MonitorDetailDialog from '@/components/user/MonitorDetailDialog.vue'
import { DEFAULT_INTERVAL_SECONDS, STATUS_OPERATIONAL } from '@/constants/channelMonitor'
import { useAutoRefresh } from '@/composables/useAutoRefresh'

const { t } = useI18n()
const appStore = useAppStore()

// ── State ──
const items = ref<UserMonitorView[]>([])
const loading = ref(false)
const refreshing = ref(false)
const failed = ref(false)
const detailFailed = ref(false)
const updatedAt = ref(0)
const { query, searchQuery, exact, matches, linkedModel } = useModelSearch()
const visible = computed(() => items.value.filter(item => !query.value || matches(item.primary_model) ||
  (!exact.value && [item.name, item.group_name || '', item.provider || ''].some(matches))))
const modelNames = computed(() => visible.value.map(item => item.primary_model).filter(name => name !== 'quota'))
const healthy = computed(() => visible.value.filter(item => item.primary_status === STATUS_OPERATIONAL).length)
const currentWindow = ref<MonitorWindow>('7d')
const detailCache = reactive<Record<number, UserMonitorDetail>>({})
const showDetail = ref(false)
const detailTarget = ref<UserMonitorView | null>(null)

let abortController: AbortController | null = null

const autoRefresh = useAutoRefresh({
  storageKey: 'channel-status-auto-refresh',
  intervals: [30, 60, 120] as const,
  defaultInterval: DEFAULT_INTERVAL_SECONDS,
  defaultEnabled: true,
  onRefresh: () => refresh(true),
  shouldPause: () => document.hidden || refreshing.value,
})
const countdown = autoRefresh.countdown

// ── Computed ──
const overallStatus = computed<OverallStatus>(() => {
  if (failed.value || !visible.value.length) return 'unknown'
  return healthy.value === visible.value.length ? 'operational' : 'degraded'
})

const detailTitle = computed(() => {
  return detailTarget.value?.name || t('channelStatus.detailTitle')
})

// ── Loaders ──
let revision = 0
async function refresh(silent = false) {
  if (refreshing.value) return
  const ctrl = new AbortController()
  abortController = ctrl
  refreshing.value = true
  if (!silent) loading.value = true
  try {
    const response = await listChannelMonitorViews({ signal: ctrl.signal })
    if (ctrl.signal.aborted) return
    items.value = response.items || []
    updatedAt.value = Date.now()
    failed.value = false
    for (const key of Object.keys(detailCache)) delete detailCache[Number(key)]
    await ensureDetailsForWindow()
  } catch {
    if (!ctrl.signal.aborted) failed.value = true
  } finally {
    if (abortController === ctrl) {
      loading.value = false
      refreshing.value = false
      autoRefresh.resetCountdown()
      abortController = null
    }
  }
}

async function ensureDetailsForWindow() {
  const current = ++revision
  detailFailed.value = false
  if (currentWindow.value === '7d') return
  await Promise.all(items.value.filter(item => !detailCache[item.id]).map(async item => {
    try {
      const detail = await fetchChannelMonitorDetail(item.id)
      if (current === revision) detailCache[item.id] = detail
    } catch {
      if (current === revision) detailFailed.value = true
    }
  }))
}

// ── Handlers ──
async function handleWindowChange(value: MonitorWindow) {
  currentWindow.value = value
  await ensureDetailsForWindow()
}

function openDetail(row: UserMonitorView) {
  detailTarget.value = row
  showDetail.value = true
}

function closeDetail() {
  showDetail.value = false
  detailTarget.value = null
}

watch(
  () => appStore.cachedPublicSettings?.channel_monitor_enabled,
  (enabled) => {
    if (enabled === false) autoRefresh.stop()
    else if (autoRefresh.enabled.value) autoRefresh.start()
  },
)

onMounted(() => {
  void refresh()
  if (appStore.cachedPublicSettings?.channel_monitor_enabled !== false) {
    autoRefresh.setEnabled(autoRefresh.enabled.value)
  }
})

onBeforeUnmount(() => {
  revision++
  abortController?.abort()
})
</script>
