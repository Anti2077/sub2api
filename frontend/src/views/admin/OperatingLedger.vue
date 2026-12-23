<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import LedgerFinancial from './LedgerFinancial.vue'
import LedgerHistory from './LedgerHistory.vue'
import LedgerWrite from './LedgerWrite.vue'
import LedgerOverview from './LedgerOverview.vue'
import LunaPool from './LunaPool.vue'
import OwnerRules from './OwnerRules.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { evidenceKeys, metrics, money, readMonth } from '@/api/admin/ledger'

const { locale, t } = useI18n()
const copy = computed(() => locale.value.startsWith('zh') ? {
  month: '月份 · 北京时间', retry: '重试', refresh: '刷新', loading: '正在读取月报…',
  denied: '没有经营核算读取权限', failed: '月报读取失败', invalid: '请选择有效月份',
  unknown: '待核', pending: '待处理', na: '不适用', queue: '待处理钱包事件（全部月份）',
  info: '账本尚未初始化，币种与汇率待核。仅统计留存日志内按 API Key 和请求 ID 去重的请求。',
  count: '日志观测请求', coverage: '请求核算覆盖', empty: '本月暂无观测请求',
  names: ['已配对毛利', '已确认收入', '实际成本', '运营费用', '现金流入', '现金流出'],
  readonly: '只读 · 售码实收与补账暂未开放', stamp: '数据截至'
} : {
  month: 'Month · Beijing time', retry: 'Retry', refresh: 'Refresh', loading: 'Loading report…',
  denied: 'Ledger read access required', failed: 'Could not load report', invalid: 'Choose a valid month',
  unknown: 'Unverified', pending: 'Pending', na: 'N/A', queue: 'Pending wallet events · all months',
  info: 'Ledger uninitialized. Currency and rates unverified. Retained logs only, deduplicated by API key and request ID.',
  count: 'Observed requests', coverage: 'Request coverage', empty: 'No requests observed this month',
  names: ['Paired margin', 'Recognized revenue', 'Actual cost', 'Operating expenses', 'Cash in', 'Cash out'],
  readonly: 'Read only · Sales and reconciliation unavailable', stamp: 'As of'
})
const month = ref(new Date(Date.now() + 28800000).toISOString().slice(0, 7))
const runtimeLabels: Record<string,string> = {inactive:'未启用',active:'运行中',paused:'已暂停'}
const version = ref('')
const draft = ref('')
watch(month,()=>{version.value='';draft.value=''})
const refresh = ref(0)
const panel = ref<'suppliers' | 'customers' | 'expense'>()
const locked = ref(false)
const notice = ref('')
const zh = computed(() => locale.value.startsWith('zh'))
const actions = computed(() => {
  const cap = version.value ? undefined : result.value?.cap
  return ([
    ['suppliers','supplier_pricing','ledger:evidence','上游计价','Upstream pricing'],
    ['customers','courtesy_accounts','ledger:evidence','人情账号','Courtesy accounts'],
    ['expense','expenses','ledger:expense','记一笔支出','Add expense']
  ] as const).filter(([,flag,permission]) => cap?.features[flag] === true && cap.permissions.includes(permission))
})
function saved() {
  locked.value = false
  panel.value = undefined
  notice.value = zh.value ? '已保存' : 'Saved'
  refresh.value++
}
watch([month,version], () => { panel.value = undefined; notice.value = '' })
const result = ref<Awaited<ReturnType<typeof readMonth>>>()
const error = ref<'denied' | 'failed' | 'invalid'>()
const coverage = computed(() => result.value?.row.completeness.requests)
watch([month, refresh, version], async ([selected], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  result.value = undefined
  error.value = undefined
  try {
    const data = await readMonth(selected, controller.signal, version.value || undefined)
    if (!controller.signal.aborted) result.value = data
  } catch (e) {
    if (controller.signal.aborted) return
    const status = (e as { status?: number })?.status
    error.value = status === 403 ? 'denied' : status === 400 || e instanceof RangeError ? 'invalid' : 'failed'
  }
}, { immediate: true })
</script>

