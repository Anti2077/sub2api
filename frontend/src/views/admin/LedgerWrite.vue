<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { unitCents, unresolvedWrite, keyConflict } from '@/api/admin/ownerLedger'
const props = defineProps<{
  quick?: boolean
  runtime?: {status:string;version:string}
  cap?: { permissions: string[]; features: Record<string, boolean> }
}>()
const emit = defineEmits<{ saved: []; lock: [state: boolean] }>()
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
  ['subscription_settlements','finance','登记订阅结算','Record settlement','target_id original_currency original_amount amount fee_cny paid_at external_ref'],
  ['subscription_refunds','finance','登记订阅退款','Record subscription refund','order_id target_id original_amount amount fee_cny effective_at external_ref'],
  ['subscription_refund_reversals','finance','冲销整笔订阅退款','Reverse full subscription refund','settlement_id target_id effective_at external_ref'],
  ['financial_cutover','finance','核对并初始化财务期初','Initialize opening boundary','opening_available_credit opening_frozen_credit opening_deferred_cny external_ref'],
]
const initialized = ref(false)
const available = computed(() =>
  [...options, ...(!transition.value || !props.runtime?.version ? [['','','','','']] :
    [['runtime_control','runtime',transition.value[1],transition.value[2],'']]), ...extra]
    .map((o, i) => ({ o, i }))
    .filter(
      ({ o, i }) => (i !== 25 || !initialized.value) &&
        props.cap?.features[o[0]] === true && (i < 22 || (props.cap.permissions.includes('ledger:read') && props.cap.features.operation_lookup === true)) &&
        props.cap.permissions.includes('ledger:' + o[1]),
    ),
)
const idx = ref(props.quick ? 3 : -1),
  f = ref<Record<string, string>>(props.quick ? {
    category: l('服务器','Server'),
    incurred_at: new Date(Date.now() + 28800000).toISOString().slice(0,16)
  } : {}),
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
const conflictingOperation = ref(false)
let key = '',
  path = '',
  operation = ''
