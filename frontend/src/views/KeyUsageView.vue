<template>
  <div class="usage">
    <SmokeBackdrop />
    <PublicMasthead :site-name="siteName" :site-logo="siteLogo" :doc-url="docUrl">
      <RouterLink to="/wiki">{{ t('nav.wiki') }}</RouterLink>
      <template #account><SmokeToggle compact /></template>
    </PublicMasthead>
    <main class="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 lg:py-10">
      <section class="panel tide-enter lookup">
        <div class="banner">
          <TideArtwork />
          <div class="relative">
            <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">{{ t('keyUsage.title') }}</h1>
            <p class="mt-2 text-sm leading-relaxed">{{ t('keyUsage.subtitle') }}</p>
          </div>
        </div>
        <form class="entry" autocomplete="off" @submit.prevent="queryKey()">
          <div class="mb-2 flex min-h-10 items-center justify-between gap-3 text-sm">
            <label for="usage-key" class="font-semibold">API Key</label>
            <button v-if="apiKey" type="button" class="link" @click="clearKey">{{ t('keyUsage.clearKey') }}</button>
          </div>
          <div class="flex flex-col gap-3 sm:flex-row">
            <div class="relative min-w-0 flex-1">
              <input
                id="usage-key" ref="keyInput" v-model="apiKey" :type="keyVisible ? 'text' : 'password'"
                :placeholder="t('keyUsage.placeholder')" :aria-invalid="errorKey === 'invalidKey' || errorKey === 'enterApiKey'"
                aria-describedby="usage-note usage-error" autocomplete="off" autocapitalize="none" :spellcheck="false"
                class="w-full pr-12" @keydown.enter.prevent="queryKey()" @keydown.esc="keyVisible = false"
              />
              <button type="button" class="toggle" :aria-label="t(keyVisible ? 'keyUsage.conceal' : 'keyUsage.reveal')" @click="keyVisible = !keyVisible">
                <Icon :name="keyVisible ? 'eyeOff' : 'eye'" size="md" />
              </button>
            </div>
            <button type="submit" :disabled="isQuerying" class="submit">
              <Icon name="search" size="md" />
              {{ isQuerying ? t('keyUsage.querying') : errorKey && apiKey ? t('home.retry') : t('keyUsage.query') }}
            </button>
          </div>
          <p id="usage-note" class="muted mt-3 text-sm">{{ t('keyUsage.privacyNote') }}</p>
          <p id="usage-error" role="alert" class="text-sm font-medium text-rose-700 dark:text-rose-300">
            <span v-if="errorKey" class="mt-3 block">{{ t(`keyUsage.${errorKey}`) }}</span>
          </p>
        </form>
      </section>

      <p role="status" class="sr-only">{{ isQuerying ? t('keyUsage.querying') : resultData ? t('keyUsage.querySuccess') : '' }}</p>
      <div v-if="isQuerying && !resultData" class="panel mt-5 p-8 text-center" aria-hidden="true">{{ t('keyUsage.querying') }}</div>
      <div v-if="resultData" class="results tide-number" :aria-busy="isQuerying">
        <section class="panel overview">
          <div v-if="statusInfo" class="flex flex-wrap items-center justify-between gap-2">
            <h2>{{ statusInfo.label }}</h2>
            <span class="inline-flex items-center gap-2 text-sm font-medium">
              <span class="h-2 w-2 rounded-full" :class="statusInfo.isActive ? 'bg-emerald-500' : 'bg-rose-500'"></span>
              {{ statusInfo.statusText }}
            </span>
          </div>
          <div v-if="limits.length" class="meters">
            <div v-for="(limit, index) in limits" :key="limit.title" class="meter">
              <h3 class="muted text-sm">{{ limit.title }}</h3>
              <strong class="my-1 block text-xl font-semibold">{{ limit.amount }}</strong>
              <template v-if="!limit.isBalance">
                <progress :aria-label="limit.title" :value="limit.pct" max="100" />
                <div class="muted mt-2 flex flex-wrap justify-between gap-2 text-xs">
                  <span>{{ t('keyUsage.used') }} <span aria-hidden="true">{{ displayPcts[index] ?? 0 }}%</span></span>
                  <span v-if="limit.resetAt">{{ t('keyUsage.resetIn', { time: formatResetTime(limit.resetAt) }) }}</span>
                </div>
              </template>
            </div>
          </div>
          <dl v-if="detailRows.length" :aria-label="t('keyUsage.detailInfo')" class="details">
            <div v-for="row in detailRows" :key="row.label">
              <dt class="muted">{{ row.label }}</dt>
              <dd class="font-semibold" :class="row.valueClass">{{ row.value }}</dd>
            </div>
          </dl>
        </section>
        <section v-if="usageStatCells.length" class="panel">
          <h2 class="heading">{{ t('keyUsage.tokenStats') }}</h2>
          <dl class="metrics">
            <div v-for="cell in usageStatCells" :key="cell.label">
              <dt class="muted text-xs">{{ cell.label }}</dt>
              <dd class="mt-1 font-semibold">{{ cell.value }}</dd>
            </div>
          </dl>
        </section>
        <section class="panel">
          <div class="heading">
            <h2>{{ t('keyUsage.modelStats') }}</h2>
            <div role="group" :aria-label="t('keyUsage.dateRange')" class="choices">
              <button v-for="range in dateRanges" :key="range.key" type="button" :aria-pressed="currentRange === range.key"
                :disabled="isQuerying" @click="setDateRange(range.key)">{{ range.label }}</button>
            </div>
          </div>
          <form v-if="currentRange === 'custom'" class="dates" @submit.prevent="applyDates">
            <label>{{ t('keyUsage.start') }}<input v-model="customStartDate" :disabled="isQuerying" type="date" /></label>
            <label>{{ t('keyUsage.end') }}<input v-model="customEndDate" :disabled="isQuerying" type="date" /></label>
            <button class="submit" type="submit" :disabled="isQuerying">{{ t('keyUsage.apply') }}</button>
          </form>
          <p v-if="pendingDates" role="status" class="muted p-5 text-sm">{{ t(dateError ? 'keyUsage.invalidRange' : 'keyUsage.pendingRange') }}</p>
          <div v-else-if="modelStats.length" class="scroll" tabindex="0" role="region" :aria-label="t('keyUsage.modelStats')">
            <table :aria-label="t('keyUsage.modelStats')">
            <thead>
              <tr>
                <th scope="col">{{ t('keyUsage.model') }}</th>
                <th scope="col">{{ t('keyUsage.requests') }}</th>
                <th scope="col">{{ t('keyUsage.inputTokens') }}</th>
                <th scope="col">{{ t('keyUsage.outputTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cacheCreationTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cacheReadTokens') }}</th>
                <th scope="col">{{ t('keyUsage.totalTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cost') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(m, i) in modelStats"
                :key="i"
               >
                <td>{{ usageMedia(m) ? usageName(m, t) : m.model || '-' }}<span v-if="usageUnit(m, t)" class="muted"> · {{ usageUnit(m, t) }}</span><span v-if="usageDetails(m)" class="muted"> · {{ usageDetails(m) }}</span></td>
                <td>{{ fmtNum(m.requests) }}</td>
                <td>{{ fmtNum(m.input_tokens) }}</td>
                <td>{{ fmtNum(m.output_tokens) }}</td>
                <td>{{ fmtNum(m.cache_creation_tokens) }}</td>
                <td>{{ fmtNum(m.cache_read_tokens) }}</td>
                <td>{{ fmtNum(m.total_tokens) }}</td>
                <td>{{ settledCharge(m) }}</td>
              </tr>
            </tbody>
          </table>
          </div>
          <p v-else class="muted p-5 text-sm">{{ t('keyUsage.noModels') }}</p>
        </section>
        <section v-if="showDailyUsage" class="panel">
          <div class="heading">
            <h2>{{ t('keyUsage.dailyDetail') }}</h2>
            <div class="choices" role="group" :aria-label="t('keyUsage.dailyDetail')">
              <button v-for="option in dailyUsageOptions" :key="option.value" type="button" :disabled="isQuerying"
                :aria-pressed="dailyUsageDays === option.value" @click="setDailyUsageDays(option.value)">{{ option.label }}</button>
            </div>
          </div>
          <div v-if="dailyUsageRows.length" class="scroll" tabindex="0" role="region" :aria-label="t('keyUsage.dailyDetail')">
            <table :aria-label="t('keyUsage.dailyDetail')">
            <thead>
              <tr>
                <th scope="col">{{ t('keyUsage.date') }}</th>
                <th scope="col">{{ t('keyUsage.requests') }}</th>
                <th scope="col">{{ t('keyUsage.inputTokens') }}</th>
                <th scope="col">{{ t('keyUsage.outputTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cacheReadTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cacheWriteTokens') }}</th>
                <th scope="col">{{ t('keyUsage.cost') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="row in dailyUsageRows"
                :key="row.date"
               >
                <td>{{ row.date }}<span v-if="usageUnit(row, t)"> · {{ usageUnit(row, t) }}</span><span v-if="usageDetails(row)"> · {{ usageDetails(row) }}</span></td>
                <td>{{ fmtNum(row.requests) }}</td>
                <td>{{ fmtNum(row.input_tokens) }}</td>
                <td>{{ fmtNum(row.output_tokens) }}</td>
                <td>{{ fmtNum(row.cache_read_tokens) }}</td>
                <td>{{ fmtNum(row.cache_write_tokens) }}</td>
                <td>{{ settledCharge(row) }}</td>
              </tr>
            </tbody>
          </table>
          </div>
          <p v-else class="muted p-5 text-sm">{{ t('keyUsage.noDailyUsage') }}</p>
        </section>
      </div>
    </main>
    <footer class="muted mx-auto flex w-full max-w-6xl flex-wrap justify-between gap-4 px-6 py-5 text-sm">
      <span>© {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</span>
      <a :href="githubUrl" target="_blank" rel="noopener noreferrer" class="hover:underline">GitHub ↗</a>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { type MediaUsage, usageCharge, usageDetails, usageMedia, usageName, usageUnit } from '@/features/media/usage'
import { useAppStore } from '@/stores'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import PublicMasthead from '@/components/publicPages/PublicMasthead.vue'
import SmokeBackdrop from '@/components/common/SmokeBackdrop.vue'
import SmokeToggle from '@/components/common/SmokeToggle.vue'
import TideArtwork from '@/components/common/TideArtwork.vue'
import Icon from '@/components/icons/Icon.vue'
import { buildGatewayUrl } from '@/api/client'
import { formatDateLocalInput } from '@/utils/format'
import { sanitizeUrl } from '@/utils/url'

const { t, locale } = useI18n()
const appStore = useAppStore()
const subscriptionFeatureEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))

// ==================== Site Settings (same as HomeView) ====================

const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

const currentYear = computed(() => new Date().getFullYear())

// ==================== Key Query State ====================

const apiKey = ref('')
const keyVisible = ref(false)
const isQuerying = ref(false)
const keyInput = ref<HTMLInputElement>()
const errorKey = ref('')
let pending: AbortController | undefined
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const resultData = ref<any>(null)
const now = ref(new Date())
let resetTimer: ReturnType<typeof setInterval> | null = null

// ==================== Date Range State ====================

type DateRangeKey = 'today' | '7d' | '30d' | 'custom'
const currentRange = ref<DateRangeKey>('today')
const customStartDate = ref('')
const customEndDate = ref('')
const dailyUsageDays = ref<7 | 30 | 90>(30)

const dateRanges = computed(() => [
  { key: 'today' as const, label: t('keyUsage.dateRangeToday') },
  { key: '7d' as const, label: t('keyUsage.dateRange7d') },
  { key: '30d' as const, label: t('keyUsage.dateRange30d') },
  { key: 'custom' as const, label: t('keyUsage.dateRangeCustom') },
])

const dailyUsageOptions = computed(() => [
  { value: 7 as const, label: t('keyUsage.dateRange7d') },
  { value: 30 as const, label: t('keyUsage.dateRange30d') },
  { value: 90 as const, label: t('keyUsage.dateRange90d') },
])

const appliedDates = ref<{ start: string; end: string }>()
const dateError = ref(false)
const pendingDates = computed(() => currentRange.value === 'custom' && (
  !appliedDates.value || customStartDate.value !== appliedDates.value.start || customEndDate.value !== appliedDates.value.end
))
watch([customStartDate, customEndDate], () => { dateError.value = false })

function setDateRange(key: DateRangeKey) {
  if (key === currentRange.value) return
  currentRange.value = key
  dateError.value = false
  if (key !== 'custom') {
    appliedDates.value = undefined
    queryKey()
  }
}

function applyDates() {
  if (!customStartDate.value || !customEndDate.value || customStartDate.value > customEndDate.value) {
    dateError.value = true
    return
  }
  appliedDates.value = { start: customStartDate.value, end: customEndDate.value }
  queryKey()
}

function getDateParams(): string {
  const end = new Date()
  const start = new Date(end)
  const days = currentRange.value === '7d' ? 7 : currentRange.value === '30d' ? 30 : 1
  start.setDate(end.getDate() - days + 1)
  return new URLSearchParams({
    start_date: appliedDates.value?.start ?? formatDateLocalInput(start),
    end_date: appliedDates.value?.end ?? formatDateLocalInput(end),
    days: String(dailyUsageDays.value),
    timezone: getBrowserTimezone(),
  }).toString()
}

function setDailyUsageDays(days: 7 | 30 | 90) {
  if (dailyUsageDays.value === days) return
  dailyUsageDays.value = days
  if (resultData.value && apiKey.value.trim()) {
    queryKey()
  }
}

interface UsageLimit {
  title: string
  pct: number
  amount: string
  isBalance?: boolean
  resetAt?: string | null
}

const displayPcts = ref<number[]>([])
let animationVersion = 0

function animateLimits() {
  const version = ++animationVersion
  const targets = limits.value.map(item => item.pct)
  if (!targets.some(Boolean) || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    displayPcts.value = targets
    return
  }
  displayPcts.value = targets.map(() => 0)
  const started = performance.now()
  function tick() {
    if (version !== animationVersion) return
    const progress = Math.min((performance.now() - started) / 1000, 1)
    displayPcts.value = targets.map(value => Math.round(value * (1 - (1 - progress) ** 3)))
    if (progress < 1) requestAnimationFrame(tick)
  }
  requestAnimationFrame(tick)
}

// ==================== Computed Data ====================

// Wallet responses have a balance and a fixed server label. Subscription names are user data.
function planLabel(data: { balance?: number; planName?: string; subscription?: unknown }) {
  if (!data.subscription && data.balance != null) return t('keyUsage.walletBalance')
  return data.planName || t('keyUsage.walletBalance')
}

const statusInfo = computed(() => {
  const data = resultData.value
  if (!data) return null

  if (data.mode === 'quota_limited') {
    const isValid = data.isValid !== false
    const statusMap: Record<string, string> = {
      active: t('keyUsage.active'),
      quota_exhausted: t('keyUsage.exhausted'),
      expired: t('keyUsage.expired'),
    }
    return {
      label: t('keyUsage.quotaMode'),
      statusText: statusMap[data.status] || data.status || t('keyUsage.unknown'),
      isActive: isValid && data.status === 'active',
    }
  }

  return {
    label: planLabel(data),
    statusText: t('keyUsage.active'),
    isActive: true,
  }
})

const limits = computed<UsageLimit[]>(() => {
  const data = resultData.value
  if (!data) return []

  const items: UsageLimit[] = []

  if (data.mode === 'quota_limited') {
    if (data.quota) {
      const pct = data.quota.limit > 0 ? Math.min(Math.round((data.quota.used / data.quota.limit) * 100), 100) : 0
      items.push({ title: t('keyUsage.totalQuota'), pct, amount: `${usd(data.quota.used)} / ${usd(data.quota.limit)}` })
    }
    if (data.rate_limits) {
      const windowLabels: Record<string, string> = { '5h': t('keyUsage.limit5h'), '1d': t('keyUsage.limitDaily'), '7d': t('keyUsage.limit7d') }
      for (const rl of data.rate_limits) {
        const pct = rl.limit > 0 ? Math.min(Math.round((rl.used / rl.limit) * 100), 100) : 0
        items.push({
          title: windowLabels[rl.window] || rl.window,
          pct,
          amount: `${usd(rl.used)} / ${usd(rl.limit)}`,
          resetAt: rl.reset_at,
        })
      }
    }
  } else {
    if (data.subscription) {
      const sub = data.subscription
      const windows = [
        { label: t('keyUsage.limitDaily'), usage: sub.daily_usage_usd, limit: sub.daily_limit_usd },
        { label: t('keyUsage.limitWeekly'), usage: sub.weekly_usage_usd, limit: sub.weekly_limit_usd },
        { label: t('keyUsage.limitMonthly'), usage: sub.monthly_usage_usd, limit: sub.monthly_limit_usd },
      ]
      for (const windowLimit of windows) {
        if (windowLimit.limit != null && windowLimit.limit > 0) {
          const pct = Math.min(Math.round((windowLimit.usage / windowLimit.limit) * 100), 100)
          items.push({ title: windowLimit.label, pct, amount: `${usd(windowLimit.usage)} / ${usd(windowLimit.limit)}` })
        }
      }
    }
    if (!data.subscription && data.balance != null) {
      items.push({ title: t('keyUsage.walletBalance'), pct: 0, amount: usd(data.balance), isBalance: true })
    }
  }

  return items
})

interface DetailRow {
  label: string
  value: string
  valueClass: string
}

function getUsageColor(pct: number): string {
  if (pct > 90) return 'text-rose-700 dark:text-rose-300'
  if (pct > 70) return 'text-amber-800 dark:text-amber-300'
  return 'text-emerald-800 dark:text-emerald-300'
}

const detailRows = computed<DetailRow[]>(() => {
  const data = resultData.value
  if (!data) return []

  const rows: DetailRow[] = []

  if (data.mode === 'quota_limited') {
    if (data.quota) {
      const remainColor = data.quota.remaining <= 0 ? 'text-rose-700 dark:text-rose-300'
        : data.quota.remaining < data.quota.limit * 0.1 ? 'text-amber-800 dark:text-amber-300'
        : 'text-emerald-800 dark:text-emerald-300'
      rows.push({
        label: t('keyUsage.remainingQuota'), value: usd(data.quota.remaining), valueClass: remainColor,
      })
    }
    if (data.expires_at) {
      const daysLeft = data.days_until_expiry
      let expiryStr = formatDate(data.expires_at)
      if (daysLeft != null) {
        expiryStr += daysLeft > 0 ? ` ${t('keyUsage.daysLeft', { days: daysLeft })}` : daysLeft === 0 ? ` ${t('keyUsage.todayExpires')}` : ''
      }
      rows.push({
        label: t('keyUsage.expiresAt'), value: expiryStr, valueClass: '',
      })
    }
    if (data.rate_limits) {
      const windowMap: Record<string, string> = { '5h': '5H', '1d': locale.value === 'zh' ? '日' : 'D', '7d': '7D' }
      for (const rl of data.rate_limits) {
        const pct = rl.limit > 0 ? (rl.used / rl.limit) * 100 : 0
        let valueStr = `${usd(rl.used)} / ${usd(rl.limit)}`
        const resetStr = formatResetTime(rl.reset_at)
        if (resetStr) {
          valueStr += ` (⟳ ${resetStr})`
        }
        rows.push({
          label: `${t('keyUsage.usedQuota')} (${windowMap[rl.window] || rl.window})`,
          value: valueStr,
          valueClass: getUsageColor(pct),
        })
      }
    }
  } else {
    rows.push({
      // 订阅功能关闭后这一行只会是「钱包余额」，标签改用不带「订阅」字样的「计费方式」。
      label: subscriptionFeatureEnabled.value ? t('keyUsage.subscriptionType') : t('keyUsage.billingType'),
      value: planLabel(data), valueClass: '',
    })

    if (data.subscription) {
      const sub = data.subscription
      if (sub.daily_limit_usd > 0) {
        const pct = (sub.daily_usage_usd / sub.daily_limit_usd) * 100
        rows.push({
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '日' : 'D'})`, value: `${usd(sub.daily_usage_usd)} / ${usd(sub.daily_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.weekly_limit_usd > 0) {
        const pct = (sub.weekly_usage_usd / sub.weekly_limit_usd) * 100
        rows.push({
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '周' : 'W'})`, value: `${usd(sub.weekly_usage_usd)} / ${usd(sub.weekly_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.monthly_limit_usd > 0) {
        const pct = (sub.monthly_usage_usd / sub.monthly_limit_usd) * 100
        rows.push({
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '月' : 'M'})`, value: `${usd(sub.monthly_usage_usd)} / ${usd(sub.monthly_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.expires_at) {
        rows.push({
          label: t('keyUsage.subscriptionExpires'), value: formatDate(sub.expires_at), valueClass: '',
        })
      }
    }

    const remainColor = data.remaining != null
      ? (data.remaining <= 0 ? 'text-rose-700 dark:text-rose-300' : data.remaining < 10 ? 'text-amber-800 dark:text-amber-300' : 'text-emerald-800 dark:text-emerald-300')
      : ''
    rows.push({
      label: t('keyUsage.remainingQuota'), value: data.remaining != null ? usd(data.remaining) : '-', valueClass: remainColor,
    })
  }

  return rows
})

interface StatCell {
  label: string
  value: string
}

const usageStatCells = computed<StatCell[]>(() => {
  const usage = resultData.value?.usage
  if (!usage) return []

  const today = usage.today || {}
  const total = usage.total || {}
  // Today/total lack a media discriminator. Only inherit the display unit when
  // typed historical rows cover the entire key, including zero-charge requests.
  const mediaOnly = coversMediaHistory(total, dailyUsageRows.value)

  return [
    { label: t('keyUsage.todayCost'), value: settledCharge(today, mediaOnly) },
    { label: t('keyUsage.todayRequests'), value: fmtNum(today.requests) },
    { label: t('keyUsage.todayInputTokens'), value: fmtNum(today.input_tokens) },
    { label: t('keyUsage.todayOutputTokens'), value: fmtNum(today.output_tokens) },
    { label: t('keyUsage.todayTokens'), value: fmtNum(today.total_tokens) },
    { label: t('keyUsage.todayCacheCreation'), value: fmtNum(today.cache_creation_tokens) },
    { label: t('keyUsage.todayCacheRead'), value: fmtNum(today.cache_read_tokens) },
    { label: t('keyUsage.rpmTpm'), value: `${usage.rpm || 0} / ${usage.tpm || 0}` },
    { label: t('keyUsage.totalCost'), value: settledCharge(total, mediaOnly) },
    { label: t('keyUsage.totalRequests'), value: fmtNum(total.requests) },
    { label: t('keyUsage.totalInputTokens'), value: fmtNum(total.input_tokens) },
    { label: t('keyUsage.totalOutputTokens'), value: fmtNum(total.output_tokens) },
    { label: t('keyUsage.totalTokensLabel'), value: fmtNum(total.total_tokens) },
    { label: t('keyUsage.totalCacheCreation'), value: fmtNum(total.cache_creation_tokens) },
    { label: t('keyUsage.totalCacheRead'), value: fmtNum(total.cache_read_tokens) },
    { label: t('keyUsage.avgDuration'), value: usage.average_duration_ms ? `${Math.round(usage.average_duration_ms)} ms` : '-' },
  ]
})

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const modelStats = computed<any[]>(() => resultData.value?.model_stats || [])

interface DailyUsageRow extends MediaUsage {
  date: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  cost: number
}

const dailyUsageRows = computed<DailyUsageRow[]>(() => {
  const rows = resultData.value?.daily_usage
  return Array.isArray(rows) ? rows : []
})

const showDailyUsage = computed(() => Boolean(resultData.value && Array.isArray(resultData.value.daily_usage)))

// ==================== Utility Functions ====================

// Standard cost is not a settlement, even for untyped or mixed aggregates.
function coversMediaHistory(total: MediaUsage & { requests?: number }, days: DailyUsageRow[]) {
  if (!days.length || !Number.isSafeInteger(total.requests) || total.billing_mode || total.media_type) return false
  const kind = usageMedia(days[0])
  const unit = days[0].unit
  if (!kind || !usageUnit(days[0], t)) return false
  let requests = 0
  let actual = 0
  for (const day of days) {
    if (usageMedia(day) !== kind || day.unit !== unit || !Number.isSafeInteger(day.requests) || day.requests <= 0 ||
        day.actual_cost == null || !Number.isFinite(day.actual_cost) || day.actual_cost < 0) return false
    requests += day.requests
    actual += day.actual_cost
  }
  return requests === total.requests && total.actual_cost != null && Math.abs(actual - total.actual_cost) < 1e-9
}

function settledCharge(row: MediaUsage, mediaOnly = false) {
  const amount = row.actual_cost
  if (amount == null || !Number.isFinite(amount) || amount < 0) return '—'
  return usageMedia(row) || (mediaOnly && !row.billing_mode && !row.media_type)
    ? usageCharge(amount, t) : usd(amount)
}

function usd(value: number | null | undefined): string {
  if (value == null || value < 0) return '-'
  return '$' + Number(value).toFixed(2)
}

function fmtNum(val: number | null | undefined): string {
  if (val == null) return '-'
  return val.toLocaleString()
}

function formatDate(iso: string | null | undefined): string {
  if (!iso) return '-'
  const d = new Date(iso)
  const loc = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return d.toLocaleDateString(loc, { year: 'numeric', month: 'long', day: 'numeric' })
}

function getBrowserTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

// ==================== API Query ====================

function invalidateQuery() {
  pending?.abort()
  pending = undefined
  isQuerying.value = false
  resultData.value = null
  errorKey.value = ''
  animationVersion++
}

watch(apiKey, () => {
  invalidateQuery()
  currentRange.value = 'today'
  customStartDate.value = ''
  customEndDate.value = ''
  appliedDates.value = undefined
  dailyUsageDays.value = 30
}, { flush: 'sync' })

function clearKey() {
  apiKey.value = ''
  keyVisible.value = false
  keyInput.value?.focus()
}

async function queryKey() {
  if (isQuerying.value) return
  const key = apiKey.value.trim()
  if (!key) {
    errorKey.value = 'enterApiKey'
    keyInput.value?.focus()
    return
  }
  const request = new AbortController()
  pending = request
  const timeout = setTimeout(() => request.abort(), 30000)
  isQuerying.value = true
  errorKey.value = ''
  keyVisible.value = false
  try {
    const response = await fetch(`${buildGatewayUrl('/v1/usage')}?${getDateParams()}`, {
      headers: { Authorization: 'Bearer ' + key },
      signal: request.signal,
    })
    if (pending !== request) return
    if (!response.ok) {
      const errors: Record<number, string> = { 401: 'invalidKey', 403: 'denied', 429: 'slowDown' }
      errorKey.value = errors[response.status] || 'queryFailedRetry'
      return
    }
    const data = await response.json()
    if (pending !== request) return
    if (!data?.mode) {
      errorKey.value = 'queryFailedRetry'
      return
    }
    resultData.value = data
    animateLimits()
  } catch {
    if (pending === request) errorKey.value = 'queryFailedRetry'
  } finally {
    clearTimeout(timeout)
    if (pending === request) {
      pending = undefined
      isQuerying.value = false
      if (errorKey.value) {
        resultData.value = null
        keyInput.value?.focus()
      }
    }
  }
}

function formatResetTime(resetAt: string | null | undefined): string {
  if (!resetAt) return ''
  const diff = new Date(resetAt).getTime() - now.value.getTime()
  if (diff <= 0) return t('keyUsage.resetNow')
  const days = Math.floor(diff / 86400000)
  const hours = Math.floor((diff % 86400000) / 3600000)
  const mins = Math.floor((diff % 3600000) / 60000)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

onMounted(() => {
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
  resetTimer = setInterval(() => { now.value = new Date() }, 60000)
})

onUnmounted(() => {
  invalidateQuery()
  if (resetTimer) clearInterval(resetTimer)
})
</script>

<style scoped>
.usage { display: flex; flex-direction: column; min-height: 100vh; background: var(--paper); color: var(--ink); overflow-wrap: anywhere; }
.usage > main, .usage > footer { position: relative; }
.usage > header, .usage > footer { background: var(--paper); }
.panel { background: var(--panel); border: 1px solid var(--line); border-radius: var(--panel-radius); box-shadow: var(--panel-shadow); min-width: 0; }
.muted, th { color: var(--muted); }
.lookup { display: grid; grid-template-columns: 2fr 3fr; overflow: hidden; background-color: var(--smoke-pane, var(--panel)); }
.banner { position: relative; overflow: hidden; padding: 2rem 24% 3rem 1.75rem; color: white; background: var(--ocean); }
.entry { min-width: 0; align-self: center; padding: var(--panel-space); }
input { min-width: 0; min-height: 3rem; padding-left: .9rem; border: 1px solid var(--field-line); background: var(--panel); border-radius: var(--control-radius); }
input::placeholder { color: var(--muted); }
.link { color: var(--link); min-height: 2.5rem; text-decoration: underline; text-underline-offset: 3px; }
.toggle { display: grid; place-items: center; position: absolute; right: .25rem; top: .25rem; width: 2.5rem; height: 2.5rem; color: var(--link); }
.submit, .choices button { display: inline-flex; align-items: center; justify-content: center; gap: .5rem; padding: .5rem .85rem; border-radius: var(--control-radius); min-height: 2.5rem; font-size: .875rem; font-weight: 600; }
.choices button:hover { background: var(--panel); }
.submit, .choices button[aria-pressed=true] { background: var(--ocean); color: white; }
.submit { min-height: 3rem; padding-inline: 1.5rem; }
.submit:hover { text-decoration: underline; }
button:disabled { opacity: .7; cursor: wait; }
.results { display: grid; gap: 1.25rem; margin-top: 1.25rem; }
.results[aria-busy=true] { opacity: .6; cursor: progress; }
.overview, .heading { padding: var(--panel-space); }
h2 { font-weight: 650; font-size: 1.08rem; }
.meters { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 13rem), 1fr)); gap: .75rem; margin-top: 1rem; }
.meter { padding: 1rem; background: var(--well); border-radius: var(--control-radius); }
.meter strong { color: var(--link); }
progress { display: block; width: 100%; height: .45rem; border: 0; border-radius: 1rem; overflow: hidden; background: var(--line); accent-color: var(--ocean); }
progress::-webkit-progress-bar { background: var(--line); }
progress::-webkit-progress-value { background: var(--ocean); }
.details { margin-top: 1rem; font-size: .875rem; }
.details > div, .heading, .dates, .choices { display: flex; flex-wrap: wrap; align-items: center; gap: .65rem; justify-content: space-between; }
.details > div { padding-block: .6rem; border-top: 1px solid var(--line); }
.metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.metrics > div { padding: 1rem var(--panel-space); border-top: 1px solid var(--line); }
.metrics > div:nth-child(8n+1) dd { color: var(--link); }
.choices { background: var(--well); border-radius: var(--control-radius); padding: .2rem; gap: .2rem; justify-content: start; }
.dates { padding: 0 var(--panel-space) 1rem; align-items: end; justify-content: end; }
.dates label { display: grid; min-width: 0; gap: .25rem; font-size: .875rem; }
.dates input { font-size: 1rem; padding-right: .65rem; }
.scroll { overflow-x: auto; border-radius: 0 0 var(--panel-radius) var(--panel-radius); }
table { width: 100%; font-size: .875rem; text-align: right; white-space: nowrap; }
th, td { padding: .85rem 1rem; border-top: 1px solid var(--line); background: var(--panel); }
th { background: var(--well); font-size: .8rem; font-weight: 600; }
td:last-child { font-weight: 600; color: var(--link); }
tr > :first-child { text-align: left; position: sticky; left: 0; white-space: normal; min-width: 7.5rem; max-width: 12rem; border-right: 1px solid var(--line); }
@media (max-width: 48rem) {
  .lookup { grid-template-columns: minmax(0, 1fr); }
  .banner { padding: 1.5rem 24% 2rem 1rem; }
  .metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .dates > * { flex: 1 1 10rem; }
  .choices button { padding-inline: .55rem; }
  tr > :first-child { max-width: 8rem; }
}
</style>
