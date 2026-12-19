<template>
  <section class="dash-panel overview tide-number" :aria-label="t('dashboard.title')">
    <div class="headline">
      <PrismCard><TokenWaves :stats="stats" /></PrismCard>
      <div class="spend">
        <div class="amounts">
          <PrismCard :reading="primaryLabel">
            <div class="reading balance" data-space>
              <h2 data-space>
                <Icon data-depth="icon" :name="isSimple ? 'bolt' : 'creditCard'" aria-hidden="true" />
                <span data-depth="label">{{ primaryLabel }}</span>
              </h2>
              <p class="amount" data-depth="near" data-testid="primary-amount">
                <span :key="primaryReading" class="tide-reading">{{ primaryReading }}</span>
              </p>
            </div>
          </PrismCard>
          <PrismCard :reading="t('dashboard.todayActual')">
            <div class="reading actual-charge" data-space>
              <h2 data-space>
                <Icon data-depth="icon" name="dollar" aria-hidden="true" />
                <span data-depth="label">{{ t('dashboard.todayActual') }}</span>
              </h2>
              <p class="amount" data-depth="near" data-testid="today-actual"><span :key="chargeReading" class="tide-reading">{{ chargeReading }}</span></p>
              <p class="standard" data-depth="detail">{{ t('dashboard.standardCost') }} {{ stats ? `$${formatCost(stats.today_cost)}` : '—' }}</p>
            </div>
          </PrismCard>
        </div>
        <div class="all-time">
          <span>{{ t('dashboard.totalActual') }} <strong>{{ stats ? `$${formatCost(stats.total_actual_cost)}` : '—' }}</strong></span>
          <span>{{ t('dashboard.standardCost') }} {{ stats ? `$${formatCost(stats.total_cost)}` : '—' }}</span>
        </div>
        <div class="cost-strip">
          <div>
            <span>{{ t('dashboard.averageCharge') }}</span>
            <strong data-testid="unit-cost">{{ stats && stats.today_requests > 0 ? `$${formatCost(stats.today_actual_cost / stats.today_requests)}` : '—' }}</strong>
          </div>
          <div>
            <span>{{ t('dashboard.billedRatio') }}</span>
            <strong data-testid="billed-ratio">{{ billedRatio == null ? '—' : `${Number(billedRatio.toFixed(1))}%` }}</strong>
            <span v-if="billedRatio != null" class="ratio-bar" aria-hidden="true"><i :style="{ width: `${Math.min(100, billedRatio)}%` }" /></span>
          </div>
          <button type="button" class="refresh" :disabled="loading" @click="$emit('refresh')">
            <Icon name="refresh" size="sm" aria-hidden="true" />
            <span role="status">{{ t(loading ? 'common.loading' : 'common.refresh') }}</span>
          </button>
        </div>
      </div>
    </div>
    <slot name="feedback" />
    <slot name="actions" />
    <dl v-if="stats" class="metrics">
      <div>
        <dt><Icon name="bolt" aria-hidden="true" />{{ t(isSimple ? 'dashboard.totalRequests' : 'dashboard.todayRequests') }}</dt>
        <dd :key="isSimple ? stats.total_requests : stats.today_requests">{{ formatNumber(isSimple ? stats.total_requests : stats.today_requests) }}</dd>
        <dd v-if="!isSimple">{{ t('common.total') }} {{ formatNumber(stats.total_requests) }}</dd>
      </div>
      <div>
        <dt><Icon name="key" aria-hidden="true" />{{ t('dashboard.apiKeys') }}</dt>
        <dd :key="stats.total_api_keys">{{ formatNumber(stats.total_api_keys) }}</dd>
        <dd>{{ t('dashboard.activeKeys', { active: stats.active_api_keys, total: stats.total_api_keys }) }}</dd>
      </div>
      <div>
        <dt><Icon name="database" aria-hidden="true" />{{ t('dashboard.totalTokens') }}</dt>
        <dd :key="stats.total_tokens">{{ formatNumber(stats.total_tokens) }}</dd>
        <dd>
          {{ t('dashboard.input') }} {{ formatTokens(stats.total_input_tokens) }} ·
          {{ t('dashboard.output') }} {{ formatTokens(stats.total_output_tokens) }} ·
          {{ t('dashboard.cache') }} {{ formatTokens(stats.total_cache_creation_tokens + stats.total_cache_read_tokens) }}
        </dd>
      </div>
      <div>
        <dt><Icon name="clock" aria-hidden="true" />{{ t('dashboard.avgResponse') }}</dt>
        <dd :key="stats.average_duration_ms">{{ formatDuration(stats.average_duration_ms) }}</dd>
        <dd>{{ formatTokens(stats.rpm) }} RPM · {{ formatTokens(stats.tpm) }} TPM</dd>
      </div>
    </dl>
  </section>

  <slot name="activity" />
  <slot name="before-platform-breakdown" />

  <!-- Row 3: Per-platform breakdown -->
  <section v-if="!isSimple && (platformCards.length || quotaLoading)" class="dash-panel tide-number">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="dash-heading">{{ t('dashboard.platformBreakdown') }}</h2>
      <span class="caption" role="status">
        {{ quotaLoading ? t('common.loading') : t('dashboard.platformCount', { count: platformCount }) }}
      </span>
    </header>
    <div class="platforms">
      <article
        v-for="item in platformCards"
        :key="item.platform"
        data-testid="platform-card"
        :data-platform="item.platform"
      >
        <h3 class="mb-3 font-semibold">{{ item.isOther ? t('dashboard.platformOther') : platformLabel(item.platform) }}</h3>
        <dl class="platform-lines">
          <div>
            <dt>{{ t('dashboard.totalActual') }}</dt>
            <dd>{{ stats ? `$${formatCost(item.total_actual_cost)}` : '—' }}</dd>
          </div>
          <div>
            <dt>{{ t('dashboard.todayActual') }}</dt>
            <dd>{{ stats ? `$${formatCost(item.today_actual_cost)}` : '—' }}</dd>
          </div>
          <div>
            <dt>{{ t('dashboard.totalRequests') }}</dt>
            <dd>{{ stats && !item.isOther ? formatNumber(item.total_requests) : '—' }}</dd>
          </div>
          <div>
            <dt>{{ t('dashboard.totalTokens') }}</dt>
            <dd>{{ stats && !item.isOther ? formatTokens(item.total_tokens) : '—' }}</dd>
          </div>
        </dl>
        <div v-if="item.windows.length" class="quota">
          <h4 class="text-sm font-semibold">{{ t('dashboard.platformQuota.title') }}</h4>
          <div v-for="entry in item.windows" :key="entry.period">
            <div class="flex flex-wrap justify-between gap-x-2">
              <span>{{ t(`dashboard.platformQuota.${entry.period}`) }}</span>
              <strong v-if="entry.limit === 0" class="text-red-700 dark:text-red-300">{{ t('dashboard.platformQuota.disabled') }}</strong>
              <span v-else>${{ formatUsd(entry.used) }} / ${{ formatUsd(entry.limit) }}</span>
            </div>
            <div class="track" aria-hidden="true">
              <div :class="quotaBarClass(entry.percent)" :style="{ width: `${entry.percent}%` }" />
            </div>
            <p v-if="entry.limit > 0 && entry.reset" class="caption">
              {{ t('dashboard.platformQuota.resetsAt', { time: formatResetTime(entry.reset) }) }}
            </p>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PrismCard from '@/components/common/PrismCard.vue'
