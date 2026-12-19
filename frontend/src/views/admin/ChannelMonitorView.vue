<template>
  <AppLayout>
    <div class="w-full min-w-0 space-y-6 pb-8">
      <header
        class="page-header mb-0 rounded-3xl bg-white p-5 shadow-sm ring-1 ring-gray-900/5 dark:bg-dark-800 dark:ring-dark-700 sm:p-6"
      >
        <h1 class="page-title flex items-center gap-2 text-xl font-black text-gray-900 dark:text-white">
          <span class="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-blue-50 text-blue-500 dark:bg-blue-900/30 dark:text-blue-400">
            <Icon name="chart" size="sm" />
          </span>
          {{ t('admin.channelMonitor.title') }}
        </h1>
        <p class="page-description mt-1.5 text-xs text-gray-500 dark:text-gray-400">
          {{
            isV1Mode
              ? t('channelMonitorV2.admin.descriptionV1')
              : t('channelMonitorV2.admin.descriptionV2')
          }}
        </p>
        <div class="mt-4 border-t border-gray-100 pt-4 dark:border-dark-700">
          <div
            class="tabs inline-flex w-full max-w-xl flex-wrap sm:w-auto"
            role="tablist"
            :aria-label="t('channelMonitorV2.admin.tabAria')"
          >
            <button
              type="button"
              role="tab"
              class="tab flex-1 sm:flex-none"
              :class="adminMonitorTab === 'v2' ? 'tab-active' : ''"
              :aria-selected="adminMonitorTab === 'v2'"
              @click="adminMonitorTab = 'v2'"
            >
              {{ t('channelMonitorV2.admin.tabV2') }}
            </button>
            <button
              type="button"
              role="tab"
              class="tab flex-1 sm:flex-none"
              :class="adminMonitorTab === 'legacy' ? 'tab-active' : ''"
              :aria-selected="adminMonitorTab === 'legacy'"
              @click="adminMonitorTab = 'legacy'"
            >
              {{ isV1Mode ? t('channelMonitorV2.admin.tabV1Active') : t('channelMonitorV2.admin.tabV1History') }}
            </button>
          </div>
        </div>
      </header>

      <MonitorSettingsPanel v-if="adminMonitorTab === 'v2'" />

      <AdminListLayout v-else :title="t('admin.channelMonitor.title')" :total="pagination.total" :failed="failed"
        :loading="loading || searching" :fields="[searchQuery.trim(), providerFilter, enabledFilter, issuesOnly || null]"
        @retry="reload" @reset="clearFilters">
      <template #tools>
        <button class="btn btn-secondary gap-1" type="button" :disabled="loading" @click="reload">
          <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': loading }" />{{ t('common.refresh') }}
        </button>
        <button class="btn btn-secondary" type="button" @click="showTemplateManager = true">{{ t('admin.channelMonitor.template.manageButton') }}</button>
        <button class="btn btn-primary gap-1" type="button" @click="openCreateDialog"><Icon name="plus" size="sm" />{{ t('admin.channelMonitor.createButton') }}</button>
      </template>
      <template #scope>
        <div class="flex flex-wrap items-center gap-3 px-4 pb-3 text-xs text-[var(--muted)]">
          <button type="button" data-testid="monitor-issues" class="btn btn-sm gap-2" :class="issuesOnly ? 'btn-primary' : 'btn-secondary'"
            :aria-pressed="issuesOnly" :disabled="loading || failed || searching" @click="issuesOnly = !issuesOnly">
            <Icon name="exclamationTriangle" size="sm" />{{ issuesOnly ? t('admin.workbench.focusIssues') : t('admin.workbench.attention', { count: issues.length }) }}
          </button>
          <label v-if="isV1Mode" class="inline-flex cursor-pointer items-center gap-2">
            <input v-model="autoRead" type="checkbox" data-testid="auto-read" />{{ t('admin.workbench.autoRead') }}
          </label>
          <span v-if="autoRead">{{ t('admin.workbench.readOnly') }}</span>
          <span v-if="updatedAt" :key="updatedAt" class="tide-enter tide-number ms-auto inline-flex items-center gap-2">
            <span aria-hidden="true" class="size-2 rounded-full" :class="failed ? 'bg-amber-500' : 'bg-teal-500'" />{{ t('admin.workbench.synced', { time: updatedAt }) }}
          </span>
        </div>
      </template>
      <template #filters>
        <MonitorFiltersBar
          v-model:search="searchQuery"
          v-model:provider="providerFilter"
          v-model:enabled="enabledFilter"
          :loading="loading"
          @reload="applyFilters"
          @search-input="handleSearch"
        />
      </template>

      <template #table>
        <div class="contents" :inert="failed || searching || loading || changing">
        <DataTable :columns="columns" :data="issuesOnly ? issues : monitors" :loading="loading && !monitors.length">
          <template #cell-name="{ row, value }">
            <div class="flex items-center gap-1.5">
              <span class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
              <HelpTooltip v-if="row.api_key_decrypt_failed" :content="t('admin.channelMonitor.apiKeyDecryptFailed')">
                <Icon name="exclamationTriangle" size="sm" class="text-red-500" />
              </HelpTooltip>
            </div>
          </template>

          <template #cell-provider="{ row }">
            <span class="inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium" :class="providerBadgeClass(row.provider)">
              {{ providerLabel(row.provider) }}
            </span>
            <!-- 三种检测模式并列展示，quota 系配额数据源与纯探活一眼可分 -->
            <span class="ml-1 inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium" :class="checkModeBadgeClass(row.check_mode)">
              {{ checkModeLabel(row.check_mode) }}
            </span>
          </template>

          <template #cell-primary_model="{ row }">
            <MonitorPrimaryModelCell :row="row" />
            <RouterLink v-if="row.primary_model && row.check_mode !== 'quota'" class="mt-1 inline-flex text-xs font-medium text-[var(--link)] hover:underline"
              :to="{ path: '/admin/usage', query: { tab: 'errors', model: row.primary_model } }">{{ t('admin.workbench.inspect') }}</RouterLink>
          </template>

          <template #cell-availability_7d="{ row }">
            <span class="text-sm text-gray-900 dark:text-gray-100">{{ formatAvailability(row) }}</span>
          </template>

          <template #cell-latency="{ row }">
            <span class="text-sm text-gray-900 dark:text-gray-100">{{ formatLatency(row.primary_latency_ms) }}</span>
          </template>

          <template #cell-enabled="{ row }">
            <Toggle :modelValue="row.enabled" :aria-label="`${row.name} · ${t('admin.channelMonitor.columns.enabled')}`" @update:modelValue="ask(row, 'toggle')" />
          </template>

          <template #cell-actions="{ row }">
            <MonitorActionsCell
              :row="row"
              :running="runningId === row.id"
              :duplicating="duplicatingIds.has(row.id)"
              :can-run="isV1Mode" :run-blocked="runningId !== null"
              @run="ask($event, 'run')"
              @duplicate="handleDuplicate"
              @edit="openEditDialog"
              @delete="handleDelete"
            />
          </template>

          <template #empty>
            <EmptyState v-if="issuesOnly || searchQuery || providerFilter || enabledFilter" :title="t('admin.workbench.noResults')"
              :action-text="t('admin.workbench.reset')" @action="clearFilters" />
            <EmptyState v-else
              :title="t('admin.channelMonitor.noMonitorsYet')"
              :description="t('admin.channelMonitor.createFirstMonitor')"
              :action-text="t('admin.channelMonitor.createButton')"
              @action="openCreateDialog"
            />
          </template>
        </DataTable>
        </div>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="onPageChange"
          @update:pageSize="onPageSizeChange"
        />
      </template>
      </AdminListLayout>
    </div>

    <MonitorFormDialog
      :show="showDialog"
      :monitor="editing"
      @close="closeDialog"
      @saved="reload"
    />

    <MonitorTemplateManagerDialog
      :show="showTemplateManager"
      @close="showTemplateManager = false"
      @updated="reload"
    />

    <MonitorRunResultDialog
      :show="showRunResult"
      :results="runResults"
      @close="showRunResult = false"
    />

    <ConfirmDialog :show="!!pending" :title="pendingLabel" :confirm-text="pendingLabel" :busy="changing" :danger="true"
      :message="t(pending?.action === 'run' ? 'admin.workbench.probeCheck' : 'admin.workbench.toggleCheck', { name: `#${pending?.row.id} · ${pending?.row.name}` })"
      @confirm="confirmChange" @cancel="pending = null" />
    <ConfirmDialog
      :busy="changing"
      :show="showDeleteDialog"
      :title="t('common.delete')"
      :message="deleteConfirmMessage"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="confirmDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { adminAPI } from '@/api/admin'