<template>
  <AppLayout>
    <section class="space-y-4 text-gray-900 dark:text-gray-100">
      <header class="flex flex-wrap items-center gap-3">
        <h1 class="mr-auto text-xl font-semibold">{{ t('nav.ledger') }}</h1>
        <label class="text-sm">{{ copy.month }}
          <input v-model="month" type="month" :disabled="locked" class="input max-w-full dark:[color-scheme:dark]" />
        </label>
        <button class="btn btn-primary" :disabled="locked || (!error && !result)" @click="refresh++">
          {{ error ? copy.retry : copy.refresh }}
        </button>
      </header>
      <p v-if="notice" role="status">{{ notice }}</p>
      <LedgerOverview v-if="result && !version" :report="result">
      <div class="flex flex-wrap gap-2">
        <a v-if="result.cap?.permissions.includes('ledger:batches') && !locked" class="btn btn-primary" href="/admin/redeem#generate">
          {{ zh ? '去发兑换码' : 'Redeem codes' }} ↗
        </a>
        <button v-for="action in actions" :key="action[0]" :disabled="locked"
          class="btn btn-secondary aria-pressed:ring-2 aria-pressed:ring-blue-500" :aria-pressed="panel === action[0]"
          @click="panel = panel === action[0] ? undefined : action[0]; notice = ''">{{ zh ? action[3] : action[4] }}</button>
      </div>
      <template v-if="actions.some(action => action[0] === panel)">
        <LedgerWrite v-if="panel === 'expense'" quick :cap="result.cap" @saved="saved" @lock="locked = $event" />
        <OwnerRules v-else-if="panel" :key="panel" :kind="panel" @saved="saved" @lock="locked = $event" />
      </template>
      <LunaPool v-if="result.cap?.permissions.includes('ledger:evidence')" :inert="locked || undefined" />
      </LedgerOverview>
      <details v-if="result?.immutable || version" :open="!!version" :inert="locked || undefined">
        <summary class="cursor-pointer text-sm">{{ zh ? '历史月报版本' : 'Report snapshots' }}</summary>
      <form class="mt-2 flex flex-wrap gap-2" @submit.prevent="version=draft.trim();refresh++">
        <label>{{ locale.startsWith('zh')?'历史月报版本':'Report version' }}<input v-model="draft" class="input" required placeholder="UUID" /></label>
        <button class="btn">{{ locale.startsWith('zh')?'读取快照':'Load snapshot' }}</button>
        <button v-if="version" type="button" class="btn" @click="version='';draft=''">{{ locale.startsWith('zh')?'返回最新':'Latest' }}</button>
      </form>
      </details>
      <p v-if="error" role="alert">{{ copy[error] }}</p>
      <p v-else-if="!result" role="status">{{ copy.loading }}</p>
      <template v-else>
        <details class="card space-y-4 p-4" :open="!!version">
          <summary class="cursor-pointer font-medium">{{ zh ? '利润明细与数据覆盖' : 'Profit breakdown and coverage' }}</summary>
          <LedgerFinancial v-if="result.financial !== undefined" :key="result.reportVersion" :report="result.financial" :version="result.reportVersion" :allowed="result.detailsAllowed" />
        <p v-if="version && result.totals" role="note">{{ locale.startsWith('zh') ? '历史快照仅含已登记小计，不能据此确认完整利润。' : 'Historical recorded subtotals only. Full profit remains unverified.' }}</p>
        <div v-if="!version" class="rounded-2xl bg-blue-50 p-5 text-blue-950 dark:bg-blue-950 dark:text-blue-100">
          <p class="text-sm">{{ result.totals ? (locale.startsWith('zh') ? '仅含已登记的现金与费用小计，收入、成本和毛利待核' : 'Recorded cash and expense subtotals only. Revenue, cost and margin unverified.') : copy.readonly }}</p>
          <div class="my-4 grid gap-4 sm:grid-cols-3">
            <div>{{ copy.count }}<strong class="block break-all text-3xl">{{ result.row.observed_request_count }}</strong></div>
            <div>{{ copy.coverage }}<strong class="block text-2xl">{{ coverage?.status === 'known' ? coverage.numerator + ' / ' + coverage.denominator : coverage?.status === 'not_applicable' ? copy.na : copy.unknown }}</strong></div>
            <div>{{ copy.queue }}<strong class="block text-2xl">{{ result.row.pending_count ?? copy.unknown }}</strong></div>
          </div>
          <p v-if="result.row.observed_request_count === '0'">{{ copy.empty }}</p>
          <p v-if="!result.monetary && !result.totals" class="text-sm">{{ copy.info }}</p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <article v-for="(key, index) in metrics" :key="key" class="card p-5">
            {{ copy.names[index] }}
            <strong class="mt-2 block break-all text-xl">{{ result.totals || result.monetary ? money((result.totals ?? result.row)[key], copy.unknown, copy.pending, copy.na) : copy.unknown }}</strong>
          </article>
        </div>
        <section v-if="result.runtimeEnabled || result.snapshot || version" class="card space-y-3 p-5">
          <h2>{{ locale.startsWith('zh') ? '钱包事件处理 · 完整净利润待核' : 'Wallet processing · Net profit unverified' }}</h2>
          <div v-for="item in (version ? ['snapshot'] as const : ['live','snapshot'] as const)" :key="item" class="break-all">
            <strong>{{ item==='live' ? (locale.startsWith('zh')?'实时状态':'Live') : (locale.startsWith('zh')?'月报快照':'Monthly snapshot') }}</strong>
            <template v-for="r in [result[item]]" :key="r?.version">
              <span v-if="!r"> {{ copy.unknown }}</span>
              <template v-else>
                {{ locale.startsWith('zh') ? runtimeLabels[r.status] ?? copy.unknown : r.status }} · v{{ r.version }}
                <p>{{ locale.startsWith('zh')?'积压事件 / 积压钱包 / 失败钱包':'Pending events / Pending wallets / Failed wallets' }} {{ r.pending_events ?? copy.unknown }} / {{ r.pending_wallets ?? copy.unknown }} / {{ r.failed_wallets ?? copy.unknown }}</p>
                <p>{{ locale.startsWith('zh')?'快照钱包数 · 启用 ID':'Wallet snapshots · Activation ID' }} {{ r.snapshot_wallets ?? copy.unknown }} · {{ r.activation_id ?? '—' }}</p>
              </template>
            </template>
          </div>
        </section>
        <section v-if="result.evidence" class="card space-y-3 p-5">
          <h2 class="font-semibold">{{ locale.startsWith('zh') ? '已配对消费片段 · 影子核算' : 'Matched consumption · Shadow ledger' }}</h2>
          <p>{{ locale.startsWith('zh') ? '仅统计已有凭证的部分。配对贡献不代表净利润。采购预付款随消费计入成本，不重复计入费用。' : 'Partial evidence only. Matched contribution excludes unmatched activity and is not net profit. Prepayments become cost on consumption.' }}</p>
          <dl class="grid gap-3 sm:grid-cols-2">
            <div v-for="(k,i) in evidenceKeys" :key="k">
              <dt>{{ (locale.startsWith('zh') ? ['凭证收入','凭证成本','配对收入','配对成本','配对贡献'] : ['Evidenced revenue','Evidenced cost','Matched revenue','Matched cost','Matched contribution'])[i] }}</dt>
              <dd class="break-all">{{ money(result.evidence[k]!,copy.unknown,copy.pending,copy.na) }}</dd>
            </div>
          </dl>
          <p>{{ locale.startsWith('zh')?'消费额度覆盖（已核 / 总计）':'Credit coverage (verified / total)' }}</p>
          <div v-for="(c,k) in result.evidence.coverage" :key="k" class="break-all">
            {{ locale.startsWith('zh') ? ({income:'收入',cost:'成本',paired:'配对'} as Record<string,string>)[k] ?? k : k }}
            {{ c.status==='known' && c.numerator != null && c.denominator != null ? c.numerator+' / '+c.denominator : c.status==='not_applicable'?copy.na:copy.unknown }}
          </div>
          <p>{{locale.startsWith('zh')?'未映射额度 / 非钱包请求 / 零钱包请求':'Unmapped credit / Non-wallet requests / Zero-wallet requests'}} · {{result.evidence.unmapped_request_credit ?? copy.unknown}} / {{result.evidence.non_wallet_request_count ?? copy.unknown}} / {{result.evidence.zero_wallet_request_count ?? copy.unknown}}</p>
          <p class="break-all">{{ locale.startsWith('zh') ? '消费片段数' : 'Allocations' }} {{ result.evidence.allocation_count ?? copy.unknown }} · {{ result.reportVersion }}</p>
        </section>
        <footer class="break-words text-xs">{{ copy.stamp }} {{ new Date(result.row.as_of).toLocaleString(locale, { timeZone: 'Asia/Shanghai' }) }} UTC+8 · ID {{ result.row.request_id }}</footer>
        </details>
      </template>
      <details v-if="result && !panel" class="space-y-3">
      <summary class="cursor-pointer text-sm">{{ zh ? '高级工具 · 对账与更正' : 'Advanced · Reconciliation and adjustments' }}</summary>
      <section v-if="result?.observations" class="card space-y-3 p-4">
        <h2 class="font-semibold">{{ locale.startsWith('zh') ? '支付到账观察（原币）' : 'Provider receipts by original currency' }}</h2>
        <p>{{ locale.startsWith('zh') ? '仅供核对，不与手工现金流入相加。人民币实付按含赠额的总到账额度分摊，活动赠额收入为零。币种缺失、非人民币、退款或重复来源的收入待核。' : 'For reconciliation only. Excluded from manual cash inflows. CNY paid is spread over all credited units including bonuses. Promotional grants earn zero. Missing or foreign currencies, refunds and duplicate sources remain unverified.' }}</p>
        <p v-if="!result.observations.length">{{ locale.startsWith('zh') ? '本月无支付观察记录' : 'No receipts observed this month' }}</p>
        <div v-for="group in result.observations" :key="group.currency ?? 'missing'" class="flex flex-wrap justify-between gap-2 border-t pt-2">
          <strong>{{ group.currency ?? (locale.startsWith('zh') ? '币种待核' : 'Unknown currency') }} {{ group.paid_amount }}</strong>
          <span>{{ group.order_count }} {{ locale.startsWith('zh') ? '笔 · 部分记录' : 'orders · partial records' }}</span>
        </div>
      </section>
      <section v-if="result?.requests?.contexts || result?.requests?.costs" class="card space-y-2 p-4">
        <p v-if="result.requests.contexts">{{ locale.startsWith('zh')?'请求来源 · 已记录 / 缺失':'Request sources · captured / missing' }} {{ result.requests.contexts.captured_contexts ?? copy.unknown }} / {{ result.requests.contexts.missing_contexts ?? copy.unknown }}</p>
        <div v-if="result.requests.contexts" class="grid gap-2 sm:grid-cols-2">
          <p>{{ locale.startsWith('zh') ? '订阅请求 / 缺少来源' : 'Subscription requests / missing source' }} · {{ result.requests.contexts.subscription_requests ?? copy.unknown }} / {{ result.requests.contexts.missing_subscription_source ?? copy.unknown }}</p>
          <p>{{ locale.startsWith('zh') ? '权益请求 / 缺少回执' : 'Benefit requests / missing receipt' }} · {{ result.requests.contexts.benefit_requests ?? copy.unknown }} / {{ result.requests.contexts.missing_reward_receipt ?? copy.unknown }}</p>
        </div>
        <p v-if="result.requests.costs">{{ locale.startsWith('zh')?'整笔成本 · 已知 / 待核请求':'Request costs · known / unknown' }} {{ result.requests.costs.known_requests ?? copy.unknown }} / {{ result.requests.costs.unknown_requests ?? copy.unknown }} · {{ locale.startsWith('zh')?'仅已知部分':'Known portion only' }} {{ money(result.requests.costs.known_cost,copy.unknown,copy.pending,copy.na) }}</p>
      </section>
      <LedgerHistory :finance="result?.financeLists" :wallet-review="!!result?.totals" :contexts="result?.contextsEnabled" :costs="result?.costsEnabled" :payment-sources="result?.paymentSources" v-if="result?.immutable && !version" />
      <LedgerWrite :runtime="result?.live" :cap="version ? undefined : result?.cap" @saved="saved" @lock="locked = $event" />
      </details>
    </section>
  </AppLayout>
</template>
