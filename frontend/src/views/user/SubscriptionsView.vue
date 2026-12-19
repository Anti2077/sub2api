<template>
  <AppLayout>
    <div class="plans tide-enter tide-number">
      <header class="row">
        <h2><Icon name="creditCard" aria-hidden="true" />{{ t('dashboard.plansAndQuotas') }}</h2>
        <div class="actions">
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadSubscriptions">
            <Icon name="refresh" size="sm" aria-hidden="true" />{{ t('common.refresh') }}
          </button>
          <router-link v-if="canBuy" to="/purchase?tab=subscription" class="btn btn-primary">{{ t('dashboard.browsePlans') }}</router-link>
        </div>
      </header>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <DashboardNotice v-else-if="failed" :message="t('userSubscriptions.failedToLoad')" @retry="loadSubscriptions" />
      <section v-else-if="!subscriptions.length" class="card p-10 text-center">
        <h3>{{ t('userSubscriptions.noActiveSubscriptions') }}</h3>
        <p v-if="!canBuy">{{ t('userSubscriptions.noActiveSubscriptionsDesc') }}</p>
      </section>
      <div v-else class="plan-grid">
        <article v-for="{ sub, windows, status } in cards" :key="sub.id" class="plan card">
          <header class="row">
            <h3>{{ sub.group?.name || t('payment.groupFallback', { id: sub.group_id }) }}</h3>
            <span class="state" :class="{ active: status === 'active' }">{{ t(`userSubscriptions.status.${status}`) }}</span>
          </header>
          <div v-if="sub.group" class="details">
            <span v-if="sub.group.platform">{{ platformLabel(sub.group.platform) }}</span>
            <span v-if="sub.group.rate_multiplier != null">{{ t('payment.planCard.rate') }} ×{{ sub.group.rate_multiplier }}</span>
            <span v-if="hasPeakRate(sub.group)">{{ t('payment.planCard.peakRate') }} · {{ subscriptionPeakRateLabel(sub) }}</span>
          </div>
          <p v-if="sub.group?.description">{{ sub.group.description }}</p>
          <div class="row expiry">
            <span><Icon name="calendar" size="sm" aria-hidden="true" />{{ t('userSubscriptions.expires') }}</span>
            <time v-if="sub.expires_at" :datetime="sub.expires_at" :class="getExpirationClass(sub.expires_at)">{{ formatExpirationDate(sub.expires_at) }}</time>
            <span v-else>{{ t('userSubscriptions.noExpiration') }}</span>
          </div>
          <p v-if="!sub.group">{{ t('userSubscriptions.missingQuota') }}</p>
          <p v-else-if="!windows.length">∞ · {{ t('userSubscriptions.unlimitedDesc') }}</p>
          <div v-for="period in windows" :key="period.key" class="window">
            <div class="row">
              <strong>{{ t(`userSubscriptions.${period.key}`) }}</strong>
              <span>{{ t('userSubscriptions.usageOf', { used: usd(period.used), limit: usd(period.limit) }) }}</span>
            </div>
            <div class="track" role="progressbar" :aria-label="t(`userSubscriptions.${period.key}`)"
              :aria-valuenow="period.percent" :aria-valuetext="`${usd(period.used)} / ${usd(period.limit)}`">
              <div :class="{ near: period.percent >= 90 }" :style="{ width: `${period.percent}%` }"></div>
            </div>
            <div v-if="status === 'active'" class="row caption">
              <span>{{ period.reset }}</span>
              <strong>{{ t('userSubscriptions.left', { amount: usd(Math.max(0, period.limit - period.used)) }) }}</strong>
            </div>
          </div>
          <footer v-if="canBuy && status === 'active' && sub.group_id > 0">
            <router-link class="btn btn-primary" :to="{ path: '/purchase', query: { tab: 'subscription', group: String(sub.group_id) } }">
              {{ t('payment.renewNow') }} →
            </router-link>
          </footer>
        </article>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import subscriptionsAPI from '@/api/subscriptions'
import type { UserSubscription } from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import DashboardNotice from '@/components/user/dashboard/DashboardNotice.vue'
import { formatDateTimeToMinute } from '@/utils/format'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformLabel } from '@/utils/platformColors'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { getExpirationDateRelation, getRemainingDurationParts, isOneTimeDailyQuota, type RemainingDurationParts } from '@/utils/subscriptionQuota'