import type {
  ChannelMonitor,
  CheckResult,
  ListParams,
  Provider,
} from '@/api/admin/channelMonitor'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import AdminListLayout from '@/components/admin/AdminListLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import Icon from '@/components/icons/Icon.vue'
import Toggle from '@/components/common/Toggle.vue'
import MonitorFiltersBar from '@/components/admin/monitor/MonitorFiltersBar.vue'
import MonitorFormDialog from '@/components/admin/monitor/MonitorFormDialog.vue'
import MonitorTemplateManagerDialog from '@/components/admin/monitor/MonitorTemplateManagerDialog.vue'
import MonitorRunResultDialog from '@/components/admin/monitor/MonitorRunResultDialog.vue'
import MonitorPrimaryModelCell from '@/components/admin/monitor/MonitorPrimaryModelCell.vue'
import MonitorActionsCell from '@/components/admin/monitor/MonitorActionsCell.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import MonitorSettingsPanel from '@/features/channel-monitor-v2/MonitorSettingsPanel.vue'
import { isChannelMonitorV1Mode } from '@/utils/featureFlags'

const { t } = useI18n()
const appStore = useAppStore()
const isV1Mode = computed(() => isChannelMonitorV1Mode())
const adminMonitorTab = ref<'v2' | 'legacy'>(isChannelMonitorV1Mode() ? 'legacy' : 'v2')
const {
  providerLabel,
  providerBadgeClass,
  checkModeLabel,
  checkModeBadgeClass,
  formatLatency,
  formatAvailability,
} = useChannelMonitorFormat()

