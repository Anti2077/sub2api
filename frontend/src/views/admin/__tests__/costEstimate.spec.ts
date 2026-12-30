import { describe, it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { period, readMonth } from '@/api/admin/ledger'
import { batchDraft, checkedQuote, checkPreview, batchReceipt } from '@/api/admin/redeemEstimate'
import { pricingMode } from '@/api/admin/ownerLedger'
import { costReport, displayAmount } from '@/api/admin/costEstimate'
import Ledger from '../OperatingLedger.vue'
import LedgerCostEstimate from '../LedgerCostEstimate.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))
const get = vi.mocked(apiClient.get)
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { nav: { ledger: '经营核算' } } } })] }
const pending = { account_name: '示例生图', reason: 'unverified_multiplier', affected_requests: '3', required_fields: ['account_rate_multiplier'] }
const fx = {rate:'6.5',source:'测试汇率',observed_at:'2026-12-01T20:00:00Z'}
const usd = { amount:'12.3456789000',currency:'USD',status:'known',methodology:'usage_pricing',estimated_requests:'7',total_requests:'10',exchange_rate:fx }
const monthly = {report_version:'snapshot',estimated_upstream_cost_by_currency:[usd],pending_items:[pending],
  estimated_upstream_cost_cny:{amount:'80.24691285',status:'known'}}
const zero = {currency:'CNY',amount:'0',status:'known',methodology:'usage_pricing'}
const capabilities = { schema_version:'0.2-write-1', read_only:true, permissions:['ledger:read'],
  features:{ summary:true, recorded_monthly_subtotals:true, immutable_report_versions:true } }
