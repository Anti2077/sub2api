<template>
  <DistributionPanel :kind="ranking ? 'ranking' : 'model'" :rows="ranking ? ranked : rows"
    :title="t(ranking ? 'admin.dashboard.spendingRankingTitle' : 'admin.dashboard.modelDistribution')"
    :loading="ranking ? rankingLoading : loading" :failed="ranking && rankingError"
    :show-account-cost="showAccountCost" :show-metric-toggle="showMetricToggle && !ranking"
    :metric="ranking ? 'actual_cost' : metric" @update:metric="emit('update:metric', $event)"
    @ranking-click="emit('ranking-click', $event)">
    <ChartSwitch v-if="enableRankingView" v-model="view" :label="t('dashboard.analysis')" :options="views" />
    <ChartSwitch v-if="showSourceToggle && !ranking" :label="t('admin.dashboard.chartSource')" :model-value="source"
      :options="sources" @update:model-value="emit('update:source', $event)" />
  </DistributionPanel>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ModelStat, UserSpendingRankingItem } from '@/types'
import type { UserBreakdownParams } from '@/api/admin/dashboard'
import { finite, type DistributionMetric, type DistributionRow } from './usageChart'
import ChartSwitch from './ChartSwitch.vue'
import DistributionPanel from './DistributionPanel.vue'

type ModelSource = 'requested' | 'upstream' | 'mapping'
const { t } = useI18n()
const props = withDefaults(defineProps<{
  modelStats: ModelStat[]
  upstreamModelStats?: ModelStat[]
  mappingModelStats?: ModelStat[]
  source?: ModelSource
  enableRankingView?: boolean
  rankingItems?: UserSpendingRankingItem[]
  rankingTotalActualCost?: number
  rankingTotalRequests?: number
  rankingTotalTokens?: number
  loading?: boolean
  metric?: DistributionMetric
  showSourceToggle?: boolean
  showMetricToggle?: boolean
  enableBreakdown?: boolean
  showAccountCost?: boolean
  rankingLoading?: boolean
  rankingError?: boolean
  startDate?: string
  endDate?: string
  filters?: UserBreakdownParams
}>(), {
  source: 'requested', metric: 'tokens', enableBreakdown: true, showAccountCost: true,
  rankingItems: () => [], rankingTotalActualCost: 0, rankingTotalRequests: 0, rankingTotalTokens: 0
})
const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
  'update:source': [value: ModelSource]
  'ranking-click': [item: UserSpendingRankingItem]
}>()
const view = ref<'model' | 'ranking'>('model')
const ranking = computed(() => props.enableRankingView && view.value === 'ranking')
const views = computed(() => [
  { value: 'model' as const, label: t('admin.dashboard.viewModelDistribution') },
  { value: 'ranking' as const, label: t('admin.dashboard.viewSpendingRanking') }
])
const sources = computed(() => [
  { value: 'requested' as const, label: t('usage.requestedModel') },
  { value: 'upstream' as const, label: t('usage.upstreamModel') },
  { value: 'mapping' as const, label: t('usage.mapping') }
])
const rows = computed(() => {
  const entries = { requested: props.modelStats, upstream: props.upstreamModelStats, mapping: props.mappingModelStats }
  return (entries[props.source] ?? []).map(item => ({
    ...item,
    id: item.model,
    name: item.model,
    query: props.enableBreakdown ? {
      ...props.filters, start_date: props.startDate, end_date: props.endDate,
      model: item.model, model_source: props.source
    } : undefined
  }))
})
const ranked = computed<DistributionRow[]>(() => {
  const result: DistributionRow[] = props.rankingItems.map(user => ({
    id: user.user_id, user, requests: user.requests, total_tokens: user.tokens, actual_cost: user.actual_cost,
    name: user.username?.trim() || user.email?.trim() || t('admin.redeem.userPrefix', { id: user.user_id })
  }))
  if (!result.length) return []
  const remaining = (total: number, key: 'requests' | 'tokens' | 'actual_cost') =>
    Math.max(0, total - props.rankingItems.reduce((sum, user) => sum + finite(user[key]), 0))
  const spend = remaining(props.rankingTotalActualCost, 'actual_cost')
  const requests = remaining(props.rankingTotalRequests, 'requests')
  const count = remaining(props.rankingTotalTokens, 'tokens')
  if (spend > .000001 || requests > 0 || count > 0) {
    result.push({ id: 'others', name: t('admin.dashboard.spendingRankingOther'), other: true,
      total_tokens: count, requests, actual_cost: spend })
  }
  return result
})
</script>
