<template>
  <AppLayout>
    <div class="overview tide-enter">
      <div v-if="loading" class="flex items-center justify-center gap-2 py-12" role="status">
        <LoadingSpinner />{{ t('common.loading') }}
      </div>
      <div v-else-if="!stats" class="card flex flex-wrap items-center justify-center gap-3 p-6" role="alert">
        {{ t(snapshotFailed ? 'admin.dashboard.failedToLoad' : 'admin.dashboard.noDataAvailable') }}
        <button type="button" class="btn btn-secondary" @click="loadDashboardStats">{{ t('common.tryAgain') }}</button>
      </div>
      <template v-else>
        <div class="summary-grid">
          <TodaySpendCard
            :actual-cost="stats.today_actual_cost"
            :account-cost="stats.today_account_cost"
            :stale="stats.stats_stale"
          />
          <section class="card shortcuts">
            <h2 class="tide-kicker">{{ t('admin.dashboard.quickActions') }}</h2>
            <button type="button" :class="{ attention: stats.error_accounts > 0 }"
              data-test="account-review" @click="openAccounts">
              <Icon name="server" size="sm" />
              <span>{{ t(stats.error_accounts > 0 ? 'admin.workbench.review' : 'admin.dashboard.manageAccounts') }}</span>
              <strong v-if="stats.error_accounts > 0" class="tide-number">{{ stats.error_accounts }}</strong>
              <Icon name="chevronRight" size="sm" />
            </button>
            <button type="button" @click="router.push({ path: '/admin/usage', query: { tab: 'errors' } })">
              <Icon name="exclamationTriangle" size="sm" /><span>{{ t('usage.tabs.errors') }}</span>
              <Icon name="chevronRight" size="sm" />
            </button>
            <button type="button" @click="router.push('/admin/users')">
              <Icon name="users" size="sm" /><span>{{ t('admin.dashboard.manageUsers') }}</span>
              <Icon name="chevronRight" size="sm" />
            </button>
            <button type="button" @click="router.push('/admin/groups')">
              <Icon name="grid" size="sm" />
              <span>{{ t('admin.dashboard.groupPricing') }}<small>{{ t('admin.dashboard.groupPricingDesc') }}</small></span>
              <Icon name="chevronRight" size="sm" />
            </button>
            <button v-if="canUseBatchImage" type="button" @click="router.push('/batch-image')">
              <Icon name="sparkles" size="sm" />
              <span>{{ t('admin.dashboard.batchImage') }}<small>{{ t('admin.dashboard.batchImageDesc') }}</small></span>
              <Icon name="chevronRight" size="sm" />
            </button>
          </section>
        </div>
        <section class="card readings tide-number">
          <h2 class="tide-kicker">{{ t('admin.workbench.traffic') }}</h2>
          <dl>
            <div>
              <dt>{{ t('admin.dashboard.todayRequests') }}</dt>
              <dd>{{ formatNumber(stats.today_requests) }}</dd>
              <dd>{{ t('common.total') }} · {{ formatNumber(stats.total_requests) }}</dd>
            </div>
            <div>
              <dt>{{ t('admin.dashboard.todayTokens') }}</dt>
              <dd>{{ formatTokens(stats.today_tokens) }}</dd>
              <dd>{{ t('admin.dashboard.totalTokens') }} · {{ formatTokens(stats.total_tokens) }}</dd>
            </div>
            <div>
              <dt>{{ t('admin.dashboard.performance') }}</dt>
              <dd>{{ formatTokens(stats.rpm) }} <small>RPM</small></dd>
              <dd>{{ formatTokens(stats.tpm) }} TPM</dd>
            </div>
            <div>
              <dt>{{ t('admin.dashboard.avgResponse') }}</dt>
              <dd>{{ formatDuration(stats.average_duration_ms) }}</dd>
              <dd>{{ formatNumber(stats.active_users) }} {{ t('admin.dashboard.activeUsers') }}</dd>
            </div>
          </dl>
          <h2 class="tide-kicker">{{ t('admin.workbench.resources') }}</h2>
          <dl>
            <div>
              <dt>{{ t('admin.dashboard.accounts') }}</dt>
              <dd>{{ formatNumber(stats.total_accounts) }}</dd>
              <dd>{{ stats.normal_accounts }} {{ t('common.active') }}
                <span v-if="stats.error_accounts > 0" class="text-red-700 dark:text-red-300"> · {{ stats.error_accounts }} {{ t('common.error') }}</span>
              </dd>
            </div>
            <div>
              <dt>{{ t('admin.dashboard.apiKeys') }}</dt>
              <dd>{{ formatNumber(stats.total_api_keys) }}</dd>
              <dd>{{ stats.active_api_keys }} {{ t('common.active') }}</dd>
            </div>
            <div>
              <dt>{{ t('admin.dashboard.totalUsers') }}</dt>
              <dd>{{ formatNumber(stats.total_users) }}</dd>
              <dd>{{ t('admin.dashboard.newUsersToday') }} · +{{ stats.today_new_users }}</dd>
            </div>
            <div class="lifetime">
              <dt>{{ t('admin.dashboard.totalCost') }}</dt>
              <dd>{{ t('admin.dashboard.actual') }} <b>{{ formatCost(stats.total_actual_cost) }}</b></dd>
              <dd>{{ t('admin.dashboard.accountCost') }} <b>{{ formatCost(stats.total_account_cost) }}</b></dd>
              <dd>{{ t('admin.dashboard.standard') }} <b>{{ formatCost(stats.total_cost) }}</b></dd>
            </div>
          </dl>
        </section>
        <section class="space-y-3">
          <div class="card flex flex-wrap items-center gap-3 p-3">
            <h2 class="tide-kicker mr-auto">{{ t('admin.workbench.trend') }}</h2>
            <div class="flex min-w-0 flex-wrap items-center gap-2 text-sm">
              <span>{{ t('admin.dashboard.timeRange') }}</span>
              <DateRangePicker v-model:start-date="startDate" v-model:end-date="endDate" @change="onDateRangeChange" />
            </div>
            <div class="flex flex-wrap items-center gap-2 text-sm">
              <span>{{ t('admin.dashboard.granularity') }}</span>
              <Select v-model="granularity" class="w-28" :aria-label="t('admin.dashboard.granularity')"
                :options="granularityOptions" @change="loadChartData" />
            </div>
            <button type="button" @click="loadDashboardStats" :disabled="chartsLoading" class="btn btn-secondary">
              <Icon name="refresh" size="sm" class="mr-1" :class="{ 'animate-spin': chartsLoading }" />{{ t('common.refresh') }}
            </button>
          </div>
          <p v-if="snapshotFailed" role="alert" class="text-sm text-red-700 dark:text-red-300">
            {{ t('admin.dashboard.failedToLoad') }}
          </p>
          <!-- Charts Grid -->
          <div class="grid min-w-0 grid-cols-1 gap-3 xl:grid-cols-2">
            <ModelDistributionChart
              :model-stats="modelStats"
              :enable-ranking-view="true"
              :ranking-items="rankingItems"
              :ranking-total-actual-cost="rankingTotalActualCost"
              :ranking-total-requests="rankingTotalRequests"
              :ranking-total-tokens="rankingTotalTokens"
              :loading="chartsLoading"
              :ranking-loading="rankingLoading"
              :ranking-error="rankingError"
              :start-date="startDate"
              :end-date="endDate"
              @ranking-click="goToUserUsage"
            />
            <TokenUsageTrend :trend-data="trendData" :loading="chartsLoading" />
          </div>

          <!-- User Usage Trend (Full Width) -->
          <div class="card p-4">
            <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.dashboard.recentUsage') }} (Top 12)</h3>
              <div class="flex flex-wrap gap-1" role="group" :aria-label="t('admin.dashboard.recentUsage')">
                <button v-for="metric in (['tokens', 'actual_cost'] as const)" :key="metric" type="button"
                  class="min-h-9 rounded-lg px-3 py-1 text-sm" :class="userTrendMetric === metric ? 'bg-primary-600 text-white' : 'text-gray-600 dark:text-gray-300'"
                  :aria-pressed="userTrendMetric === metric" @click="setUserTrendMetric(metric)">
                  {{ t(metric === 'tokens' ? 'admin.dashboard.tokens' : 'admin.dashboard.actualSpending') }}
                </button>
              </div>
            </div>
            <div class="h-64">
              <div v-if="userTrendLoading" class="flex h-full items-center justify-center">
                <LoadingSpinner size="md" />
              </div>
              <div v-else-if="trendFailed" class="flex h-full flex-wrap items-center justify-center gap-2" role="alert">
                {{ t('admin.dashboard.failedToLoad') }}
                <button class="btn btn-secondary" type="button" @click="loadUsersTrend">{{ t('common.tryAgain') }}</button>
              </div>
              <Line v-else-if="userTrendChartData" :data="userTrendChartData" :options="lineOptions" />
              <div
                v-else
                class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400"
              >
                {{ t('admin.dashboard.noDataAvailable') }}
              </div>
            </div>
          </div>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