const monitors = ref<ChannelMonitor[]>([])
const loading = ref(false)
const searching = ref(false)
const failed = ref(false)
const autoRead = ref(false)
const updatedAt = ref('')
const issuesOnly = ref(false)
const issues = computed(() => monitors.value.filter(row => row.api_key_decrypt_failed || (row.enabled &&
  ([row.primary_status, ...(row.extra_models_status ?? []).map(item => item.status)].some(status => status && status !== 'operational')))))
const changing = ref(false)
const pending = ref<{ row: ChannelMonitor; action: 'run' | 'toggle' } | null>(null)
const pendingLabel = computed(() => pending.value?.action === 'run' ? t('admin.channelMonitor.runNow') : t(pending.value?.row.enabled ? 'admin.workbench.stopChecks' : 'admin.workbench.startChecks'))
const runningId = ref<number | null>(null)
const searchQuery = ref('')
const providerFilter = ref<Provider | ''>('')
const enabledFilter = ref<'' | 'true' | 'false'>('')
const pagination = reactive({ page: 1, page_size: getPersistedPageSize(), total: 0 })

const showDialog = ref(false)
const showTemplateManager = ref(false)
const editing = ref<ChannelMonitor | null>(null)
const showDeleteDialog = ref(false)
const deleting = ref<ChannelMonitor | null>(null)
const showRunResult = ref(false)
const runResults = ref<CheckResult[]>([])
const duplicatingIds = reactive(new Set<number>())

let abortController: AbortController | null = null
let searchTimeout: ReturnType<typeof setTimeout> | null = null

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.channelMonitor.columns.name'), sortable: false },
  { key: 'provider', label: t('admin.channelMonitor.columns.provider'), sortable: false },
  { key: 'primary_model', label: t('admin.channelMonitor.columns.primaryModel'), sortable: false },
  { key: 'availability_7d', label: t('admin.channelMonitor.columns.availability7d'), sortable: false },
  { key: 'latency', label: t('admin.channelMonitor.columns.latency'), sortable: false },
  { key: 'enabled', label: t('admin.channelMonitor.columns.enabled'), sortable: false },
  { key: 'actions', label: t('admin.channelMonitor.columns.actions'), sortable: false },
])

const deleteConfirmMessage = computed(() => {
  const name = `#${deleting.value?.id} · ${deleting.value?.name}`
  return t('admin.channelMonitor.deleteConfirm', { name })
})

async function reload() {
  if (searchTimeout) clearTimeout(searchTimeout)
  searching.value = false
  if (abortController) abortController.abort()
  const ctrl = new AbortController()
  abortController = ctrl
  loading.value = true
  try {
    const params: ListParams = {
      page: pagination.page,
      page_size: pagination.page_size,
    }
    if (providerFilter.value) params.provider = providerFilter.value
    if (enabledFilter.value === 'true') params.enabled = true
    if (enabledFilter.value === 'false') params.enabled = false
    if (searchQuery.value.trim()) params.search = searchQuery.value.trim()

    const res = await adminAPI.channelMonitor.list(params, { signal: ctrl.signal })
    if (ctrl.signal.aborted || abortController !== ctrl) return
    failed.value = false
    updatedAt.value = new Date().toLocaleTimeString()
    monitors.value = res.items || []
    pagination.total = res.total
  } catch (err: unknown) {
    if (ctrl.signal.aborted || abortController !== ctrl) return
    failed.value = true
    autoRead.value = false
    appStore.showError(extractApiErrorMessage(err, t('admin.channelMonitor.loadError')))
  } finally {
    if (abortController === ctrl) {
      loading.value = false
      abortController = null
    }
  }
}

