<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
const props = defineProps<{
  runtime?: {status:string;version:string}
  cap?: { permissions: string[]; features: Record<string, boolean> }
}>()
const emit = defineEmits(['saved'])
const { locale } = useI18n()
const l = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const base = '/admin/operating-ledger/'
const options = [
  [
    'redeem_batches',
    'batches',
    '生成余额码',
    'Create codes',
    'count credit expected_total',
  ],
  [
    'sales',
    'sales',
    '销售首款',
    'New sale',
    'codes final_total amount received_at',
  ],
  [
    'sales',
    'sales',
    '追加实收',
    'Add receipt',
    'sale_id version amount received_at',
  ],
  ['expenses', 'expense', '登记费用', 'Expense', 'category amount incurred_at'],
  [
    'expense_payments',
    'expense',
    '追加付款',
    'Payment',
    'expense_id version amount paid_at',
  ],
  [
    'expense_reversals',
    'expense',
    '全额冲销费用',
    'Reverse expense',
    'expense_id version effective_at',
  ],
  [
    'cash_refund_recording',
    'adjust',
    '销售现金退款',
    'Sale refund',
    'sale_id version amount effective_at',
  ],
  [
    'cash_refund_recording',
    'adjust',
    '费用现金退回',
    'Expense refund',
    'expense_id version amount effective_at',
  ],
  ['procurements','evidence','采购预付','Procurement prepayment','supplier amount paid_at external_ref'],
  ['income_evidence','evidence','售码收入凭证','Sale evidence','target_id target_version sale_id source_version amount external_ref'],
  ['income_evidence','evidence','赠送凭证（零收入）','Gift (zero revenue)','target_id target_version external_ref'],
  ['income_evidence','evidence','收入待核','Unknown income','target_id target_version external_ref'],
  ['cost_evidence','evidence','消费成本凭证','Cost evidence','target_id target_version procurement_id source_version amount external_ref'],
  ['cost_evidence','evidence','成本待核','Unknown cost','target_id target_version procurement_id source_version external_ref'],
  ['sale_amendments','sales','更正销售对价','Amend sale price','target_id target_version final_total external_ref'],
  ['procurement_refunds','adjust','采购退款','Procurement refund','target_id target_version amount effective_at external_ref'],
  ['cost_evidence_transfers','evidence','跨采购更正成本','Transfer cost evidence','target_id target_version previous_procurement_id previous_version procurement_id source_version amount external_ref'],
]
const labels: Record<string, string> = {
  original_amount:'原币金额',original_currency:'原币币种（如 USD）',exchange_rate:'实际结算汇率（人民币 / 原币）',exchange_ref:'结算凭证编号',
  previous_procurement_id:'原采购 ID', previous_version:'原采购版本', supplier:'供应商', external_ref:'外部凭证编号', procurement_id:'采购 ID', target_id:'目标 ID（收入填 lot，成本填 allocation）', target_version:'目标版本', source_version:'销售或采购版本',
  count: '数量 1–100',
  credit: '每码额度',
  expected_total: '预计总价（留空待核）',
  codes: '码 ID:版本（逗号分隔）',
  final_total: '最终对价（留空待核）',
  amount: '本次金额',
  received_at: '收款时间',
  sale_id: '销售 ID',
  expense_id: '费用 ID',
  version: '当前版本',
  category: '类别',
  incurred_at: '发生时间',
  paid_at: '支付时间',
  effective_at: '生效时间',
  reason: '原因',
}
const transition = computed(() => {
  switch (props.runtime?.status) {
    case 'inactive': return ['activate','启用事件处理','Activate processing']
    case 'active': return ['pause','暂停事件处理','Pause processing']
    case 'paused': return ['resume','恢复事件处理','Resume processing']
    default: return undefined
  }
})
const extra = [
  ['request_cost_evidence','evidence','整笔请求成本','Whole request cost','target_id target_version procurement_id source_version amount external_ref'],
  ['request_cost_evidence','evidence','整笔请求成本转待核','Withdraw request cost','target_id target_version procurement_id source_version external_ref'],
  ['request_cost_evidence','evidence','整笔请求跨采购更正','Transfer request cost','target_id target_version previous_procurement_id previous_version procurement_id source_version amount external_ref'],
  ['procurements','evidence','原币采购预付','Foreign currency prepayment','supplier amount paid_at external_ref original_amount original_currency exchange_rate exchange_ref'],
]
const available = computed(() =>
  [...options, ...(!transition.value || !props.runtime?.version ? [['','','','','']] :
    [['runtime_control','runtime',transition.value[1],transition.value[2],'']]), ...extra]
    .map((o, i) => ({ o, i }))
    .filter(
      ({ o }) =>
        props.cap?.features[o[0]] === true &&
        props.cap.permissions.includes('ledger:' + o[1]),
    ),
)
const idx = ref(-1),
  f = ref<Record<string, string>>({}),
  busy = ref(false),
  uncertain = ref(false),
  msg = ref('')