const { t } = useI18n()
const appStore = useAppStore()
const subscriptions = ref<UserSubscription[]>([])
const loading = ref(false)
const failed = ref(false)
const now = ref(new Date())
const canBuy = computed(() => {
  const settings = appStore.cachedPublicSettings
  return !!settings && resolveFeatureFlag(settings, FeatureFlags.payment) && resolveFeatureFlag(settings, FeatureFlags.subscription)
})
const lengths = { daily: 24, weekly: 168, monthly: 720 } as const
const periods = ['daily', 'weekly', 'monthly'] as const
const usd = (value: number) => `$${value.toFixed(2)}`
const cards = computed(() => subscriptions.value.map(sub => {
  const elapsed = sub.expires_at && getExpirationDateRelation(sub.expires_at, now.value) === 'expired'
  const status = sub.status === 'active' && elapsed ? 'expired' : sub.status
  const windows = periods.flatMap(key => {
    const limit = sub.group?.[`${key}_limit_usd`]
    if (!limit || limit <= 0) return []
    const used = sub[`${key}_usage_usd`] ?? 0
    const percent = Math.max(0, Math.min(100, used / limit * 100))
    const start = sub[`${key}_window_start`]
    const resetAt = start ? Date.parse(start) + lengths[key] * 3600000 : null
    const expires = sub.expires_at ? Date.parse(sub.expires_at) : null
    const ends = expires && ((key === 'daily' && isOneTimeDailyQuota(sub)) || (resetAt && expires <= resetAt))
    const target = ends ? expires : resetAt
    const remaining = target ? getRemainingDurationParts(new Date(target), now.value) : null
    const reset = remaining
      ? t(ends ? 'userSubscriptions.quotaEndsIn' : 'userSubscriptions.resetIn', { time: formatDurationParts(remaining) })
      : t(start ? 'userSubscriptions.refreshQuota' : 'userSubscriptions.windowNotActive')
    return [{ key, limit, used, percent, reset }]
  })
  return { sub, windows, status }
}).sort((first, second) => Number(second.status === 'active') - Number(first.status === 'active')))

async function loadSubscriptions() {
  if (loading.value) return
  loading.value = true
  failed.value = false
  try {
    subscriptions.value = await subscriptionsAPI.getMySubscriptions()
    now.value = new Date()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

function subscriptionPeakRateLabel(subscription: UserSubscription): string {
  return formatPeakRateWindow(subscription.group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

function formatExpirationDate(expiresAt: string): string {
  const current = now.value
  const expires = new Date(expiresAt)
  const diff = expires.getTime() - current.getTime()
  const days = Math.ceil(diff / (1000 * 60 * 60 * 24))
  const relation = getExpirationDateRelation(expires, current)

  if (relation === null) return '—'

  if (relation === 'expired') {
    return formatDateTimeToMinute(expires)
  }

  const dateStr = formatDateTimeToMinute(expires)

  if (relation === 'today') {
    return `${dateStr} (${t('common.today')})`
  }
  if (relation === 'tomorrow') {
    return `${dateStr} (${t('common.tomorrow')})`
  }

  return t('userSubscriptions.daysRemaining', { days }) + ` (${dateStr})`
}

function getExpirationClass(expiresAt: string): string {
  const current = now.value
  const expires = new Date(expiresAt)
  const diff = expires.getTime() - current.getTime()
  const days = Math.ceil(diff / (1000 * 60 * 60 * 24))

  if (diff <= 0) return 'text-red-600 dark:text-red-400 font-medium'
  if (days <= 3) return 'text-red-600 dark:text-red-400'
  if (days <= 7) return 'text-orange-600 dark:text-orange-400'
  return 'text-gray-700 dark:text-gray-300'
}

function formatDurationParts(parts: RemainingDurationParts): string {
  if (parts.days > 0) {
    return `${parts.days}d ${parts.hours}h`
  }

  if (parts.hours > 0) {
    return `${parts.hours}h ${parts.minutes}m`
  }

  return parts.minutes ? `${parts.minutes}m` : '<1m'
}

let clock: number
onMounted(() => {
  void loadSubscriptions()
  clock = window.setInterval(() => { now.value = new Date() }, 60000)
})
onUnmounted(() => window.clearInterval(clock))
</script>

<style scoped>
.plans { max-width: 72rem; margin: auto; display: grid; gap: 1.25rem; color: var(--ink); overflow-wrap: anywhere; }
.row, .actions, h2, .expiry span, .details { display: flex; align-items: center; gap: .6rem; flex-wrap: wrap; }
.row { justify-content: space-between; }
.plan-grid { display: grid; gap: 1.25rem; grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr)); }
.plan { padding: var(--panel-space); display: flex; flex-direction: column; gap: 1rem; font-size: .9rem; }
.plan:only-child { max-width: 48rem; width: 100%; margin-inline: auto; }
.heading, h2, h3 { font-size: 1.125rem; font-weight: 650; }
.details, .caption, .state { font-size: .8rem; color: var(--muted); }
.state, .expiry { background: var(--well); border-radius: var(--control-radius); padding: .4rem .75rem; }
.active, .caption strong { color: var(--link); }
.expiry { padding-block: .8rem; }
.track { height: .52rem; background: var(--well); border-radius: 1rem; margin: .55rem 0; overflow: hidden; }
.track div { height: 100%; border-radius: inherit; background: linear-gradient(90deg, var(--swell), var(--ocean)); transform-origin: left; }
.track .near { background: #c47036; }
footer { margin-top: auto; padding-top: 1rem; border-top: 1px solid var(--line); text-align: right; }
@media (prefers-reduced-motion: no-preference) {
  .track div { animation: tide-fill .7s var(--ease-tide); }
  @keyframes tide-fill { from { transform: scaleX(0); } }
}
</style>