import { adminAPI } from '@/api/admin'
import type {
  DashboardStats,
  TrendDataPoint,
  ModelStat,
  UserUsageTrendPoint,
  UserSpendingRankingItem
} from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import TodaySpendCard from '@/components/admin/dashboard/TodaySpendCard.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'

import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
} from 'chart.js'
import { Line } from 'vue-chartjs'

// Register Chart.js components
ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
)

const appStore = useAppStore()
const router = useRouter()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const stats = ref<DashboardStats | null>(null)
const snapshotFailed = ref(false)
const trendFailed = ref(false)
function openAccounts() {
  void router.push(stats.value && stats.value.error_accounts > 0
    ? { path: '/admin/accounts', query: { review: 'errors' } }
    : '/admin/accounts')
}
const loading = ref(false)
const chartsLoading = ref(false)
const userTrendLoading = ref(false)
const rankingLoading = ref(false)
const rankingError = ref(false)

// Chart data
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const userTrend = ref<UserUsageTrendPoint[]>([])
const userTrendMetric = ref<'tokens' | 'actual_cost'>('tokens')
const rankingItems = ref<UserSpendingRankingItem[]>([])
const rankingTotalActualCost = ref(0)
const rankingTotalRequests = ref(0)
const rankingTotalTokens = ref(0)
let chartLoadSeq = 0
let usersTrendLoadSeq = 0
let rankingLoadSeq = 0
const rankingLimit = 12

