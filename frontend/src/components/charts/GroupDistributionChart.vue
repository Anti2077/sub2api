<template>
  <DistributionPanel kind="group" :title="t('admin.dashboard.groupDistribution')" :rows="rows"
    :loading="loading" :show-account-cost="showAccountCost" :show-metric-toggle="showMetricToggle"
    :metric="metric" @update:metric="emit('update:metric', $event)" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GroupStat } from '@/types'
import type { UserBreakdownParams } from '@/api/admin/dashboard'
import type { DistributionMetric } from './usageChart'
import DistributionPanel from './DistributionPanel.vue'

const { t } = useI18n()
const props = withDefaults(defineProps<{
  groupStats: GroupStat[]
  loading?: boolean
  metric?: DistributionMetric
  showMetricToggle?: boolean
  enableBreakdown?: boolean
  showAccountCost?: boolean
  startDate?: string
  endDate?: string
  filters?: UserBreakdownParams
}>(), { metric: 'tokens', enableBreakdown: true, showAccountCost: true })
const emit = defineEmits<{ 'update:metric': [value: DistributionMetric] }>()

const rows = computed(() => props.groupStats.map(group => ({
  ...group,
  id: group.group_id,
  name: group.group_name || t('admin.dashboard.noGroup'),
  query: props.enableBreakdown && group.group_id > 0 ? {
    ...props.filters, start_date: props.startDate, end_date: props.endDate, group_id: group.group_id
  } : undefined
})))
</script>
