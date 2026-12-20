<template>
  <div class="metrics tide-number">
    <PrismCard :reading="t('usage.totalRequests')">
      <div class="card metric" data-space data-smoke-pane>
        <div class="metric-icon" data-depth="icon" aria-hidden="true"><Icon name="bolt" size="md" /></div>
        <div data-space>
          <p class="metric-label" data-depth="label">{{ t('usage.totalRequests') }}</p>
          <p data-depth="near" class="metric-value">{{ stats?.total_requests?.toLocaleString() || '0' }}</p>
          <p data-depth="middle" class="text-xs text-[var(--muted)]">{{ t('usage.inSelectedRange') }}</p>
        </div>
      </div>
    </PrismCard>
    <PrismCard :reading="t('usage.totalTokens')">
      <div class="card metric" data-space data-smoke-pane>
        <div class="metric-icon" data-depth="icon" aria-hidden="true"><Icon name="cube" size="md" /></div>
        <div data-space>
          <p class="metric-label" data-depth="label">{{ t('usage.totalTokens') }}</p>
          <p data-depth="near" class="metric-value">{{ formatTokens(stats?.total_tokens || 0) }}</p>
          <div v-if="tokenParts.length" class="tokens" data-depth="meter" aria-hidden="true">
            <span v-for="part in tokenParts" :key="part.tone" :style="{ flexGrow: part.value, '--tone': part.tone }" />
          </div>
          <div data-space class="flex flex-wrap items-center gap-x-1 text-xs text-[var(--muted)]">
            <span data-depth="middle">{{ t('usage.in') }}: {{ formatTokens(stats?.total_input_tokens || 0) }}</span>
            <span data-depth="middle" aria-hidden="true">/</span>
            <span data-depth="detail">{{ t('usage.out') }}: {{ formatTokens(stats?.total_output_tokens || 0) }}</span>
            <span data-depth="detail" aria-hidden="true">/</span>
            <HelpTooltip data-depth="hint" width-class="w-56">
              <template #trigger>
                <span class="inline-flex cursor-help items-center gap-0.5">
                  <span>{{ cacheLabel() }}: {{ formatTokens(stats?.total_cache_tokens || 0) }}</span>
                  <svg
                    class="h-3.5 w-3.5 text-gray-400"
                    fill="none"
                    stroke="currentColor"
                    viewBox="0 0 24 24"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                    />
                  </svg>
                </span>
              </template>
              <span class="mb-2 block font-medium">{{ cacheDetailLabel() }}</span>
              <span class="flex items-center justify-between gap-3 text-gray-300">
                <span>{{ t('usage.cacheCreationTokensLabel') }}</span>
                <span class="tabular-nums">
                  {{ formatTokens(stats?.total_cache_creation_tokens || 0) }}
                </span>
              </span>
              <span class="mt-1 flex items-center justify-between gap-3 text-gray-300">
                <span>{{ t('usage.cacheReadTokensLabel') }}</span>
                <span class="tabular-nums">
                  {{ formatTokens(stats?.total_cache_read_tokens || 0) }}
                </span>
              </span>
            </HelpTooltip>
          </div>
        </div>
      </div>
    </PrismCard>
    <PrismCard :reading="t('usage.totalCost')">
      <div class="card metric" data-space data-smoke-pane>
        <div class="metric-icon" data-depth="icon" aria-hidden="true"><Icon name="dollar" size="md" /></div>
        <div class="min-w-0 flex-1" data-space>
          <p class="metric-label" data-depth="label">{{ t('usage.totalCost') }}</p>
          <p data-depth="near" class="metric-value text-[var(--link)]">
            ${{ (stats?.total_actual_cost || 0).toFixed(4) }}
          </p>
          <p data-space class="flex flex-wrap gap-x-1 text-xs text-[var(--muted)]">
            <template v-if="showAccountCost && totalAccountCost != null">
              <span data-depth="hint" class="text-[var(--solar-ink)]">{{ t('usage.accountCost') }} ${{ totalAccountCost.toFixed(4) }}</span>
              <span data-depth="detail" aria-hidden="true">·</span>
            </template>
            <span data-depth="middle">
              {{ t('usage.standardCost') }}
              <span :class="{ 'line-through': strikeStandardCost }">${{ (stats?.total_cost || 0).toFixed(4) }}</span>
            </span>
          </p>
        </div>
      </div>
    </PrismCard>
    <PrismCard :reading="t('usage.avgDuration')">
      <div class="card metric" data-space data-smoke-pane>
        <div class="metric-icon" data-depth="icon" aria-hidden="true"><Icon name="clock" size="md" /></div>
        <div data-space>
          <p class="metric-label" data-depth="label">{{ t('usage.avgDuration') }}</p>
          <p data-depth="near" class="metric-value">{{ formatDuration(stats?.average_duration_ms || 0) }}</p>
        </div>
      </div>
    </PrismCard>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import type { UsageStatsResponse } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import PrismCard from '@/components/common/PrismCard.vue'