const fields = computed(() =>
  idx.value < 0 ? [] : idx.value === 17 ? ['reason'] : [...(idx.value >= 18 ? extra[idx.value-18] : options[idx.value])[4].split(' '), 'reason'],
)
const preview = ref<{
  preview_token: string
  expires_at: string
  payload: unknown
}>()
let key = '',
  path = '',
  operation = ''
async function run() {
  if (busy.value || !available.value.some((a) => a.i === idx.value)) return
  busy.value = true
  msg.value = ''
  const committing = !!preview.value
  try {
    if (!preview.value) {
      const d = f.value,
        i = idx.value
      const body: Record<string, unknown> = {}
      for (const k of fields.value) {
        if (!d[k] || ['codes', 'version', 'expense_id', 'sale_id'].includes(k))
          continue
        body[k] = k.endsWith('_at')
          ? d[k] + ':00+08:00'
          : k === 'count'
            ? Number(d[k])
            : d[k]
      }
      if (d.amount || d.expected_total) body.currency = 'CNY'
      operation = i === 21 ? 'procurements' : i >= 18 ? 'request-cost-evidence' : i === 17 ? 'runtime' : i === 16 ? 'cost-evidence' : [6,7,15].includes(i) ? 'adjustments' : options[i][0].replace('_', '-')
      path =
        i === 4 || i === 5
          ? 'expenses/' +
            encodeURIComponent(d.expense_id) +
            '/' +
            operation.slice(8)
          : operation
      if (i === 1) {
        const pairs = d.codes.split(',').map((s) => s.trim().split(':'))
        if (
          pairs.some((p) => p.length !== 2 || !p.every((x) => /^\d+$/.test(x)))
        )
          throw { status: 400 }
        body.code_ids = pairs.map((p) => p[0])
        body.expected_versions = Object.fromEntries(
          pairs.map(([id, v]) => ['code:' + id, v]),
        )
      }
      if (d.version) {
        const type = d.sale_id ? 'sale' : 'expense',
          id = d.sale_id || d.expense_id
        body.expected_versions = { [type + ':' + id]: d.version }
        if (i === 2) body.sale_id = id
        if (i >= 6)
          Object.assign(body, {
            kind: 'cash_refund',
            target_type: type,
            target_id: id,
          })
      }
      if (i === 17) {
        body.kind = transition.value?.[0]
        body.expected_versions = {'runtime:1':props.runtime?.version}
      } else if (i === 14 || i === 15) {
        body.expected_versions = {[(i === 14 ? 'sale:' : 'procurement:') + d.target_id]: d.target_version}
        delete body.target_version
        if (i === 14) body.currency = 'CNY'
        else Object.assign(body,{kind:'cash_refund',target_type:'procurement'})
      } else if (i >= 9 && i !== 21) {
        const versions: Record<string,string> = {[(i >= 18 ? 'billing-fact:' : i >= 12 ? 'allocation:' : 'lot:') + d.target_id]: d.target_version}
        if (i === 9) {
          body.sale_id = d.sale_id
          versions['sale:' + d.sale_id] = d.source_version
        }
        if (i === 10) Object.assign(body,{amount:'0.00',currency:'CNY'})
        if (i >= 12) versions['procurement:' + d.procurement_id] = d.source_version
        if (i === 16 || i === 20) {
          if (d.previous_procurement_id === d.procurement_id) throw {status:400}
          versions['procurement:'+d.previous_procurement_id] = d.previous_version
          delete body.previous_version
        }
        body.kind = i === 19 ? 'unknown' : [16,18,20].includes(i) ? 'known' : ['sale','gift','unknown','known','unknown'][i-9]
        body.expected_versions = versions
        delete body.target_version
        delete body.source_version
      }
      const { data } = await apiClient.post(base + path + '/preview', body)
      if (!data.result?.preview_token) throw new Error()
      const bytes = crypto.getRandomValues(new Uint8Array(16))
      key = Array.from(bytes, (n) => n.toString(16).padStart(2, '0')).join('')
      preview.value = data.result
      return
    }
    let result
    if (uncertain.value) {
      result = (
        await apiClient.get(base + 'operations/' + key, {
          params: new URLSearchParams({ operation }),
        })
      ).data.result
      if (result?.status === 'not_found') result = undefined
      else if (result?.status !== 'succeeded') throw new Error()
    }
    if (!result)
      result = (
        await apiClient.post(base + path, {
          preview_token: preview.value.preview_token,
          idempotency_key: key,
        })
      ).data.result
    if (result?.status !== 'succeeded') throw new Error()
    msg.value = l('已登记', 'Saved') + ' ' + JSON.stringify(result)
    uncertain.value = false
    preview.value = undefined
    f.value = {}
    idx.value = -1
    emit('saved')
  } catch (e) {
    const status = (e as { status?: number }).status
    if (committing && (!status || status >= 500 || status === 408))
      uncertain.value = true
    else if (!uncertain.value || status === 409) {
      preview.value = undefined
      uncertain.value = false
    }
    msg.value =
      status === 403
        ? l('无操作权限', 'Permission denied')
        : status === 409
          ? l(
              '预览过期或记录冲突，请核对版本与流水',
              'Expired or conflicting entry. Verify versions and records',
            )
          : uncertain.value
            ? l('结果待查，请勿离页', 'Unknown outcome. Stay on this page')
            : l('请检查输入或重试', 'Check fields or retry')
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="card space-y-3 p-4" v-if="available.length || msg || preview">
    <p role="status" class="break-all">{{ msg }}</p>
    <form class="space-y-3" @submit.prevent="run">
      <fieldset
        class="grid gap-3 sm:grid-cols-2 min-w-0"
        :disabled="busy || !!preview"
      >
        <select
          class="input"
          v-model="idx"
          aria-label="Operation"
          @change="
            f = { };
            msg = ''
          "
        >
          <option :value="-1" disabled>
            {{ l('选择登记事项', 'Choose entry') }}
          </option>
          <option v-for="{ o, i } in available" :key="i" :value="i">
            {{ l(o[2], o[3]) }}
          </option>
        </select>
        <label v-for="k in fields" :key="k" class="min-w-0"
          >{{
            l(
              k === 'target_id' && idx >= 18 ? '请求事实 ID' : k === 'target_version' && idx >= 18 ? '成本版本' : k === 'target_id' && idx === 14 ? '销售 ID' : k === 'target_id' && idx === 15 ? '采购 ID' : idx === 14 && k === 'final_total' ? '更正后对价（必填）' : labels[k],
              k === 'codes'
                ? 'Code ID:version, comma separated'
                : k.replace(/_/g, ' '),
            )
          }}
          <input
            class="input w-full"
            v-model.trim="f[k]"
            :type="k.endsWith('_at') ? 'datetime-local' : 'text'"
            :required="idx === 14 || !k.endsWith('_total')"
            :pattern="
              ['amount', 'expected_total', 'final_total'].includes(k)
                ? [12,16,18,20].includes(idx) ? '[0-9]+([.][0-9]{1,10})?' : '[0-9]+([.][0-9]{1,2})?'
                : undefined
            "
          />
        </label>
      </fieldset>
      <template v-if="idx >= 0">
        <p v-if="idx>=18 && idx<=20">{{ l('整笔成本与钱包分摊成本不能重复登记。转待核会撤销原成本依据，不会退款。','Do not duplicate wallet allocations. Withdrawal removes the cost assertion without refunding cash.') }}</p>
        <p v-if="idx===17">{{ l('启用保存所有现有钱包快照，不改余额。暂停仍采集事件，恢复沿用原启用 ID。处理状态不代表正式财务切换。','Activation snapshots all wallets without changing balances. Collection continues while paused. Resume retains the activation ID. This does not switch financial reporting.') }} v{{ runtime?.version }}</p>
        <p v-else>
          CNY · UTC+8 ·
          {{
            l(
              '退款仅登记现金，冲销不退款。请勿填入完整兑换码。',
              'Cash refunds record facts only. Reversal moves no cash. Omit full codes.',
            )
          }}
        </p>
        <p v-if="[1,6,9,10,14].includes(idx)" class="text-amber-700 dark:text-amber-300">{{ l('改价不移动现金。退款或降价可能让原收入回到待核。赠送后补销售，也需重新登记收入凭证。','Price edits move no cash. Refunds or lower prices may invalidate income. Record income again after converting a gift to a sale.') }}</p>
        <p v-if="idx===15">{{ l('只可退回净实付中尚未分配的预付款。','Only unallocated net prepayments are refundable.') }}</p>
        <p v-if="idx===16">{{ l('同时冲回原成本并占用新采购余额，不产生现金流水。','Reverses the original cost and charges the new purchase without moving cash.') }}</p>
        <pre v-if="preview"  class="whitespace-pre-wrap break-all"
          >{{ JSON.stringify(preview.payload, null, 2) }}
{{ l('有效至', 'Expires') }} {{
            new Date(preview.expires_at).toLocaleString(locale, {
              timeZone: 'Asia/Shanghai',
            })
          }} UTC+8
{{ key }}</pre
        >
        <button
          type="button"
          class="btn"
          v-if="preview && !uncertain"
          :disabled="busy"
          @click="preview = undefined"
        >
          {{ l('修改', 'Edit') }}
        </button>
        <button class="btn btn-primary" :disabled="busy || !cap">
          {{
            busy
              ? '…'
              : uncertain
                ? l('查单并原单重试', 'Check and retry')
                : preview
                  ? l('确认登记', 'Confirm')
                  : l('预览', 'Preview')
          }}
        </button>
      </template>
    </form>
  </section>
</template>