// Helper function to format date in local timezone
const formatLocalDate = (date: Date): string => {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

const getLast24HoursRangeDates = (): { start: string; end: string } => {
  const end = new Date()
  const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
  return {
    start: formatLocalDate(start),
    end: formatLocalDate(end)
  }
}

// Date range
const granularity = ref<'day' | 'hour'>('hour')
const defaultRange = getLast24HoursRangeDates()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)

// Granularity options for Select component
const granularityOptions = computed(() => [
  { value: 'day', label: t('admin.dashboard.day') },
  { value: 'hour', label: t('admin.dashboard.hour') }
])

// Dark mode detection
const isDarkMode = computed(() => {
  return document.documentElement.classList.contains('dark')
})

// Chart colors
const chartColors = computed(() => ({
  text: isDarkMode.value ? '#e5e7eb' : '#374151',
  grid: isDarkMode.value ? '#374151' : '#e5e7eb'
}))

// Line chart options (for user trend chart)
const lineOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      position: 'top' as const,
      labels: {
        color: chartColors.value.text,
        usePointStyle: true,
        pointStyle: 'circle',
        padding: 15,
        font: {
          size: 11
        }
      }
    },
    tooltip: {
      itemSort: (a: any, b: any) => {
        const aValue = typeof a?.raw === 'number' ? a.raw : Number(a?.parsed?.y ?? 0)
        const bValue = typeof b?.raw === 'number' ? b.raw : Number(b?.parsed?.y ?? 0)
        return bValue - aValue
      },
      callbacks: {
        label: (context: any) => {
          return `${context.dataset.label}: ${formatUserTrendValue(Number(context.raw))}`
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 10
        }
      }
    },
    y: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 10
        },
        callback: (value: string | number) => formatUserTrendValue(Number(value))
      }
    }
  }
}))