function report(month: string) {
  const range = period(month)
  get.mockResolvedValueOnce({ data:{ capabilities } })
    .mockResolvedValueOnce({ data:{ schema_version:'0.2-read-2', period:range, observed_request_count:'10',
      completeness:{ requests:{status:'known', numerator:'2',denominator:'10'} }, as_of:'2026-12-01T20:00:00Z',report_version:'summary-1', estimated_upstream_cost_by_currency:[zero] } })
    .mockResolvedValueOnce({ data:{ result:{ period:range,...monthly } } })
}
describe('read estimates without changing profit', () => {
  it('separates monthly, summary, coverage, audit and conversion', async () => {
    report(new Date(Date.now()+28800000).toISOString().slice(0,7))
    const app = mount(Ledger, {global})
    await flushPromises()
    const monthly = app.get('[data-test=monthly-cost]')
    for (const text of ['USD 12.3456789','¥80.24691285','7 / 10','测试汇率','04:00:00','示例生图','倍率待确认','账号成本倍率','3 次请求']) {
      expect(monthly.text()).toContain(text)
    }
    expect(app.get('[data-test=summary-cost]').text()).toContain('¥0.00')
    expect(app.findAll('article')[0].text()).toContain('待核')
    expect(monthly.get('details').attributes('open')).toBeUndefined()
    get.mockRejectedValueOnce({status:503})
    await app.get('button').trigger('click')
    await flushPromises()
    expect(app.text()).not.toContain('示例生图')
    app.unmount()
  })
  it('never mixes a snapshot with the live summary',async () => {
    report('2026-12')
    const result = await readMonth('2026-12',new AbortController().signal,'snapshot')
    expect(result.monthlyEstimates).toEqual(costReport(monthly))
    expect(result.summaryEstimates).toBeUndefined()
  })
  it.each([{source:' '},{observed_at:'bad'},{rate:'0'},{rate:null}])('requires FX provenance %o',override => {
    const app = mount(LedgerCostEstimate,{global,props:{estimate:costReport({...monthly,estimated_upstream_cost_by_currency:[{...usd,exchange_rate:{...fx,...override}}]})!}})
    expect(app.text()).toContain('USD 12.3456789')
    expect(app.text()).not.toContain('¥')
    expect(app.text()).toContain('折算待核')
  })
  it('shows missing history and never substitutes the live estimate', () => {
    const estimate=costReport({report_version:'old',estimated_upstream_cost_by_currency:[],
      estimated_upstream_cost_cny:{status:'pending',amount:null,reason:'history_unavailable'}})!
    const app=mount(LedgerCostEstimate,{global,props:{estimate}})
    expect(app.text()).toContain('没有可用的历史价格快照')
    expect(app.text()).not.toContain('¥')
  })
  it('keeps other currencies separate and avoids double counting partial amounts', () => {
    for (const extra of [{currency:'EUR'},{status:'partial'}]) {
      const estimate=costReport({...monthly,estimated_upstream_cost_by_currency:[{...usd,...extra}]})!
      expect(estimate.cny).toBeNull()
    }
  })
  it('rejects malformed, pending and null estimates without inventing zero',() => {
    const estimate=costReport({estimated_upstream_cost_by_currency:[{...zero, status:'pending'}, {...zero, amount:null}]})!
    expect(estimate.rows).toHaveLength(2)
    const app=mount(LedgerCostEstimate,{global,props:{estimate}})
    expect(app.text()).toContain('待核')
    expect(app.text()).not.toContain('¥0')
    expect(displayAmount('9007199254740993.1234567890','EUR')).toBe('EUR 9007199254740993.123456789')
  })
})
describe('redeem preview contract', () => {
  const batch = batchDraft(2,10,7,'4.99')!
  const quote = { face_value_cny:'20.00',received_amount_cny:'4.990',estimated_cost_cny:'5.00001',
    gross_margin_cny:'-0.01001',status:'known',loss_warning:true }
  const quote3 = {...quote, received_amount_cny:'1.00',face_value_cny:'30',estimated_cost_cny:'2',gross_margin_cny:'-1',
    preview_token:'example',expires_at:'2099-01-01T00:00:00Z',report_version:'r1',
    allocations:['0.33','0.33','0.34'].map(received_amount_cny=>({face_value_cny:'10',received_amount_cny}))}
  const draft3 = batchDraft(3,10,undefined,'1')!
  it('accepts exact residual cents and rejects missing or sub-cent allocations',() => {
    expect(checkPreview(quote3,draft3)).toEqual(quote3)
    for (const values of [['0.34','0.33','0.33'],['0.33','0.33','0.33'],['0.335','0.335','0.33'],['1']]) {
      expect(()=>checkPreview({...quote3,allocations:values.map(received_amount_cny=>({face_value_cny:'10',received_amount_cny}))},draft3)).toThrow()
    }
  })
  it('binds native balance to the original quantity and credit without treating it as CNY', () => {
    const row = {...quote3,face_value_cny:null,face_value_credit:'30.00000000',credit_unit:'site_balance',
      allocations:quote3.allocations.map(item=>({...item,face_value_cny:null})),estimated_cost_cny:null,
      gross_margin_cny:null,loss_warning:false,status:'pending'}
    expect(checkPreview(row,draft3)).toEqual(row)
    for (const change of [{credit_unit:'CNY'},{face_value_credit:'3.00'},{face_value_credit:undefined}]) {
      expect(()=>checkPreview({...row,...change},draft3)).toThrow()
    }
    const expiring = batchDraft(3,10,7,'1')!
    const codes = ['A','B','C'].map(code=>({type:'balance',code,value:10,expires_at:'2027-01-03T16:19:07+08:00'}))
    const receipt = {operation:'redeem-batches',status:'succeeded',codes,operating_ledger:row}
    expect(batchReceipt(receipt,expiring)).toEqual(codes)
    expect(()=>batchReceipt({...receipt,codes:[{...codes[0],expires_at:null},...codes.slice(1)]},expiring)).toThrow()
  })
  it('rejects stripped expiry and a different credit or quantity', () => {
    const expiring = batchDraft(3,10,7,'1')!
    const payload = {count:3,credit:'10.00000000',expires_in_days:7}
    expect(() => checkPreview(quote3,expiring)).toThrow()
    expect(checkPreview({...quote3,payload},expiring).payload).toEqual(payload)
    expect(() => checkPreview({...quote3,payload:{...payload,count:2}},expiring)).toThrow()
    expect(() => checkPreview({...quote3,payload:{...payload,credit:'9'}},expiring)).toThrow()
  })
  it.each([{preview_token:' '},{expires_at:'2020-01-01T00:00:00Z'},{report_version:''}])('rejects invalid preview binding %o',override=>{
    expect(()=>checkPreview({...quote3,...override},draft3)).toThrow()
  })
  it('does not mark a bare list or mismatched ledger version as a verified receipt',()=>{
    const codes=['A','B','C'].map(code=>({type:'balance',code,value:10}))
    expect(()=>batchReceipt(codes,draft3,quote3)).toThrow()
    expect(()=>batchReceipt({operation:'redeem-batches',status:'succeeded',codes,operating_ledger:{...quote3,report_version:'r2'}},draft3,quote3)).toThrow()
    expect(batchReceipt({operation:'redeem-batches',status:'succeeded',codes,operating_ledger:quote3},draft3,quote3)).toEqual(codes)
  })
  it('checks exact negative margins and rejects mismatched amounts', () => {
    expect(checkedQuote(quote,batch)).toEqual(quote)
    for (const change of [{loss_warning:false},{gross_margin_cny:'0'},{received_amount_cny:'5'},{received_amount_cny:null},
      {estimated_cost_cny:null},{gross_margin_cny:null},{face_value_cny:undefined}]) {
      expect(() => checkedQuote({...quote,...change},batch)).toThrow()
    }
  })
  it('distinguishes unpaid and known zero, rejects invalid receipt and count', () => {
    expect(batchDraft(2,10,undefined,'')?.received_amount_cny).toBeNull()
    expect(batchDraft(2,10,7,'0')?.received_amount_cny).toBe('0')
    for(const price of ['-1','0.001','2e3','0,1']) expect(batchDraft(2,10,7,price)).toBeNull()
    for(const count of [0,0.5,101]) expect(batchDraft(count,10,7,'1')).toBeNull()
  })
  it('requires delivery, sales and batch access plus write capability', async () => {
    const allowed = ['ledger:code_delivery','ledger:batches','ledger:sales']
    const signal = new AbortController().signal
    for (const role of allowed) {
      get.mockResolvedValueOnce({data:{capabilities:{...capabilities,read_only:false,features:{operation_lookup:true,redeem_batches:true,redeem_cost_preview:true},
        permissions:allowed.filter(r => r!==role)}}})
      expect(await pricingMode(signal)).toBe('off')
    }
  })
})

