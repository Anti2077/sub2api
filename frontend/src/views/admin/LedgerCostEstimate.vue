<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { displayAmount, type CostEstimate } from '@/api/admin/costEstimate'

const props = defineProps<{ estimate: CostEstimate; monthly?: boolean }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const say = (cn: string, en: string) => zh.value ? cn : en
const count = (v?: string) => typeof v === 'string' && /^\d+$/.test(v) ? v : null
const labels = computed<Record<string, string>>(() => ({
  image_multiplier: say('图片成本倍率', 'Image cost multiplier'),
  account_rate_multiplier: say('账号成本倍率', 'Account cost multiplier'),
  missing_multiplier: say('倍率缺失', 'Missing multiplier'),
  unverified_multiplier: say('倍率待确认', 'Unverified multiplier'),
  history_unavailable: say('没有可用的历史价格快照','Historical pricing unavailable'),
  usage_pricing: say('请求标准费用 × 账号成本倍率','Standard cost × account multiplier'),
  missing_fx_rate: say('缺少汇率', 'Missing FX rate'),
  no_exchange_rate_with_source_and_observed_at: say('缺少可核实来源和时间的汇率', 'No rate with verified source and time'),
  'image_usage_multiplier_is_1_or_missing; verify manually': say('图片成本倍率为 1 或缺失，请人工核对', 'Image multiplier is 1 or missing. Review required.'),
  fx_rate: say('汇率', 'FX rate')
}))
const observedAt = computed(() => props.estimate.fx ? new Date(props.estimate.fx.observed_at)
  .toLocaleString(zh.value ? 'zh-CN' : 'en-US', { timeZone:'Asia/Shanghai' }) : '')
</script>

<template>
  <section class="card space-y-3 p-4" :data-test="monthly ? 'monthly-cost' : 'summary-cost'">
    <header class="flex flex-wrap items-center gap-2">
      <h2 class="font-semibold">{{ monthly ? say('月报预估成本','Monthly estimated cost') : say('汇总预估成本','Summary estimated cost') }}</h2>
      <span class="rounded-md bg-blue-50 px-2 py-1 text-xs text-blue-800 dark:bg-blue-950 dark:text-blue-200">
        {{ say('仅供估算 · 不计入凭证成本','Estimate only · excluded from evidenced costs') }}
      </span>
    </header>
    <p class="break-all text-xs" v-if="estimate.version">{{ say('报告版本','Report version') }} · {{ estimate.version }}</p>
    <p v-if="count(estimate.requestCount)" class="text-sm">{{ say('请求数','Requests') }} · {{ estimate.requestCount }}</p>
    <div v-for="(row,i) in estimate.rows" :key="i" class="space-y-1 break-words">
      <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <strong class="break-all text-xl tabular-nums">
          {{ ((['known','partial','estimated'].includes(row.status) || (row.status === 'pending' && row.reason === 'image_account_multiplier_review_required')) && displayAmount(row.amount, row.currency)) || row.currency + ' · ' + say('待核','Unverified') }}
        </strong>
        <span v-if="row.status === 'pending' && row.reason === 'image_account_multiplier_review_required'" class="text-amber-900 dark:text-amber-200">
          {{ say('暂估 · 图片成本倍率待核','Provisional · review image multiplier') }}
        </span>
        <span v-if="row.status === 'partial'">{{ say('已覆盖部分','Partial coverage') }}</span>
        <span v-if="count(row.estimated_requests) && count(row.total_requests)" class="text-sm">
          {{ say('已估算请求','Requests estimated') }} {{ row.estimated_requests }} / {{ row.total_requests }}
        </span>
      </div>
      <p v-if="row.methodology" class="text-xs">{{ labels[row.methodology] || row.methodology }}</p>
    </div>
    <p v-if="estimate.cny" class="break-all font-medium tabular-nums">{{ say('人民币合计','Total in CNY') }} {{ estimate.cny }}</p>
    <p v-else class="text-sm">{{ say('人民币折算待核','CNY conversion pending') }} {{ labels[estimate.reason] || estimate.reason }}</p>
    <p v-if="estimate.fx" class="break-all text-xs">{{ say('美元兑人民币','USD to CNY') }} {{ estimate.fx.rate }} · {{ estimate.fx.source }} · {{ observedAt }} UTC+8</p>
    <details v-if="estimate.pending.length">
        <summary class="cursor-pointer text-sm font-medium text-amber-900 dark:text-amber-200">
          {{ say('待核事项','Items to review') }} · {{ estimate.pending.length }}
        </summary>
        <ul class="mt-2 space-y-2 text-sm">
          <li v-for="(item,j) in estimate.pending" :key="j" class="space-y-1 rounded-lg bg-gray-50 p-3 dark:bg-gray-800">
            <strong class="break-all">{{ item.account_name || say('账号待核','Unknown account') }}</strong>
            <p>{{ labels[item.reason] || item.reason }} <span v-if="count(item.affected_requests)">· {{ item.affected_requests }} {{ say('次请求','requests') }}</span></p>
            <p v-if="item.currency && displayAmount(item.estimated_cost,item.currency)">{{ say('涉及估算额','Affected estimate') }} {{ displayAmount(item.estimated_cost,item.currency) }}</p>
            <p v-if="Array.isArray(item.required_fields) && item.required_fields.length">{{ say('需补录','Required') }} · {{ item.required_fields.map(key => labels[key] || key).join(' / ') }}</p>
          </li>
        </ul>
    </details>
    <p class="text-xs text-gray-600 dark:text-gray-300">{{ say('按每次请求的标准费用 × 账号成本倍率，倍率缺失时按 1 估算，再按原币种汇总。月报和汇总不相加。','Standard cost × account multiplier per request (missing multiplier defaults to 1), grouped by currency. Do not add the two reports.') }}</p>
  </section>
</template>
