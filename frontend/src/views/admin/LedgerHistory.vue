<script setup lang="ts">
import {computed,ref,watch,onBeforeUnmount} from 'vue'
import {useI18n} from 'vue-i18n'
import {apiClient} from '@/api/client'
const {locale}=useI18n()
const zh=computed(()=>locale.value.startsWith('zh'))
const props=defineProps<{finance?:boolean;walletReview?:boolean;contexts?:boolean; costs?:boolean; paymentSources?:boolean}>()
const sources=computed(()=>[
 ['sales','销售与超收','sale'],['sale-amendments','对价更正','sale'],['consideration-journal','对价分录','sale'],
 ['procurements','采购与预付余额','procurement'],['lots','钱包来源批次','wallet'],['consumption','逐笔消费','wallet'],
 ['income-evidence','收入凭证','lot'],['cost-evidence','成本凭证','allocation'],['evidence-journal','凭证分录',''],
 ...(props.contexts ? [['request-facts','请求来源与成本','wallet']] : []),
 ...(props.costs ? [['request-cost-evidence','整笔请求成本凭证','billing-fact'],['request-cost-journal','整笔请求成本分录','billing-fact']] : []),
 ...(props.paymentSources ? [['payment-receipts','支付到账观察','order'],['payment-states','支付状态变更','order']] : []),
 ...(props.walletReview ? [['pending','钱包核对（全部钱包）','wallet']] : []),
 ...(props.finance ? [['subscription-settlements','订阅结算','order'],['subscription-refunds','订阅退款与冲销','settlement'],['financial-cutover','财务期初核对','']] : [])
])
const labels:Record<string,string>={gross_cny:'结算总额（元）',net_cash_cny:'净到账（元）',cash_cny:'扣回金额（元）',book_cny:'账面金额（元）',fee_cny:'手续费（元）',fx_loss_cny:'汇兑损失（元）',reversal_of:'冲销原退款',settlement_id:'结算编号',opening_available_credit:'期初可用额度',opening_frozen_credit:'期初冻结额度',opening_deferred_cny:'期初递延（元）',evidence_ref:'凭证编号',recognized_revenue:'已确认收入',cash_refund:'现金退款',wallet_id:'钱包 ID',event_seq:'最新事件序号',processed_seq:'已处理序号',unattributed_event_count:'来源待核事件数',available_difference:'可用额度差额',frozen_difference:'冻结额度差额',overdraft:'透支额度',billing_fact_id:'请求事实 ID',cost_version:'成本版本',supplier_cost:'供应商成本',original_currency:'原币币种',original_amount:'原币金额',exchange_ref:'结算凭证编号',exchange_rate:'结算汇率',source:'来源快照',income_origin:'收入来源',income_status:'收入状态',unknown_reason:'待核原因',order_id:'订单编号',paid_amount:'实付',observed_at:'观察时间',previous_status:'上次状态',amount:'金额',version:'版本',id:'编号',revision:'修订',net_received:'净实收',overpayment:'超收',amendment_id:'更正编号',items:'有效明细',refunded_cash:'已退款',net_paid:'净实付',allocated_cost:'已分配成本',unallocated_prepaid:'未分配预付',revenue:'收入',cost:'成本',paired_contribution:'配对贡献',supplier:'供应商',status:'状态',final_total:'最终对价',received_total:'已收',allocation_id:'消费片段',allocation_version:'消费版本',lot_id:'来源批次',credit:'额度',reason:'原因',kind:'类型',occurred_at:'发生时间',external_ref:'凭证编号',currency:'币种',target_id:'目标编号',sale_id:'销售编号',procurement_id:'采购编号'}
const index=ref(0),filter=ref(''),cursor=ref(''),busy=ref(false),failed=ref(false)
const rows=ref<Record<string,unknown>[]>()
type Entry = Record<string, unknown>
function record(value: unknown): Entry {
 return value && typeof value === 'object' && !Array.isArray(value) ? value as Entry : {}
}
function displayEntry(row: Entry): Entry {
 if (sources.value[index.value][0] === 'subscription-refunds') {
  return { [zh.value ? '方向（金额为幅值）' : 'Direction (magnitudes)']: row.reversal_of ?
    (zh.value ? '冲销整笔退款及手续费' : 'Reverse refund and fee') : row.reversal_of === null ?
    (zh.value ? '退款' : 'Refund') : null, ...row }
 }
 if (sources.value[index.value][0] !== 'payment-receipts') return row
 const { subscription_grant, ...entry } = row
 if (row.order_type !== 'subscription') return entry
 const grant = record(subscription_grant)
 const start = grant.grant_starts_at
 const end = grant.grant_expires_at
 const recorded = grant.term_status === 'recorded' && typeof start === 'string' &&
   typeof end === 'string' && Date.parse(start) < Date.parse(end)
 const snapshot = record(grant.receipt_snapshot)
 const captured = snapshot.order_id === row.order_id && snapshot.wallet_id === row.wallet_id &&
   typeof snapshot.currency === 'string' && snapshot.currency.trim() &&
   typeof snapshot.paid_amount === 'string' && snapshot.paid_amount.trim()
 const unknown = zh.value ? '待核' : 'Unknown'
 return {
  ...entry,
  [zh.value ? '实授期间' : 'Granted term']: recorded ? start + ' → ' + end :
    grant.term_status === 'no_extension' ? (zh.value ? '未延长' : 'No extension') :
    grant.term_status === 'unknown_not_captured' ? (zh.value ? '未采集，待核' : 'Not captured, unknown') : unknown,
  ...(recorded ? { [zh.value ? '订阅编号' : 'Subscription ID']: grant.subscription_id } : {}),
  [zh.value ? '原币收款快照' : 'Receipt snapshot']: captured ? snapshot.currency + ' ' + snapshot.paid_amount : unknown,
  [zh.value ? '确认口径' : 'Recognition']: zh.value ? '权益和收款记录不能用于直接确认收入' : 'Grant and receipt records alone do not establish revenue'
 }
}
let active:AbortController|undefined
function reset(){
 active?.abort()
 rows.value=undefined
 cursor.value=''
 busy.value=false
 failed.value=false
}
watch(sources,()=>{index.value=0;reset()})
watch(index,()=>{filter.value='';reset()})
watch(filter,reset)
onBeforeUnmount(reset)
async function query(next=false){
 if(busy.value)return
 if(!next)reset()
 const controller=active=new AbortController()
 busy.value=true
 failed.value=false
 const [path,,type]=sources.value[index.value]
 const params=new URLSearchParams()
 if(filter.value){params.set('target_id',filter.value);if(type)params.set('target_type',type)}
 if(next)params.set('cursor',cursor.value)
 try{
  const {data}=await apiClient.get('/admin/operating-ledger/'+path,{params,signal:controller.signal})
  if(controller.signal.aborted)return
  if(!Array.isArray(data.result?.items))throw new Error()
  rows.value=data.result.items
  cursor.value=data.result.next_cursor||''
 }catch{if(!controller.signal.aborted)failed.value=true}
 finally{if(!controller.signal.aborted)busy.value=false}
}
</script>
<template>
<details class="card p-4">
 <summary class="cursor-pointer">{{ zh?'查询最新明细与分录（不限月份）':'Current entries and journals · All months' }}</summary>
 <form class="my-3 flex flex-wrap gap-2" @submit.prevent="query()">
 <select v-model="index" class="input" :aria-label="zh?'明细类型':'Entry type'"><option v-for="(s,i) in sources" :key="s[0]" :value="i">{{zh?s[1]:s[0]}}</option></select>
 <label v-if="sources[index][0]!=='financial-cutover'">{{sources[index][2]||'evidence'}} ID<input v-model.trim="filter" class="input" :placeholder="zh?'留空查全部':'All'"/></label>
 <button class="btn btn-primary" :disabled="busy">{{zh?'查询':'Search'}}</button>
 </form>
 <p v-if="sources[index][0]==='pending'">{{ zh?'这里列出全部钱包。对照最新与已处理序号查看积压，来源待核事件另计。':'All wallets are listed. Compare latest and processed sequences for backlog. Unattributed events are counted separately.' }}</p>
 <p v-if="busy" role="status">{{zh?'读取中…':'Loading…'}}</p>
 <p v-else-if="failed" role="alert">{{zh?'查询失败，请核对编号或缩小查询范围后重试':'Check the ID or narrow the search and retry'}}</p>
 <p v-else-if="rows?.length===0">{{zh?'没有匹配记录':'No matching entries'}}</p>
 <div class="max-h-96 overflow-auto">
 <dl v-for="(row,n) in rows" :key="n" class="grid gap-3 border-b py-3 sm:grid-cols-3">
 <div v-for="(value,k) in displayEntry(row)" :key="k" class="min-w-0 break-all">
 <dt class="text-xs">{{zh?labels[k]||k:k}}</dt>
 <dd>{{value==null?(zh?'待核 / 未提供':'Unknown / unavailable'):typeof value==='object'?JSON.stringify(value):value}}</dd>
 </div></dl></div>
 <button v-if="cursor" :disabled="busy" class="btn" @click="query(true)">{{zh?'下一页':'Next'}}</button>
</details>
</template>
