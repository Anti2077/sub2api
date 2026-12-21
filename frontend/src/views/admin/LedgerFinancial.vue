<script setup lang="ts">
import { computed, ref, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { money, type Financial } from '@/api/admin/ledger'

const props = defineProps<{ report: Financial | null; version?: string; allowed: boolean }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const names = {
  recognized_revenue: ['收入', 'Revenue'], actual_cost: ['成本', 'Cost'],
  gross_profit: ['毛利', 'Gross profit'], operating_expense: ['经营费用', 'Expenses'],
  operating_profit: ['经营利润', 'Operating profit']
}
type Metric = keyof typeof names
const reasons: Record<string, string[]> = {
  financial_cutover_not_initialized: ['财务切换未初始化', 'Cutover not initialized'],
  shadow_policy_not_adopted: ['试算政策未正式采用', 'Trial policy not adopted'],
  historical_and_uncaptured_activity_not_reconciled: ['历史和漏采业务未核对', 'Historical and uncaptured activity unreconciled'],
  subscription_period_revenue_not_reconciled: ['订阅期间收入未核对', 'Subscription revenue unreconciled'],
  benefit_revenue_not_reconciled: ['权益收入未核对', 'Benefit revenue unreconciled'],
  payment_refund_fx_not_reconciled: ['支付、退款和汇率未核对', 'Payments, refunds and FX unreconciled'],
  recorded_expenses_not_complete_accounts: ['费用仅含已登记项', 'Recorded expenses only'],
  financial_detail_limit_exceeded_narrow_period: ['明细超限，请缩小期间', 'Detail limit exceeded. Narrow the period.']
}
const choose = (pair: string[]) => pair[zh.value ? 0 : 1]
const unknown = computed(() => zh.value ? '待核' : 'Unknown')
type Amount = Parameters<typeof money>[0]
const format = (value?: Amount) => value ? money(value, unknown.value, unknown.value, unknown.value) : unknown.value
function coverage(key: Metric) {
  const c = props.report?.[key]?.coverage
  return c?.status === 'known' && /^\d+$/.test(c.numerator) && /^\d+$/.test(c.denominator)
    ? c.numerator + ' / ' + c.denominator : unknown.value
}
type Entry = Amount & { entry_id: string; metric: Metric; source_id: string; recognized_at: string; reversal_of?: string }
const selected = ref<Metric>()
const items = ref<Entry[]>([])
const cursor = ref('')
const busy = ref(false)
const error = ref('')
let controller: AbortController | undefined
function reset() {
  controller?.abort()
  selected.value = undefined
  items.value = []
  cursor.value = error.value = ''
  busy.value = false
}
watch(() => [props.version, props.allowed, props.report], reset)
onBeforeUnmount(reset)
async function load(metric: Metric, next = false) {
  if (!props.allowed || !props.version || !props.report?.entries_available || busy.value) return
  if (!next) reset()
  selected.value = metric
  const { signal } = controller = new AbortController()
  busy.value = true
  error.value = ''
  const params = new URLSearchParams({ version: props.version, metric })
  if (next) params.set('cursor', cursor.value)
  try {
    const { data } = await apiClient.get('/admin/operating-ledger/financial-entries', { params, signal })
    if (signal.aborted) return
    const page = data?.result
    if (!props.report.policy_version || page?.report_version !== props.version || page.metric !== metric ||
        page.policy_version !== props.report.policy_version || !Array.isArray(page.items)) throw new Error()
    items.value = page.items
    cursor.value = page.next_cursor || ''
  } catch (e) {
    if (signal.aborted) return
    const err = e as { status?: number; reason?: string; code?: string }
    const code = err.reason || err.code
    if (err.status === 403) { items.value = []; cursor.value = '' }
    error.value = err.status === 403 ? choose(['无明细权限', 'Access denied'])
      : code === 'LEDGER_REPORT_FEATURE_UNAVAILABLE' ? choose(['旧版快照无试算明细', 'No details in this older snapshot'])
      : code === 'LEDGER_FINANCIAL_DETAILS_UNAVAILABLE' ? choose(reasons.financial_detail_limit_exceeded_narrow_period)
      : choose(['读取失败，请重试', 'Could not load details. Retry.'])
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
</script>
<template>
  <section class="card space-y-3 break-words p-5" data-financial>
    <h2 class="font-semibold">{{ zh ? '月度试算 · 全站收入和利润待核' : 'Monthly estimates · Site totals unverified' }}</h2>
    <p v-if="!report">{{ zh ? '此版本未提供试算，未补入当前数据' : 'No estimates in this snapshot. Live data excluded.' }}</p>
    <template v-else>
      <p>{{ zh ? '已知收入减全部已知整笔成本得到毛利小计，再减已登记费用得到经营利润小计。覆盖按笔数计算，全部捕获请求均已核对也不代表全站账目完整。' : 'Gross subtotal deducts all known request costs from known revenue. Operating subtotal also deducts recorded expenses. Full captured counts do not establish complete accounts.' }}</p>
      <p v-if="report.entries_available === false" role="status">{{ choose(reasons.financial_detail_limit_exceeded_narrow_period) }}</p>
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <article v-for="(label,key) in names" :key="key" class="min-w-0 rounded-lg border p-3">
          {{ choose(label) }} · {{ zh ? '已知小计' : 'Known subtotal' }}
          <strong class="block break-all text-xl">{{ report.entries_available === false ? unknown : format(report[key]?.known_subtotal) }}</strong>
          <p class="text-sm">{{ key === 'operating_expense' ? choose(['登记费用行','Recorded expense rows']) :
            key.endsWith('profit') ? choose(['双侧已知 / 捕获请求','Paired / captured requests']) : choose(['已知 / 捕获请求','Known / captured requests']) }}
            {{ report.entries_available === false ? unknown : coverage(key) }}</p>
          <button v-if="allowed && version && report.entries_available === true && report[key]" class="btn mt-2" :disabled="busy"
            :aria-pressed="selected === key" @click="load(key)">{{ choose(label) }}{{ zh ? '明细' : ' details' }}</button>
        </article>
      </div>
      <div v-if="selected" class="space-y-2">
        <h3>{{ choose(names[selected]) }} · {{ version }}</h3>
        <p v-if="busy" role="status">{{ zh ? '读取中…' : 'Loading…' }}</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <p v-else-if="!busy && !items.length">{{ zh ? '此版本无明细行' : 'No rows in this version' }}</p>
        <ul class="max-h-80 overflow-auto">
          <li v-for="item in items" :key="item.entry_id" class="break-all border-b py-2">
            {{ names[item.metric] ? choose(names[item.metric]) : item.metric }} · {{ item.source_id }} · {{ item.recognized_at }}
            <strong>{{ format(item) }}</strong>
            <span v-if="item.reversal_of">{{ zh ? '冲销' : 'Reverses' }} {{ item.reversal_of }}</span>
          </li>
        </ul>
        <button v-if="cursor" class="btn" :disabled="busy" @click="load(selected,true)">{{ zh ? '下一页' : 'Next' }}</button>
        <button class="btn" @click="reset">{{ zh ? '关闭明细' : 'Close details' }}</button>
      </div>
      <details>
        <summary class="cursor-pointer">{{ zh ? '试算政策与待核原因' : 'Policy and unresolved items' }}</summary>
        <p class="break-all">{{ report.policy_version || unknown }} · {{ report.cutover?.status === 'not_initialized' ? choose(['未切换','Not activated']) : unknown }}
          · {{ report.cutover?.opening_reconciled === false ? choose(['期初未核对','Opening unreconciled']) : unknown }}
          · {{ zh ? '生效时间' : 'Effective' }} {{ report.cutover?.effective_at || unknown }}</p>
        <ul><li v-for="reason in report.blocked_reasons" :key="reason">{{ reasons[reason] ? choose(reasons[reason]) : reason }}</li></ul>
      </details>
    </template>
  </section>
</template>