// User trend chart data
const userTrendChartData = computed(() => {
  if (!userTrend.value?.length) return null

  const getDisplayName = (point: UserUsageTrendPoint): string => {
    const username = point.username?.trim()
    if (username) {
      return username
    }

    const email = point.email?.trim()
    if (email) {
      return email
    }

    return t('admin.redeem.userPrefix', { id: point.user_id })
  }

  // Group by user_id to avoid merging different users with the same display name
  const userGroups = new Map<number, { name: string; data: Map<string, number> }>()
  const allDates = new Set<string>()

  userTrend.value.forEach((point) => {
    allDates.add(point.date)
    const key = point.user_id
    if (!userGroups.has(key)) {
      userGroups.set(key, { name: getDisplayName(point), data: new Map() })
    }
    userGroups.get(key)!.data.set(point.date, userTrendMetric.value === 'tokens' ? point.tokens : point.actual_cost)
  })

  const sortedDates = Array.from(allDates).sort()
  const colors = [
    '#3b82f6',
    '#10b981',
    '#f59e0b',
    '#ef4444',
    '#8b5cf6',
    '#ec4899',
    '#14b8a6',
    '#f97316',
    '#6366f1',
    '#84cc16',
    '#06b6d4',
    '#a855f7'
  ]

  const datasets = Array.from(userGroups.values()).map((group, idx) => ({
    label: group.name,
    data: sortedDates.map((date) => group.data.get(date) || 0),
    borderColor: colors[idx % colors.length],
    backgroundColor: `${colors[idx % colors.length]}20`,
    fill: false,
    tension: 0.3
  }))

  return {
    labels: sortedDates,
    datasets
  }
})

// Format helpers
const formatUserTrendValue = (value: number): string =>
  userTrendMetric.value === 'tokens' ? formatTokens(value) : formatCost(value)

const formatTokens = (value: number | undefined): string => {
  if (value === undefined || value === null) return '0'
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatNumber = (value: number | null | undefined): string => {
  return toFiniteNumber(value).toLocaleString()
}

const currency = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 4 })
const formatCost = (value: number | null | undefined) =>
  typeof value === 'number' && Number.isFinite(value) ? currency.format(value) : '—'

const formatDuration = (ms: number): string => {
  if (ms >= 1000) {
    return `${(ms / 1000).toFixed(2)}s`
  }
  return `${Math.round(ms)}ms`
}

const goToUserUsage = (item: UserSpendingRankingItem) => {
  void router.push({
    path: '/admin/usage',
    query: {
      user_id: String(item.user_id),
      start_date: startDate.value,
      end_date: endDate.value
    }
  })
}

// Date range change handler
const onDateRangeChange = (range: {
  startDate: string
  endDate: string
  preset: string | null
}) => {
  // Auto-select granularity based on date range
  const start = new Date(range.startDate)
  const end = new Date(range.endDate)
  const daysDiff = Math.ceil((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))

  // If range is 1 day, use hourly granularity
  if (daysDiff <= 1) {
    granularity.value = 'hour'
  } else {
    granularity.value = 'day'
  }

  loadChartData()
}

// Load data
const loadDashboardSnapshot = async (includeStats: boolean) => {
  const currentSeq = ++chartLoadSeq
  if (includeStats && !stats.value) {
    loading.value = true
  }
  chartsLoading.value = true
  snapshotFailed.value = false
  try {
    const response = await adminAPI.dashboard.getSnapshotV2({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      include_stats: includeStats,
      include_trend: true,
      include_model_stats: true,
      include_group_stats: false,
      include_users_trend: false
    })
    if (currentSeq !== chartLoadSeq) return
    if (includeStats && response.stats) {
      stats.value = response.stats
    }
    trendData.value = response.trend || []
    modelStats.value = response.models || []
  } catch (error) {
    if (currentSeq !== chartLoadSeq) return
    snapshotFailed.value = true
    trendData.value = []
    modelStats.value = []
    appStore.showError(t('admin.dashboard.failedToLoad'))
    console.error('Error loading dashboard snapshot:', error)
  } finally {
    if (currentSeq === chartLoadSeq) {
      loading.value = false
      chartsLoading.value = false
    }
  }
}