it('renders nested estimates without treating missing conversion as zero', async () => {
  const range = period(new Date(Date.now()+28800000).toISOString().slice(0,7))
  const estimated_upstream_cost = {
    request_count: 10, report_version: 'estimate-2', methodology: 'usage_pricing',
    estimated_upstream_cost_by_currency: [{ currency:'USD', amount:'1.25', status:'estimated' }],
    estimated_upstream_cost_cny: { amount:null, currency:'CNY', status:'pending', reason:'missing_fx_rate' },
    pending_image_multiplier_accounts: [{account_id:987654,account_name:'模拟图像',reason:'missing_multiplier'}]
  }
  get.mockResolvedValueOnce({data:{capabilities}})
    .mockResolvedValueOnce({data:{schema_version:'0.2-read-2',period:range,observed_request_count:'10',
      completeness:{requests:{status:'known',numerator:'2',denominator:'10'}},as_of:'2026-12-01T20:00:00Z', estimated_upstream_cost}})
    .mockResolvedValueOnce({data:{result:{period:range,report_version:'snapshot',estimated_upstream_cost}}})
  const app = mount(Ledger,{global})
  await flushPromises()
  for (const scope of ['monthly','summary']) {
    const text = app.get('[data-test='+scope+'-cost]').text()
    for (const label of ['USD 1.25','模拟图像','图片成本倍率','人民币折算待核','请求数 · 10','estimate-2']) expect(text).toContain(label)
    expect(text).not.toMatch(/987654|¥0/)
  }
  app.unmount()
})

it('shows provisional USD for an image review without claiming a converted amount', async () => {
  const range = period(new Date(Date.now()+28800000).toISOString().slice(0,7))
  const sample = {
    'estimated_upstream_cost': {
      'report_version': 'cost-estimate-v1',
      'estimated_upstream_cost_by_currency': [
        {
          'amount': '4.2500000000',
          'currency': 'USD',
          'status': 'pending',
          'reason': 'image_account_multiplier_review_required'
        }
      ],
      'estimated_upstream_cost_cny': {
        'amount': null,
        'currency': null,
        'status': 'pending',
        'reason': 'no_exchange_rate_with_source_and_observed_at'
      },
      'methodology': 'usage_logs.total_cost * COALESCE(account_rate_multiplier, 1); estimate only, separate from supplier evidence',
      'request_count': '3',
      'pending_image_multiplier_accounts': [
        {
          'account_name': 'synthetic-image-account',
          'reason': 'image_usage_multiplier_is_1_or_missing; verify manually'
        }
      ],
      'currency_conversion': 'USD to CNY is not applied without a rate source and observation timestamp'
    }
  }
  get.mockResolvedValueOnce({data:{capabilities}})
    .mockResolvedValueOnce({data:{schema_version:'0.2-read-2',period:range,observed_request_count:'3',
      completeness:{requests:{status:'known',numerator:'3',denominator:'3'}},as_of:'2026-12-01T20:00:00Z', ...sample}})
    .mockResolvedValueOnce({data:{result:{period:range,report_version:'snapshot',...sample}}})
  const app = mount(Ledger,{global})
  await flushPromises()
  for (const scope of ['monthly','summary']) {
    const text = app.get('[data-test='+scope+'-cost]').text()
    for (const label of ['USD 4.25','图片成本倍率待核','人民币折算待核','缺少可核实来源和时间的汇率','synthetic-image-account']) {
      expect(text).toContain(label)
    }
    expect(text).not.toMatch(/¥|no_exchange_rate|verify manually/)
  }
  app.unmount()
})