import TokenWaves from './TokenWaves.vue'
import type { PlatformDashboardStats, UserDashboardStats as UserStatsType } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'

interface FusedPlatformCard {
  platform: string
  total_actual_cost: number
  today_actual_cost: number
  total_requests: number
  total_tokens: number
  isOther?: boolean
  windows: ReturnType<typeof quotaWindows>
}

const props = defineProps<{
  stats: UserStatsType | null
  balance: number | null
  loading?: boolean
  quotaLoading?: boolean
  isSimple: boolean
  platformQuotas?: PlatformQuotaItem[] | null
}>()
defineEmits<{ refresh: [] }>()
const primaryReading = computed(() => {
  if (props.isSimple) return props.stats ? formatNumber(props.stats.today_requests) : '—'
  return props.balance == null ? '—' : `$${formatUsd(props.balance)}`
})
const chargeReading = computed(() => props.stats ? `$${formatCost(props.stats.today_actual_cost)}` : '—')
const billedRatio = computed(() => {
  const stats = props.stats
  if (!stats || !(stats.today_cost > 0)) return null
  const ratio = 100 * stats.today_actual_cost / stats.today_cost
  return Number.isFinite(ratio) && ratio >= 0 ? ratio : null
})
const { t } = useI18n()
const primaryLabel = computed(() => t(props.isSimple ? 'dashboard.todayRequests' : 'dashboard.availableBalance'))

const PLATFORM_LABELS: Record<string, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
  gemini: 'Gemini',
  antigravity: 'Antigravity',
  grok: 'Grok',
  kimi: 'Kimi',
  zhipu: 'Zhipu GLM',
  deepseek: 'DeepSeek',
  minimax: 'MiniMax',
  typesafe: 'TypeSafe / Jev',
}

const platformLabel = (p: string) => PLATFORM_LABELS[p] ?? p