const setUserTrendMetric = (metric: 'tokens' | 'actual_cost') => {
  if (userTrendMetric.value === metric) return
  userTrendMetric.value = metric
  userTrend.value = []
  loadUsersTrend()
}

const loadUsersTrend = async () => {
  const currentSeq = ++usersTrendLoadSeq
  userTrendLoading.value = true
  trendFailed.value = false
  try {
    const response = await adminAPI.dashboard.getUserUsageTrend({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      limit: 12,
      metric: userTrendMetric.value
    })
    if (currentSeq !== usersTrendLoadSeq) return
    userTrend.value = response.trend || []
  } catch (error) {
    if (currentSeq !== usersTrendLoadSeq) return
    trendFailed.value = true
    console.error('Error loading users trend:', error)
    userTrend.value = []
  } finally {
    if (currentSeq === usersTrendLoadSeq) {
      userTrendLoading.value = false
    }
  }
}

const loadUserSpendingRanking = async () => {
  const currentSeq = ++rankingLoadSeq
  rankingLoading.value = true
  rankingError.value = false
  try {
    const response = await adminAPI.dashboard.getUserSpendingRanking({
      start_date: startDate.value,
      end_date: endDate.value,
      limit: rankingLimit
    })
    if (currentSeq !== rankingLoadSeq) return
    rankingItems.value = response.ranking || []
    rankingTotalActualCost.value = response.total_actual_cost || 0
    rankingTotalRequests.value = response.total_requests || 0
    rankingTotalTokens.value = response.total_tokens || 0
  } catch (error) {
    if (currentSeq !== rankingLoadSeq) return
    console.error('Error loading user spending ranking:', error)
    rankingItems.value = []
    rankingTotalActualCost.value = 0
    rankingTotalRequests.value = 0
    rankingTotalTokens.value = 0
    rankingError.value = true
  } finally {
    if (currentSeq === rankingLoadSeq) {
      rankingLoading.value = false
    }
  }
}

const loadDashboardStats = async () => {
  await Promise.all([
    loadDashboardSnapshot(true),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

const loadChartData = async () => {
  await Promise.all([
    loadDashboardSnapshot(false),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

onMounted(() => {
  void refreshBatchImageAccess()
  loadDashboardStats()
})
</script>

<style scoped>
.overview, .summary-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: .875rem; color: var(--ink); }
.overview :is(section, .card) { min-width: 0; }
.shortcuts { padding: .875rem; display: grid; gap: .25rem; align-content: start; }
.shortcuts h2 { margin: 0 .5rem .25rem; }
.shortcuts button {
  display: flex;
  align-items: center;
  gap: .625rem;
  text-align: left;
  font-size: .875rem;
  font-weight: 600;
  color: var(--link);
  padding: .5rem;
  border-radius: var(--control-radius);
  min-height: 2.5rem;
}
.shortcuts button span { flex: 1; }
.shortcuts small { display: block; font-weight: 400; color: var(--muted); }
.shortcuts .attention { color: #ae351e; background: #fff1e9; }
:global(html.dark) .shortcuts .attention { color: #ffc4aa; background: #462c2b; }
.shortcuts button:hover { box-shadow: inset 0 0 0 1px currentColor; }
.overview button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.readings { overflow: hidden; }
.readings h2 { padding: .5rem 1rem; background: var(--well); }
.readings dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1px; background: var(--line); }
.readings dl > div { padding: .75rem 1rem; background: var(--panel); overflow-wrap: anywhere; }
.readings dt, .readings dd, .readings small { color: var(--muted); font-size: .8rem; }
.readings div:not(.lifetime) dt + dd { color: var(--ink); font-size: 1.375rem; font-weight: 650; line-height: 1.6; }
.lifetime dd { display: flex; flex-wrap: wrap; gap: 0 .5rem; justify-content: space-between; }
.lifetime b { color: var(--ink); font-weight: 600; }
@media (min-width: 800px) {
  .readings dl { grid-template-columns: repeat(3, minmax(0, 1fr)) minmax(12rem, 1.2fr); }
}
@media (min-width: 1200px) {
  .summary-grid { grid-template-columns: minmax(0, 2fr) minmax(17rem, 1fr); }
}
</style>
