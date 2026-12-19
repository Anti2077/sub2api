<template>
  <div class="activity">
    <div class="filters">
      <div class="range" role="group" :aria-label="t('dashboard.timeRange')">
        <DateRangePicker
          :start-date="startDate"
          :end-date="endDate"
          @update:start-date="$emit('update:startDate', $event)"
          @update:end-date="$emit('update:endDate', $event)"
        />
      </div>
      <span class="text-sm">{{ t('dashboard.rangeScope') }}</span>
    </div>
    <section class="dash-panel trend" aria-labelledby="trend-heading">
      <header class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="trend-heading" class="dash-heading">{{ t('dashboard.lens.trend') }}</h2>
        <div class="resolution" role="group" :aria-label="t('dashboard.granularity')">
          <button
            v-for="unit in units"
            :key="unit"
            type="button"
            :aria-pressed="granularity === unit"
            @click="$emit('update:granularity', unit)"
          >{{ t(`dashboard.${unit}`) }}</button>
        </div>
      </header>
      <p v-if="loading" role="status" class="empty">{{ t('common.loading') }}</p>
      <DashboardNotice v-else-if="trendFailed" class="mt-5" :message="t('dashboard.trendFailed')" @retry="$emit('retryTrend')" />
      <DashboardTrend v-else-if="trend.length" v-model:metric="metric" :points="trend" />
      <p v-else role="status" class="empty">{{ t('dashboard.noDataAvailable') }}</p>
    </section>
    <slot />
    <section class="dash-panel distribution tide-number" aria-labelledby="distribution-heading">
      <h2 id="distribution-heading" class="dash-heading">{{ t('dashboard.modelDistribution') }}</h2>
      <p v-if="modelsLoading" role="status" class="empty">{{ t('common.loading') }}</p>
      <DashboardNotice v-else-if="modelsFailed" class="mt-4" :message="t('dashboard.modelsFailed')" @retry="$emit('retryModels')" />
      <ModelOrbit v-else-if="models.length" v-model:metric="metric" :models="models" />
      <p v-else role="status" class="empty">{{ t('dashboard.noDataAvailable') }}</p>
    </section>
  </div>
</template>

<script setup lang="ts">
import ModelOrbit from './ModelOrbit.vue'
import { ref } from 'vue'
import type { UsageMetric } from './usageLens'
import { useI18n } from 'vue-i18n'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import DashboardNotice from './DashboardNotice.vue'
import DashboardTrend from './DashboardTrend.vue'

const units = ['day', 'hour'] as const
const metric = ref<UsageMetric>('total_tokens')
type Unit = typeof units[number]
defineProps<{
  loading: boolean
  modelsLoading: boolean
  trendFailed: boolean
  modelsFailed: boolean
  startDate: string
  endDate: string
  granularity: Unit
  trend: TrendDataPoint[]
  models: ModelStat[]
}>()
defineEmits<{
  'update:startDate': [date: string]
  'update:endDate': [date: string]
  'update:granularity': [unit: Unit]
  retryTrend: []
  retryModels: []
}>()
const { t } = useI18n()
</script>

<style scoped>
.activity { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--panel-space); }
.filters { display: flex; gap: .5rem 1rem; flex-wrap: wrap; align-items: center; color: var(--muted); }
.range { max-width: 100%; }
.range :deep(.date-picker-trigger) { color: var(--ink); background: var(--panel); min-height: 2.75rem; border-color: var(--field-line); }
.range :deep(.date-picker-dropdown) { min-width: 0; width: min(22rem, 100cqi); }
.resolution { display: inline-flex; background: var(--well); padding: .1875rem; border-radius: var(--control-radius); }
.resolution button { color: var(--muted); font-size: .8125rem; min-height: 2.5rem; padding: .25rem .875rem; border-radius: .5rem; }
.resolution button[aria-pressed='true'] { background: var(--panel); color: var(--link); font-weight: 650; box-shadow: var(--panel-shadow); }
.empty { display: grid; place-items: center; color: var(--muted); font-size: .875rem; min-height: 7rem; }
.trend .empty { min-height: 15rem; }
@container (min-width: 56rem) {
  .activity { grid-template-columns: minmax(0, 1.35fr) minmax(22rem, 1fr); align-items: start; }
  .filters { grid-column: 1 / -1; }
  .trend, .distribution { grid-column: 1; }
  .activity > :nth-child(3) { grid-column: 2; grid-row: 2 / span 2; }
}
@container (max-width: 23rem) {
  .range :deep(.date-picker-custom) { flex-direction: column; align-items: stretch; }
  .range :deep(.date-picker-separator) { display: none; }
}
</style>