const props = withDefaults(defineProps<{
  stats: (AdminUsageStatsResponse | UsageStatsResponse) | null
  showAccountCost?: boolean
  strikeStandardCost?: boolean
}>(), {
  showAccountCost: true,
  strikeStandardCost: false,
})

const { t } = useI18n()

const tokenParts = computed(() => [
  { value: props.stats?.total_input_tokens ?? 0, tone: 'var(--ocean)' },
  { value: props.stats?.total_output_tokens ?? 0, tone: 'var(--swell)' },
  { value: props.stats?.total_cache_tokens ?? 0, tone: 'var(--foam)' },
].filter(part => part.value > 0))
const totalAccountCost = computed(() => {
  const stats = props.stats as (AdminUsageStatsResponse & { total_account_cost?: number }) | null
  return stats?.total_account_cost ?? null
})
const showAccountCost = computed(() => props.showAccountCost)
const strikeStandardCost = computed(() => props.strikeStandardCost)

const formatDuration = (ms: number) =>
  ms < 1000 ? `${ms.toFixed(0)}ms` : `${(ms / 1000).toFixed(2)}s`

const formatTokens = (value: number) => {
  if (value >= 1e9) return (value / 1e9).toFixed(2) + 'B'
  if (value >= 1e6) return (value / 1e6).toFixed(2) + 'M'
  if (value >= 1e3) return (value / 1e3).toFixed(2) + 'K'
  return value.toLocaleString()
}

const cacheLabel = () => t('usage.cacheTotal')
const cacheDetailLabel = () => t('usage.cacheBreakdown')
</script>

<style scoped>
.metrics { display: grid; gap: .75rem; grid-template-columns: repeat(2, minmax(0, 1fr)); container-type: inline-size; }
.metric { display: grid; align-content: start; gap: .65rem; padding: clamp(.8rem, 2cqi, 1.25rem); overflow-wrap: anywhere; }
.metric-icon { display: grid; place-items: center; width: 2.125rem; height: 2.125rem; color: var(--link); background: var(--well); border-radius: .7rem; }
.metric-label { font-size: .8125rem; color: var(--muted); }
.metric-value { font-weight: 650; font-size: clamp(1.125rem, 2.5cqi, 1.625rem); letter-spacing: -.03em; }
.tokens { display: flex; height: 5px; margin: .4rem 0 .5rem; }
.tokens span { background: var(--tone); }
.tokens span:first-child { border-top-left-radius: 9px; border-bottom-left-radius: 9px; }
.tokens span:last-child { border-top-right-radius: 9px; border-bottom-right-radius: 9px; }
@media (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .tokens span, .metric-icon { transition: box-shadow .28s var(--ease-tide), transform .28s var(--ease-tide); }
  .metrics .lit .tokens span {
    --side: color-mix(in srgb, var(--tone) 60%, #09284c);
    transform: translateY(-2px);
    box-shadow: inset 0 1px #ffffff65, 0 1px var(--side), 0 2px var(--side), 0 3px var(--side), 0 6px 5px -2px #153d654d;
  }
  .metrics :is(.lit, :focus-visible) .metric-icon { box-shadow: 0 6px 10px -5px #19599855; }
}
@media (min-width: 1100px) { .metrics { grid-template-columns: 1fr 1.5fr 1.2fr 1fr; } }
@container (min-width: 1050px) { .metric { grid-template-columns: auto minmax(0, 1fr); } }
</style>
