<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { money, type readMonth } from '@/api/admin/ledger'
import LedgerCharts from './LedgerCharts.vue'

const props = defineProps<{ report: Awaited<ReturnType<typeof readMonth>> }>()
const { locale } = useI18n()
const say = (cn: string, en: string) => locale.value.startsWith('zh') ? cn : en
const cards = computed(() => {
  const { totals, monetary, row, financial, requests } = props.report
  const cash = totals ?? (monetary ? row : undefined)
  const known = financial?.entries_available === false ? undefined : financial
  const metrics: [string, Parameters<typeof money>[0] | undefined][] = [
    [say('经营利润 · 已知小计','Operating profit · partial'), known?.operating_profit?.known_subtotal],
    [say('本月实收','Cash in'), cash?.cash_in],
    [say('消费对应收入','Recognized revenue'), known?.recognized_revenue?.known_subtotal],
    [say('上游成本','Upstream cost'), known?.actual_cost?.known_subtotal ?? requests.costs?.known_cost],
    [say('运营费用','Expenses'), cash?.operating_expense ?? known?.operating_expense?.known_subtotal]
  ]
  return metrics.map(([label, value]) => ({
    numeric: value?.currency === 'CNY' && money(value, '', '', '') && Number.isFinite(Number(value.amount))
      ? Number(value.amount) : null,
    label, amount: value ? money(value, say('待核','Unknown'), say('待处理','Pending'), say('不适用','N/A')).replace(/(\.\d{2}\d*?)0+$/, '$1') : say('待核','Unknown')
  }))
})
</script>

<template>
  <div class="grid grid-cols-2 gap-3 lg:grid-cols-6">
    <article v-for="(card,index) in cards" :key="index" class="card flex min-w-0 flex-col justify-between gap-2 p-4"
      :class="!index ? 'col-span-2 !bg-gradient-to-br from-blue-700 to-indigo-700 !text-white' : ''">
      <span class="text-sm">{{ card.label }}</span>
      <strong class="break-all font-semibold tabular-nums" :class="index ? 'text-xl' : 'text-3xl'">{{ card.amount }}</strong>
    </article>
  </div>
  <div class="flex flex-wrap justify-between gap-2 text-sm text-gray-600 dark:text-gray-300">
    <span>{{ say('仅含已知数据，收款不等于利润。','Partial figures. Cash is not profit.') }}</span>
    <span v-if="report.requests.costs">{{ say('成本待核请求','Unpriced requests') }} · {{ report.requests.costs.unknown_requests ?? '—' }}</span>
    <span>{{ report.totals ? say('月报截至','Monthly report as of') : say('数据截至','As of') }} {{ Number.isFinite(Date.parse(report.row.as_of)) ? new Date(report.row.as_of).toLocaleString(locale,{timeZone:'Asia/Shanghai'}) + " UTC+8" : say("待核","Unknown") }}</span>
  </div>
  <slot />
  <LedgerCharts :cards="cards" :costs="report.requests.costs" />
</template>