// 处理"各平台之和 < 总值"的差值：后端按平台聚合时过滤了无法归属平台的行
// （group 与 account 都缺 platform）。这里把差值作为"其他"卡片显式展示，
// 避免 Row 1 总值与 Row 3 平台拆分加总对不上、用户困惑。
const OTHER_THRESHOLD = 0.0001
const platformCards = computed<FusedPlatformCard[]>(() => {
  // 建立 by_platform Map
  const byPlat = new Map<string, PlatformDashboardStats>()
  for (const item of props.stats?.by_platform ?? []) byPlat.set(item.platform, item)

  // 建立 quota Map。三档全空的记录不产生卡片，挂到卡片上也不渲染配额区。
  const byQuota = new Map<string, PlatformQuotaItem>()
  for (const q of props.platformQuotas ?? []) byQuota.set(q.platform, q)

  // 卡片集合 = 有用量的平台 ∪ 至少配置了一档限额的平台。
  // 三档全空的限额记录等价于不限额，不单独产生卡片。
  // 后端 by_platform / quota 接口均不会返回 platform='__other__'，
  // 无需显式排除；__other__ 由下方差值补差逻辑单独追加。
  const platforms = new Set<string>(byPlat.keys())
  for (const [platform, q] of byQuota) {
    if (hasAnyLimit(q)) platforms.add(platform)
  }

  const PLATFORM_ORDER = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok', 'typesafe']
  const cards: FusedPlatformCard[] = []

  for (const p of platforms) {
    const stat = byPlat.get(p)
    cards.push({
      platform: p,
      total_actual_cost: stat?.total_actual_cost ?? 0,
      today_actual_cost: stat?.today_actual_cost ?? 0,
      total_requests: stat?.total_requests ?? 0,
      total_tokens: stat?.total_tokens ?? 0,
      windows: quotaWindows(byQuota.get(p)),
    })
  }

  // 排序：按 PLATFORM_ORDER，未知平台按名称排序
  cards.sort((a, b) => {
    const ai = PLATFORM_ORDER.indexOf(a.platform)
    const bi = PLATFORM_ORDER.indexOf(b.platform)
    if (ai === -1 && bi === -1) return a.platform.localeCompare(b.platform)
    if (ai === -1) return 1
    if (bi === -1) return -1
    return ai - bi
  })

  // __other__ 补差逻辑：只对 by_platform 有 usage 数据的总和计算
  const total = props.stats?.total_actual_cost ?? 0
  const today = props.stats?.today_actual_cost ?? 0
  const sumTotal = cards.reduce((s, c) => s + c.total_actual_cost, 0)
  const sumToday = cards.reduce((s, c) => s + c.today_actual_cost, 0)
  const diffTotal = Math.max(0, total - sumTotal)
  const diffToday = Math.max(0, today - sumToday)

  if (diffTotal > OTHER_THRESHOLD || diffToday > OTHER_THRESHOLD) {
    cards.push({
      platform: '__other__',
      total_actual_cost: diffTotal,
      today_actual_cost: diffToday,
      total_requests: 0,
      total_tokens: 0,
      isOther: true,
      windows: [],
    })
  }

  return cards
})

// 标题右侧的平台计数 = 实际渲染的平台卡片数，不含"其他"差额卡。
const platformCount = computed(() => platformCards.value.filter((c) => !c.isOther).length)

// Quota helpers

function quotaWindows(quota?: PlatformQuotaItem) {
  if (!quota) return []
  return (['daily', 'weekly', 'monthly'] as const).flatMap(period => {
    const limit = quota[`${period}_limit_usd`]
    if (limit == null) return []
    const used = quota[`${period}_usage_usd`] ?? 0
    const reset = quota[`${period}_window_resets_at`]
    return [{ period, limit, used, reset, percent: limit === 0 ? 100 : calcPercent(used, limit) }]
  })
}

function hasAnyLimit(q: PlatformQuotaItem | undefined): boolean {
  if (!q) return false
  return q.daily_limit_usd != null || q.weekly_limit_usd != null || q.monthly_limit_usd != null
}

function calcPercent(usage: number, limit: number): number {
  if (!limit || limit <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((usage / limit) * 100)))
}

function quotaBarClass(p: number): string {
  if (p >= 95) return 'bg-red-500'
  if (p >= 75) return 'bg-amber-500'
  return 'bg-[var(--ocean)]'
}

// 与 formatBalance 一致使用 Intl.NumberFormat 做半偶舍入，避免 toFixed 在不同 JS 引擎
// 下偶发截断而非四舍五入（与后端展示精度不一致）。
const usdFormatter = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
function formatUsd(n: number): string {
  if (!Number.isFinite(n)) return '0.00'
  return usdFormatter.format(n)
}

function formatResetTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

