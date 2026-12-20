<template>
  <AppLayout>
    <div class="workbench tide-enter">
      <UserDashboardStats
        :stats="stats.data"
        :balance="account.data ? authStore.user?.balance ?? null : null"
        :is-simple="authStore.isSimpleMode"
        :platform-quotas="quotas.data"
        :loading="account.loading || stats.loading"
        :quota-loading="quotas.loading"
        @refresh="refreshAll"
      >
        <template #actions>
          <UserDashboardQuickActions :is-simple="authStore.isSimpleMode" :key-count="stats.data?.total_api_keys" />
        </template>
        <template #feedback>
          <DashboardNotice v-if="account.failed" :message="t('dashboard.accountFailed')" @retry="account.load" />
          <DashboardNotice v-if="stats.failed" :message="t('dashboard.statsFailed')" @retry="stats.load" />
        </template>
        <template #activity>
          <UserDashboardCharts
            v-model:start-date="startDate"
            v-model:end-date="endDate"
            v-model:granularity="granularity"
            :trend="trend.data ?? []"
            :models="models.data ?? []"
            :loading="trend.loading"
            :models-loading="models.loading"
            :trend-failed="trend.failed"
            :models-failed="models.failed"
            @retry-trend="trend.load"
            @retry-models="models.load"
          >
            <UserDashboardRecentUsage
              v-model:mode="recordMode"
              :allow-errors="allowErrors"
              :data="recent.data ?? []"
              :loading="recent.loading"
              :failed="recent.failed"
              :start-date="startDate"
              :end-date="endDate"
              @retry="recent.load"
            />
          </UserDashboardCharts>
          <IncentiveSummary v-if="!authStore.isSimpleMode" />
          <DashboardNotice
            v-if="!authStore.isSimpleMode && quotas.failed"
            :message="t('dashboard.quotasFailed')"
            @retry="quotas.load"
          />
        </template>
        <template v-if="usageEquivalenceEnabled" #before-platform-breakdown>
          <UserUsageEquivalence />
        </template>
      </UserDashboardStats>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowReactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { usageAPI } from '@/api/usage'
import { getMyPlatformQuotas } from '@/api/user'
import AppLayout from '@/components/layout/AppLayout.vue'
import DashboardNotice from '@/components/user/dashboard/DashboardNotice.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import IncentiveSummary from '@/components/user/dashboard/IncentiveSummary.vue'
import UserUsageEquivalence from '@/components/user/dashboard/UserUsageEquivalence.vue'
import { formatDateLocalInput } from '@/utils/format'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const allowErrors = computed(() => appStore.cachedPublicSettings?.allow_user_view_error_requests === true)
const usageEquivalenceEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.usageEquivalence))
const today = new Date()
const startDate = ref(formatDateLocalInput(new Date(today.getFullYear(), today.getMonth(), today.getDate() - 6)))
const endDate = ref(formatDateLocalInput(today))
const granularity = ref<'day' | 'hour'>('day')
const range = computed(() => ({ start_date: startDate.value, end_date: endDate.value }))

function resource<Result>(fetchData: () => Promise<Result>) {
  let version = 0
  const state = shallowReactive({ data: null as Result | null, loading: true, failed: false, load })
  async function load() {
    const request = ++version
    state.loading = true
    state.failed = false
    try {
      const data = await fetchData()
      if (request === version) state.data = data
    } catch {
      if (request !== version) return
      state.data = null
      state.failed = true
    } finally {
      if (request === version) state.loading = false
    }
  }
  return state
}

const account = resource(async () => {
  await authStore.refreshUser()
  return true
})
const stats = resource(() => usageAPI.getDashboardStats())
const quotas = resource(async () => (await getMyPlatformQuotas()).platform_quotas ?? [])
const trend = resource(async () => (await usageAPI.getDashboardTrend({
  ...range.value, granularity: granularity.value
})).trend ?? [])
const models = resource(async () => (await usageAPI.getDashboardModels(range.value)).models ?? [])
const recordMode = ref<'usage' | 'errors'>('usage')
const recent = resource(async () => {
  const params = { ...range.value, page: 1, page_size: 5, sort_by: 'created_at', sort_order: 'desc' as const }
  const response = allowErrors.value && recordMode.value === 'errors'
    ? await usageAPI.listMyErrorRequests(params)
    : await usageAPI.query(params)
  return response.items.slice(0, 5)
})

function refreshAll() {
  void account.load()
  void stats.load()
  if (!authStore.isSimpleMode) void quotas.load()
  void trend.load()
  void models.load()
  void recent.load()
}

watch([range, granularity], trend.load)
watch(range, models.load)
watch(allowErrors, enabled => {
  if (!enabled) recordMode.value = 'usage'
})
watch([range, recordMode], recent.load)
watch(() => authStore.isSimpleMode, simple => {
  if (!simple) void quotas.load()
})
onMounted(refreshAll)
</script>

<style scoped>
.workbench {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--panel-space);
  color: var(--ink);
  overflow-wrap: anywhere;
  container-type: inline-size;
}
.workbench :deep(.dash-panel) {
  min-width: 0;
  padding: var(--panel-space);
  border-radius: var(--panel-radius);
  border: 1px solid var(--line);
  background: var(--panel);
  box-shadow: var(--panel-shadow);
}
.workbench :deep(.dash-panel:is(.overview, .trend, .distribution)) {
  background-color: var(--smoke-pane, var(--panel));
}
.workbench :deep(.dash-heading) {
  font-size: 1.0625rem;
  line-height: 1.5;
  font-weight: 650;
  color: var(--ink);
}
.workbench :deep(:is(button, a, summary, [tabindex]):focus-visible) {
  outline: 2px solid var(--focus);
  outline-offset: 3px;
}
</style>