watch([busy, uncertain, preview], () => emit('lock', busy.value || uncertain.value || !!preview.value))
const financeFields: Record<string,string[]> = {
 order_id:['所属订单编号（用于查结算版本）','Order ID for settlement lookup'],
 settlement_id:['所属结算 UUID（用于查退款版本）','Settlement UUID for refund lookup'],
 original_currency:['收款原币币种','Receipt currency'],
 fee_cny:['手续费（元）','Fee CNY'],
 opening_available_credit:['期初可用额度','Opening available credit'],
 opening_frozen_credit:['期初冻结额度','Opening frozen credit'],
 opening_deferred_cny:['期初订阅递延（元）','Opening deferred CNY'],
 external_ref:['独立凭证编号','Evidence reference'],
 reason:['原因','Reason'], paid_at:['实际结算时间','Settlement time'], effective_at:['生效时间','Effective time']
}
function financeLabel(k:string) {
 if(k==='target_id') return [l('订阅订单编号','Order ID'),l('结算 UUID','Settlement UUID'),l('原退款 UUID','Original refund UUID')][idx.value-22]
 if(k==='amount') return idx.value===22 ? l('实际结算总额（元）','Gross CNY') : l('实际扣回（元，正向填写）','Actual debit CNY, magnitude')
 if(k==='original_amount') return idx.value===22 ? l('原币实收','Original receipt') : l('本次原币退款（正数）','Refund in original currency, positive')
 return financeFields[k]?.[locale.value.startsWith('zh') ? 0 : 1] || k
}
let lookup: AbortController | undefined
onBeforeUnmount(()=>lookup?.abort())
async function checkOpening() {
 const {data}=await apiClient.get(base+'financial-cutover',{params:new URLSearchParams(),signal:lookup?.signal})
 if(!Array.isArray(data?.result?.items)) throw new Error()
 if(data.result.items.length || data.result.next_cursor) {
   initialized.value=true
   idx.value=-1
   msg.value=l('财务期初已初始化，请在最新明细核对。','Opening already initialized. Check current entries.')
   return false
 }
 return true
}
watch(idx,async i=>{
 if(i!==25 || busy.value) return
 busy.value=true
 lookup=new AbortController()
 try { await checkOpening() }
 catch { msg.value=l('期初状态读取失败，预览前将重新核对。','Opening check failed. Preview will recheck.') }
 finally { busy.value=false }
})
async function financeVersion(i:number,d:Record<string,string>) {
 const refund=i===23
 const params=new URLSearchParams({target_type:refund?'order':'settlement',target_id:refund?d.order_id:d.settlement_id})
 const seen=new Set<string>()
 lookup=new AbortController()
 for (;;) {
  const {data}=await apiClient.get(base+(refund?'subscription-settlements':'subscription-refunds'),{params,signal:lookup.signal})
  const page=data?.result
  if(!Array.isArray(page?.items)) throw new Error()
  const row=page.items.find((x:{id:string})=>x.id===d.target_id)
  if(row) {
   if(typeof row.version!=='string' || !/^\d+$/.test(row.version) ||
      (refund ? row.order_id!==d.order_id : row.settlement_id!==d.settlement_id || row.reversal_of!==null)) break
   return {[(refund?'subscription-settlement:':'subscription-refund:')+d.target_id]:row.version}
  }
  if(!page.next_cursor || seen.has(page.next_cursor)) break
  seen.add(page.next_cursor)
  params.set('cursor',page.next_cursor)
 }
 throw {status:422}
}
async function run() {
  if (busy.value || conflictingOperation.value || !available.value.some((a) => a.i === idx.value)) return
  if (props.quick && (!unitCents(f.value.amount) || !f.value.category?.trim() || !f.value.incurred_at)) {
    msg.value = l('请填写支出名称、正数金额和时间。','Enter a name, positive amount and date.')
    return
  }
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
      if (props.quick) {
        body.reason = d.category
        body.paid_at = body.incurred_at
      }
      operation = i >= 22 ? extra[i-18][0].replace(/_/g,'-') : i === 21 ? 'procurements' : i >= 18 ? 'request-cost-evidence' : i === 17 ? 'runtime' : i === 16 ? 'cost-evidence' : [6,7,15].includes(i) ? 'adjustments' : options[i][0].replace('_', '-')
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
      if (i >= 22) {
        if (i===25) {
          lookup=new AbortController()
          if(!await checkOpening()) return
          body.kind='initialize'
          body.expected_versions={'financial-cutover:1':'1'}
        } else if(i===23 || i===24) {
          delete body.order_id
          delete body.settlement_id
          body.expected_versions=await financeVersion(i,d)
        }
        if(!available.value.some(a=>a.i===i) || lookup?.signal.aborted) return
      } else if (i === 17) {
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
      if (!data.result?.preview_token || (i>=22 && !data.result.payload)) throw new Error()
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
    if (idx.value===25) initialized.value=true
    msg.value = l('已登记', 'Saved') + ' ' + JSON.stringify(result)
    uncertain.value = false
    preview.value = undefined
    f.value = {}
    idx.value = -1
    emit('saved')
  } catch (e) {
    const status = (e as { status?: number }).status
    if (committing && keyConflict(e)) {
      conflictingOperation.value = true
      uncertain.value = false
      preview.value = undefined
      msg.value = l('操作编号冲突，请先核对原流水，不要重复提交。','Operation conflict. Verify the original transaction.')
      return
    }
    if (committing && unresolvedWrite(e))
      uncertain.value = true
    else if (!uncertain.value) {
      preview.value = undefined
      uncertain.value = false
    }
    msg.value =
      status === 422 && idx.value>=22 ? l('登记未通过，请核对目标、金额、时间及期初凭证。','Check target, amounts, time and opening evidence.') :
      status === 403
        ? l('无操作权限', 'Permission denied')
        : status === 409
          ? l(
              uncertain.value ? '预览过期或记录冲突，先查原单，勿重复提交。' : '预览过期或记录冲突，请核对版本与流水',
              'Expired or conflicting entry. Verify the original operation before retrying.',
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
        <template v-if="quick">
          <div class="flex flex-wrap gap-2 sm:col-span-2">
            <button v-for="category in [l('服务器','Server'), l('域名','Domain'), l('其他','Other')]" :key="category"
              class="btn btn-secondary aria-pressed:ring-2 aria-pressed:ring-blue-500" type="button"
              :aria-pressed="f.category === category" @click="f.category = category">{{ category }}</button>
          </div>
          <label>{{ l('支出名称','Expense') }}<input v-model.trim="f.category" class="input" required maxlength="32" /></label>
          <label>{{ l('已付金额（元）','Paid (CNY)') }}<input v-model.trim="f.amount" class="input" required inputmode="decimal" pattern="[0-9]+([.][0-9]{1,2})?" /></label>
          <label class="sm:col-span-2">{{ l('发生并付款时间 · 北京时间','Incurred and paid · Beijing time') }}
            <input v-model="f.incurred_at" class="input" required type="datetime-local" />
          </label>
        </template>
        <template v-else>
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
            {{ l('选择高级操作', 'Advanced action') }}
          </option>
          <option v-for="{ o, i } in available" :key="i" :value="i">
            {{ l(o[2], o[3]) }}
          </option>
        </select>
        <label v-for="k in fields" :key="k" class="min-w-0"
          >{{
            idx>=22 ? financeLabel(k) : l(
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
        </template>
      </fieldset>
      <template v-if="idx >= 0">
        <p v-if="quick" class="text-sm">
          {{ l('确认后同时计入费用和现金流出，不用再追加付款。','Includes payment. Do not record it twice.') }}
          <strong v-if="preview" class="block">{{ f.category }} · ¥{{ f.amount }} · {{ f.incurred_at.replace('T',' ') }}</strong>
        </p>
        <template v-else>
        <p v-if="idx>=18 && idx<=20">{{ l('整笔成本与钱包分摊成本不能重复登记。转待核会撤销原成本依据，不会退款。','Do not duplicate wallet allocations. Withdrawal removes the cost assertion without refunding cash.') }}</p>
        <div v-if="idx>=22" class="space-y-1 text-sm">
          <p>{{ l('仅核算登记，不发起银行退款，不改余额或权益。时间为北京时间。','Accounting only. No bank refund, balance or entitlement changes. Beijing time.') }}</p>
          <strong v-if="idx===22">{{ l('每单仅可登记一次，无法修改或撤回。请核对独立凭证，禁止用现价或采购汇率推算。','Once per order, irreversible. Verify actual evidence. Never infer from current prices or procurement FX.') }}</strong>
          <p v-if="idx===23">{{ l('支持部分退款，先冲递延再冲已赚收入。手续费另列。','Partial refunds reduce deferred then earned revenue. Fees are separate.') }}</p>
          <strong v-if="idx===24">{{ l('取消整笔原退款及手续费，不能单独更正费用。','Cancels the whole refund and fee. No fee-only correction.') }}</strong>
          <strong v-if="idx===25">{{ l('仅核对期初边界，提交时生效，不能重复初始化。请独立核实三项金额。','Opening only. Effective once on commit. Independently verify all three amounts.') }}</strong>
        </div>
        <p v-else-if="idx===17">{{ l('启用保存所有现有钱包快照，不改余额。暂停仍采集事件，恢复沿用原启用 ID。处理状态不代表正式财务切换。','Activation snapshots all wallets without changing balances. Collection continues while paused. Resume retains the activation ID. This does not switch financial reporting.') }} v{{ runtime?.version }}</p>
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
        </template>
        <button
          type="button"
          class="btn"
          v-if="preview && !uncertain && !conflictingOperation"
          :disabled="busy"
          @click="preview = undefined"
        >
          {{ l('修改', 'Edit') }}
        </button>
        <button class="btn btn-primary" :disabled="busy || conflictingOperation || !available.some(a=>a.i===idx)">
          {{
            busy
              ? '…'
              : uncertain
                ? l('查单并原单重试', 'Check and retry')
                : preview
                  ? (quick ? l('确认支出','Confirm expense') : l('确认登记', 'Confirm'))
                  : l('预览', 'Preview')
          }}
        </button>
      </template>
    </form>
  </section>
</template>
