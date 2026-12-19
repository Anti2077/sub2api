<template>
  <DistributionPanel kind="endpoint" :title="title || t('usage.endpointDistribution')" :rows="rows"
    :loading="loading" :show-account-cost="showAccountCost" :show-metric-toggle="showMetricToggle"
    :metric="metric" @update:metric="emit('update:metric', $event)">
    <ChartSwitch v-if="showSourceToggle" :label="t('admin.dashboard.chartSource')" :model-value="source"
      :options="sources" @update:model-value="emit('update:source', $event)" />
  </DistributionPanel>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EndpointStat } from '@/types'
import type { UserBreakdownParams } from '@/api/admin/dashboard'
import type { DistributionMetric } from './usageChart'
import ChartSwitch from './ChartSwitch.vue'
import DistributionPanel from './DistributionPanel.vue'

type EndpointSource = 'inbound' | 'upstream' | 'path'
const { t } = useI18n()
const props = withDefaults(defineProps<{
  endpointStats: EndpointStat[]
  upstreamEndpointStats?: EndpointStat[]
  endpointPathStats?: EndpointStat[]
  loading?: boolean
  title?: string
  metric?: DistributionMetric
  source?: EndpointSource
  showMetricToggle?: boolean
  showSourceToggle?: boolean
  enableBreakdown?: boolean
  showAccountCost?: boolean
  startDate?: string
  endDate?: string
  filters?: UserBreakdownParams
}>(), { metric: 'tokens', source: 'inbound', enableBreakdown: true, showAccountCost: true })
const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
  'update:source': [value: EndpointSource]
}>()
const sources = computed(() => (['inbound', 'upstream', 'path'] as const).map(value => ({
  value, label: t(`usage.${value}`)
})))
const rows = computed(() => {
  const entries = { inbound: props.endpointStats, upstream: props.upstreamEndpointStats, path: props.endpointPathStats }
  return (entries[props.source] ?? []).map(item => ({
    ...item,
    id: item.endpoint,
    name: item.endpoint,
    query: props.enableBreakdown ? {
      ...props.filters, start_date: props.startDate, end_date: props.endDate,
      endpoint: item.endpoint, endpoint_type: props.source
    } : undefined
  }))
})
</script>