function clearFilters() {
  providerFilter.value = ''
  searchQuery.value = ''
  enabledFilter.value = ''
  applyFilters()
}
function applyFilters() {
  issuesOnly.value = false
  pagination.page = 1
  void reload()
}
function handleSearch() {
  abortController?.abort()
  searching.value = true
  if (searchTimeout) clearTimeout(searchTimeout)
  searchTimeout = setTimeout(applyFilters, 300)
}

function onPageChange(page: number) {
  pagination.page = page
  reload()
}

function onPageSizeChange(size: number) {
  pagination.page_size = size
  pagination.page = 1
  reload()
}

function openCreateDialog() {
  editing.value = null
  showDialog.value = true
}

function openEditDialog(row: ChannelMonitor) {
  editing.value = row
  showDialog.value = true
}

function closeDialog() {
  showDialog.value = false
  editing.value = null
}

function ask(row: ChannelMonitor, action: 'run' | 'toggle') {
  if (changing.value || loading.value || failed.value || searching.value || pending.value) return
  if (action === 'run' && (!isV1Mode.value || runningId.value !== null)) return
  if (action === 'run' && row.check_mode === 'quota') return void handleRunNow(row)
  pending.value = { row, action }
}
async function confirmChange() {
  if (!pending.value || changing.value) return
  const { row, action } = pending.value
  changing.value = true
  try {
    if (action === 'run') await handleRunNow(row)
    else {
      await adminAPI.channelMonitor.update(row.id, { enabled: !row.enabled })
      if (enabledFilter.value && monitors.value.length === 1 && pagination.page > 1) pagination.page--
      await reload()
    }
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
    await reload()
  } finally {
    pending.value = null
    changing.value = false
  }
}

async function handleRunNow(row: ChannelMonitor) {
  if (!isV1Mode.value) {
    appStore.showError(t('admin.channelMonitor.runFailed'))
    return
  }
  if (runningId.value != null) return
  runningId.value = row.id
  try {
    const res = await adminAPI.channelMonitor.runNow(row.id)
    runResults.value = res.results || []
    showRunResult.value = true
    appStore.showSuccess(t('admin.channelMonitor.runSuccess'))
    // Refresh row to get latest status from backend
    void reload()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('admin.channelMonitor.runFailed')))
  } finally {
    runningId.value = null
  }
}

async function handleDuplicate(row: ChannelMonitor) {
  if (row.api_key_decrypt_failed) {
    appStore.showError(t('admin.channelMonitor.duplicateKeyUnavailable'))
    return
  }
  if (duplicatingIds.has(row.id)) return

  duplicatingIds.add(row.id)
  try {
    const duplicate = await adminAPI.channelMonitor.duplicate(row.id)
    appStore.showSuccess(t('admin.channelMonitor.duplicateSuccess', { name: duplicate.name }))
    await reload()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('admin.channelMonitor.duplicateFailed')))
  } finally {
    duplicatingIds.delete(row.id)
  }
}

function handleDelete(row: ChannelMonitor) {
  deleting.value = row
  showDeleteDialog.value = true
}

async function confirmDelete() {
  if (!deleting.value || changing.value) return
  changing.value = true
  try {
    await adminAPI.channelMonitor.del(deleting.value.id)
    appStore.showSuccess(t('admin.channelMonitor.deleteSuccess'))
    showDeleteDialog.value = false
    deleting.value = null
    if (monitors.value.length === 1 && pagination.page > 1) pagination.page--
    await reload()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  } finally {
    changing.value = false
  }
}

watch(autoRead, (enabled, _, cleanup) => {
  if (!enabled) return
  const timer = window.setInterval(() => {
    if (document.hidden || !isV1Mode.value || adminMonitorTab.value !== 'legacy' || loading.value || searching.value || changing.value ||
      runningId.value !== null || duplicatingIds.size || pending.value || showDeleteDialog.value || showRunResult.value ||
      showDialog.value || showTemplateManager.value || document.querySelector('.row-actions button:focus')) return
    void reload()
  }, 30000)
  cleanup(() => window.clearInterval(timer))
})
watch(adminMonitorTab, (tab) => {
  if (tab === 'legacy') void reload()
  else {
    autoRead.value = false
    abortController?.abort()
    if (searchTimeout) clearTimeout(searchTimeout)
  }
})
onMounted(() => {
  if (adminMonitorTab.value === 'legacy') void reload()
})
onUnmounted(() => {
  if (searchTimeout) clearTimeout(searchTimeout)
  abortController?.abort()
})
</script>