const formatNumber = (n: number) => n.toLocaleString()
const formatCost = (c: number) => c.toFixed(4)
const formatTokens = (t: number) => {
  if (t >= 1_000_000) return `${(t / 1_000_000).toFixed(1)}M`
  if (t >= 1000) return `${(t / 1000).toFixed(1)}K`
  return t.toString()
}
const formatDuration = (ms: number) => ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms.toFixed(0)}ms`
</script>

<style scoped>
.overview { display: grid; gap: var(--panel-space); grid-template-columns: minmax(0, 1fr); }
.headline { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); gap: var(--panel-space); }
.spend { display: flex; flex-direction: column; justify-content: center; color: var(--muted); min-width: 0; }
.amounts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); gap: .75rem; }
.amounts > * { container-type: inline-size; }
.reading { min-width: 0; padding: clamp(.7rem, 6cqi, 1.15rem); border: 1px solid var(--line); border-radius: var(--panel-radius); background: var(--panel); }
.balance { background: radial-gradient(ellipse at 95% 100%, var(--well), transparent 85%), var(--panel); }
.amounts h2 { display: flex; align-items: center; gap: .45rem; font-size: .88rem; font-weight: 560; }
.amounts h2 svg { color: var(--link); flex: none; }
.amounts .actual-charge svg { color: var(--solar-ink); background: var(--solar-wash); border-radius: 50%; padding: .12rem; }
.amount { font-weight: 650; line-height: 1.15; letter-spacing: -.035em; overflow-wrap: anywhere; color: var(--ink); font-size: clamp(1.3rem, 16cqi, 2.6rem); margin: .45rem 0; }
.amounts > :first-child .amount { color: var(--link); }
.standard { font-size: .8125rem; }
.cost-strip { display: flex; align-items: center; flex-wrap: wrap; margin-top: 1rem; gap: .75rem; font-size: .78rem; }
.cost-strip > div { flex: 1 1 7rem; display: grid; gap: .25rem; }
.cost-strip strong { font-size: 1.1rem; color: var(--ink); }
.ratio-bar { background: var(--line); height: 4px; max-width: 10rem; border-radius: 4px; overflow: hidden; }
.ratio-bar i { display: block; height: 100%; background: var(--solar-ink); border-radius: inherit; }
.refresh { display: inline-flex; align-items: center; gap: .5rem; color: var(--link); min-height: 2.75rem; font-size: .875rem; }
.refresh:disabled { color: var(--muted); }
.refresh:enabled:hover { text-decoration: underline; }
@media (prefers-reduced-motion: no-preference) {
  .metrics dd:first-of-type { animation: settle .46s var(--ease-tide); }
  .ratio-bar i { transition: width .48s var(--ease-tide); }
  @keyframes settle { from { color: var(--link); transform: translateY(3px); } }
}
.all-time {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: .25rem 1rem;
  margin-top: 1rem;
  padding-top: .875rem;
  border-top: 1px solid var(--line);
  font-size: .8125rem;
}
.all-time strong { color: var(--ink); }
.metrics {
  display: grid;
  grid-template-columns: .85fr 1.15fr 1.15fr .9fr;
  gap: 1.25rem;
  border-top: 1px solid var(--line);
  padding-top: var(--panel-space);
}
.metrics dt { display: flex; align-items: center; gap: .5rem; font-size: .8125rem; color: var(--muted); }
.metrics dt svg { flex: none; padding: .35rem; width: 2rem; height: 2rem; border-radius: .625rem; background: var(--well); color: var(--link); }
.metrics > div:nth-child(2) svg { background: var(--foam); color: #275966; }
.metrics > div:nth-child(3) svg { background: var(--ocean); color: white; }
.metrics dd:first-of-type { overflow-wrap: anywhere; font-weight: 600; font-size: clamp(1.1rem, 2cqi, 1.4rem); margin-block: .25rem; }
.metrics dd + dd, .caption, .quota { color: var(--muted); font-size: .75rem; line-height: 1.65; }
.platforms { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr)); gap: 1rem; }
.platforms article { margin-top: 1rem; background: var(--well); border-radius: var(--control-radius); padding: 1rem; }
.platform-lines > div { display: flex; flex-wrap: wrap; justify-content: space-between; gap: .75rem; font-size: .8125rem; line-height: 1.9; }
.platform-lines dt { color: var(--muted); }
.platform-lines dd { font-weight: 550; }
.quota { margin-top: 1rem; display: grid; gap: .75rem; border-top: 1px solid var(--line); padding-top: .875rem; }
.track { margin: .25rem 0; height: .375rem; border-radius: 1rem; overflow: hidden; background: var(--line); }
.track > div { height: 100%; }
@container (max-width: 52rem) {
  .metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1rem; }
}
@container (max-width: 45rem) {
  .headline { grid-template-columns: minmax(0, 1fr); gap: .5rem; }
  .spend { padding-top: .65rem; }
  .all-time { margin-top: .625rem; padding-top: .625rem; }
}
</style>
