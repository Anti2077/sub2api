import { it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { money, period } from '@/api/admin/ledger'
import Ledger from '../OperatingLedger.vue'
import Receipt from '../LedgerReceipt.vue'
vi.mock('@/i18n', () => ({ getLocale: () => 'zh' }))
vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<slot />' },
}))
const global = {
  plugins: [
    createI18n({
      legacy: false,
      locale: 'zh',
      messages: { zh: { nav: { ledger: '经营核算' } } },
    }),
  ],
}
const schema_version = '0.2-read-2'
it('encodes Beijing period through the real interceptor and clears stale rows', async () => {
  const urls: string[] = []
  let mode = 'ok'
  apiClient.defaults.adapter = async (config) => {
    const url = apiClient.getUri(config)
    urls.push(url)
    const cap = url.includes('capabilities')
    if (!cap && mode === 'error') throw { status: 503 }
    const query = new URL(url, 'https://example.invalid').searchParams
    const data = cap
      ? {
          capabilities: {
            schema_version,
            permissions: mode === 'deny' ? [] : ['ledger:read'],
            features: { summary: true, monetary_reporting: false },
          },
        }
      : {
          schema_version,
          period: Object.fromEntries(query),
          as_of: new Date().toISOString(),
          observed_request_count: mode === 'empty' ? '0' : '42',
          pending_count: null,
          completeness: {
            requests: {
              status: mode === 'empty' ? 'not_applicable' : 'known',
              numerator: '0',
              denominator: '42',
            },
          },
        }
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: {},
      data: { code: 0, data },
    }
  }
  const app = mount(Ledger, { global })
  await flushPromises()
  expect(urls[0]).toMatch(/capabilities$/)
  expect(urls[1]).toContain('%2B08%3A00&')
  expect(urls[1]).toContain('timezone=Asia%2FShanghai')
  expect(app.text()).toContain('0 / 42')
  expect(app.text().match(/待核/g)?.length).toBeGreaterThanOrEqual(7)
  mode = 'error'
  await app.get('button').trigger('click')
  await flushPromises()
  expect(app.text()).toContain('读取失败')
  expect(app.text()).not.toContain('0 / 42')
  mode = 'empty'
  await app.get('button').trigger('click')
  await flushPromises()
  expect(app.text()).toContain('不适用')
  mode = 'deny'
  await app.get('button').trigger('click')
  await flushPromises()
  expect(app.text()).toContain('没有经营核算读取权限')
  expect(urls).toHaveLength(7)
  app.unmount()
})
it('rolls over December', () =>
  expect(period('2026-12').to).toBe('2027-01-01T00:00:00+08:00'))
it.each([
  ['known', '0', '¥0'],
  ['unknown', null, '待核'],
  ['pending', null, '待处理'],
  ['known', null, '待核'],
  ['not_applicable', null, '—'],
])('amount %s %s', (status, amount, expected) => {
  expect(
    money({ status: status!, amount, currency: 'CNY' }, '待核', '待处理', '—'),
  ).toBe(expected)
})
it('keeps invalid input and replays identical free receipt after lost response', async () => {
  const submit = vi
    .fn()
    .mockRejectedValueOnce(new Error())
    .mockResolvedValue('demo-1')
  const app = mount(Receipt, { global, props: { target: 'demo', submit } })
  const inputs = app.findAll('input')
  await inputs[0].setValue('0.001')
  await inputs[2].setValue('赠送')
  await app.get('form').trigger('submit')
  expect(inputs[0].element.value).toBe('0.001')
  expect(submit).not.toHaveBeenCalled()
  await inputs[1].setValue(true)
  await app.get('form').trigger('submit')
  const confirm = app.get('.btn-primary')
  await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
  await flushPromises()
  expect(submit).toHaveBeenCalledTimes(1)
  await app.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(submit.mock.calls[0]).toEqual(submit.mock.calls[1])
  expect(app.text()).toContain('demo-1 · ¥0')
})
it('only displays the latest month when responses arrive out of order', async () => {
  let finish!: () => void
  const slow = new Promise<void>((resolve) => {
    finish = resolve
  })
  const get = vi
    .spyOn(apiClient, 'get')
    .mockImplementation(async (url, config) => {
      if (url.endsWith('capabilities'))
        return {
          data: {
            capabilities: {
              schema_version,
              permissions: ['ledger:read'],
              features: { summary: true },
            },
          },
        } as never
      const range = Object.fromEntries(config?.params)
      if (range.from.startsWith('2024-01')) await slow
      return {
        data: {
          schema_version,
          period: range,
          request_id: range.from,
          as_of: new Date().toISOString(),
          observed_request_count: '1',
          completeness: {
            requests: { status: 'known', numerator: '0', denominator: '1' },
          },
        },
      } as never
    })
  const app = mount(Ledger, { global })
  await app.get('input').setValue('2024-01')
  await flushPromises()
  await app.get('input').setValue('2024-02')
  await flushPromises()
  finish()
  await flushPromises()
  expect(app.get('footer').text()).toContain('2024-02-01')
  app.unmount()
  get.mockRestore()
})

import Write from '../LedgerWrite.vue'
const cap = {
  permissions: [
    'ledger:batches',
    'ledger:sales',
    'ledger:expense',
    'ledger:adjust',
  ],
  features: Object.fromEntries(
    [
      'redeem_batches',
      'sales',
      'expenses',
      'expense_payments',
      'expense_reversals',
      'cash_refund_recording',
    ].map((k) => [k, true]),
  ),
}
const id = '11111111-1111-4111-8111-111111111111'
const at = '2026-12-31T23:59'
const rows: [string, string[]][] = [
  ['redeem-batches', ['3', '1', '']],
  ['sales', ['21:1,22:2', '10', '3', at]],
  ['sales', [id, '1', '7', at]],
  ['expenses', ['hosting', '0', at]],
  ['expenses/' + id + '/payments', [id, '1', '1', at]],
  ['expenses/' + id + '/reversals', [id, '2', at]],
  ['adjustments', [id, '1', '1', at]],
  ['adjustments', [id, '2', '1', at]],
]
rows.forEach(([path, values], i) =>
  it('preview and recover ' + i, async () => {
    vi.restoreAllMocks()
    const w = mount(Write, { global, props: { cap } })
    await w.get('select').setValue(String(i))
    for (const [j, v] of [...values, 'test'].entries())
      await w.findAll('input')[j].setValue(v)
    const post = vi
      .spyOn(apiClient, 'post')
      .mockResolvedValueOnce({
        data: {
          result: {
            preview_token: 'token',
            expires_at: '2027-01-01T00:00:00Z',
            payload: {},
          },
        },
      })
      .mockRejectedValueOnce({ status: 503 })
      .mockResolvedValueOnce({ data: { result: { status: 'succeeded' } } })
    const get = vi
      .spyOn(apiClient, 'get')
      .mockResolvedValueOnce({ data: { result: { status: 'not_found' } } })
    const submit = async () => {
      await w.get('form').trigger('submit')
      await flushPromises()
    }
    await submit()
    expect(post.mock.calls[0][0]).toBe(
      '/admin/operating-ledger/' + path + '/preview',
    )
    if (i === 0)
      expect(post.mock.calls[0][1]).not.toHaveProperty('expected_total')
    if (i === 3)
      expect(post.mock.calls[0][1]).toMatchObject({
        amount: '0',
        incurred_at: at + ':00+08:00',
      })
    await submit()
    expect(w.text()).toContain('查单')
    await submit()
    expect(get).toHaveBeenCalledOnce()
    expect(post.mock.calls[1]).toEqual(post.mock.calls[2])
    expect(w.emitted('saved')).toHaveLength(1)
    w.unmount()
    vi.restoreAllMocks()
  }),
)
it.each([403, 409])('preserves denied or expired entry %i', async (status) => {
  const w = mount(Write, { global, props: { cap } })
  await w.get('select').setValue('3')
  for (const [j, v] of ['hosting', '0', at, 'test'].entries())
    await w.findAll('input')[j].setValue(v)
  vi.spyOn(apiClient, 'post')
    .mockResolvedValueOnce({
      data: {
        result: { preview_token: 't', expires_at: '2026-01-01', payload: {} },
      },
    })
    .mockRejectedValueOnce({ status })
  for (let n = 0; n < 2; n++) {
    await w.get('form').trigger('submit')
    await flushPromises()
  }
  expect(w.text()).toContain(status === 403 ? '无操作权限' : '预览过期')
  expect(w.findAll('input')[1].element.value).toBe('0')
  expect(w.emitted('saved')).toBeUndefined()
  vi.restoreAllMocks()
  w.unmount()
})
it('reads write capabilities with legacy summary and partial monthly totals', async () => {
  const range = period('2026-12')
  vi.spyOn(apiClient, 'get')
    .mockResolvedValueOnce({
      data: {
        capabilities: {
          schema_version: '0.2-write-1',
          permissions: ['ledger:read'],
          read_only: false,
          features: { summary: true, recorded_monthly_subtotals: true },
        },
      },
    })
    .mockResolvedValueOnce({
      data: {
        schema_version,
        period: range,
        observed_request_count: '0',
        as_of: range.from,
        completeness: { requests: {} },
      },
    })
    .mockResolvedValueOnce({
      data: {
        result: {
          period: range,
          cash_in: { status: 'known', known_total: '0', currency: 'CNY' },
        },
      },
    })
  const { readMonth } = await import('@/api/admin/ledger')
  const r = await readMonth('2026-12', new AbortController().signal)
  expect(range.to).toBe('2027-01-01T00:00:00+08:00')
  expect(r.totals?.cash_in.amount).toBe('0')
  expect(r.totals?.actual_cost).toBeUndefined()
  vi.restoreAllMocks()
})

it.each([
  { permissions: ['ledger:read'], count: 0 },
  { permissions: ['ledger:read', 'ledger:sales'], count: 2 },
  { permissions: ['ledger:read', ...cap.permissions], count: 8 }
])('monthly and allowed actions $count', async ({permissions, count}) => {
  const month = new Date(Date.now()+28800000).toISOString().slice(0,7)
  const range = period(month)
  const get = vi.spyOn(apiClient,'get')
    .mockResolvedValueOnce({data:{capabilities:{
      schema_version:'0.2-write-1',permissions,read_only:count===0,
      features:{...cap.features,summary:true,operation_lookup:true,recorded_monthly_subtotals:true}
    }}})
    .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:'1',as_of:range.from,completeness:{requests:{}}}})
    .mockResolvedValueOnce({data:{result:{period:range,cash_in:{status:'known',currency:'CNY',known_total:'12.00'}}}})
  const w=mount(Ledger,{global})
  await flushPromises()
  expect(get.mock.calls[2][0]).toMatch(/monthly$/)
  expect(w.text()).toContain('¥12.00')
  expect(w.findAll('option:not([disabled])')).toHaveLength(count)
  expect(w.find('form').exists()).toBe(count>0)
  expect(w.findAll('article')[0].text()).toContain('待核')
  w.unmount()
  vi.restoreAllMocks()
})
const evidenceCases:[string,string[],string][]=[
 ['procurements',['vendor','10',at],''],
 ['income-evidence',['7','1',id,'2','10'],'sale'],
 ['income-evidence',['7','1'],'gift'],
 ['income-evidence',['7','1'],'unknown'],
 ['cost-evidence',['8','1',id,'2','0.0000000001'],'known'],
 ['cost-evidence',['8','1',id,'2'],'unknown']
]
evidenceCases.forEach(([route,values,kind],n)=>it('evidence payload '+n, async()=>{
 const features={procurements:true,income_evidence:true,cost_evidence:true}
 const w=mount(Write,{global,props:{cap:{permissions:['ledger:read'],features}}})
 expect(w.find('form').ex…5565 tokens truncated…ocks()
})

import subReport from './sub48.json'
const financeCap = {permissions:['ledger:read','ledger:finance'],features:{
 subscription_settlements:true,subscription_refunds:true,subscription_refund_reversals:true,financial_cutover:true,operation_lookup:true}}
const cashRow = {currency:'CNY',amount:'-0.25',status:'known'}
it('renders subscription snapshot and keeps mixed units independent from site completeness',async()=>{
 const w=financialPanel()
 await w.setProps({report:subReport})
 expect(w.text()).toContain('期初边界已核对')
 expect(w.text()).toContain('结算总额 · ¥0.0000000000')
 expect(w.text()).toContain('捕获订阅收款')
 expect(w.text()).toContain('含期初边界前历史')
 const metric=(unit:string)=>({coverage:{unit,status:'known',numerator:'4',denominator:'4'},known_subtotal:cashRow})
 await w.setProps({report:{...subReport,blocked_reasons:['next_policy'],subscription_cash:{fx_loss:cashRow,fees:null},
  operating_profit:metric('captured_requests_and_subscription_receipts'),operating_expense:metric('recorded_expense_and_settlement_entries'),
  gross_profit:metric('future_unit'),subscription_revenue:metric('captured_subscription_receipts')}})
 expect(w.text()).toContain('汇兑损失 · ¥-0.25')
 expect(w.text()).toContain('手续费 · 待核')
 expect(w.text()).toContain('已登记费用与结算明细')
 expect(w.text()).toContain('捕获请求与订阅收款 4 / 4')
 expect(w.text()).not.toContain('双侧已知')
 expect(w.text()).toContain('全站完整性待核')
 expect(w.text()).toContain('future_unit')
 expect(w.text()).toContain('next_policy')
 expect(w.findAll('article button')).toHaveLength(5)
 await w.setProps({report})
 expect(w.text()).toContain('未切换')
 expect(w.text()).toContain('汇兑损失 · 待核')
 w.unmount()
})
const financeRows=[
 ['subscription-settlements',['42','USD','10.1234567890','70.00','0','2026-12-01T12:00']],
 ['subscription-refunds',['42',id,'1.1234567890','7.00','0.03','2026-12-02T12:00']],
 ['subscription-refund-reversals',[version,id,'2026-12-03T12:00']],
 ['financial-cutover',['2.00000000','0','10.00']]
] as const
async function fillFinance(i:number){
 const w=mount(Write,{global,props:{cap:financeCap}})
 await w.get('select').setValue(String(i+22))
 await flushPromises()
 for(const [j,v] of [...financeRows[i][1],'proof','test'].entries()) await w.findAll('input')[j].setValue(v)
 return w
}
financeRows.forEach(([path],i)=>it('previews, commits and recovers '+path,async()=>{
 vi.restoreAllMocks()
 const get=vi.spyOn(apiClient,'get').mockImplementation(async url=>({data:{result:
  url.includes('operations/') ? {status:'not_found'} : {items:i===3?[]:[{id,order_id:'42',settlement_id:version,reversal_of:null,version:'9007199254740993'}]}}}))
 const post=vi.spyOn(apiClient,'post').mockResolvedValueOnce({data:{result:{preview_token:'receipt',payload:{external_ref:'proof'},expires_at:'2026-12-21T00:00:00Z'}}})
  .mockRejectedValueOnce({status:408}).mockResolvedValueOnce({data:{result:{status:'succeeded'}}})
 const w=await fillFinance(i)
 expect(w.text()).toContain('不发起银行退款')
 const submit=async()=>{await w.get('form').trigger('submit');await flushPromises()}
 await submit()
 expect(post.mock.calls[0][0]).toBe('/admin/operating-ledger/'+path+'/preview')
 const body=post.mock.calls[0][1]
 expect(body).toEqual([
  {target_id:'42',original_currency:'USD',original_amount:'10.1234567890',amount:'70.00',currency:'CNY',fee_cny:'0',paid_at:'2026-12-01T12:00:00+08:00'},
  {target_id:id,original_amount:'1.1234567890',amount:'7.00',currency:'CNY',fee_cny:'0.03',effective_at:'2026-12-02T12:00:00+08:00',expected_versions:{['subscription-settlement:'+id]:'9007199254740993'}},
  {target_id:id,effective_at:'2026-12-03T12:00:00+08:00',expected_versions:{['subscription-refund:'+id]:'9007199254740993'}},
  {kind:'initialize',opening_available_credit:'2.00000000',opening_frozen_credit:'0',opening_deferred_cny:'10.00',expected_versions:{'financial-cutover:1':'1'}}
 ].map(x=>({...x,external_ref:'proof',reason:'test'}))[i])
 expect(w.get('pre').text()).toContain('proof')
 await submit()
 expect(w.text()).toContain('结果待查')
 await submit()
 const commit=post.mock.calls[1][1] as Record<string,string>
 expect(commit).toEqual({preview_token:'receipt',idempotency_key:expect.any(String)})
 expect(post.mock.calls[2][1]).toEqual(commit)
 expect(get.mock.calls.at(-1)?.[0]).toContain('operations/'+commit.idempotency_key)
 expect(get.mock.calls.at(-1)?.[1]?.params.get('operation')).toBe(path)
 expect(w.emitted('saved')).toHaveLength(1)
 w.unmount()
 vi.restoreAllMocks()
}))
it('blocks repeated initialization before preview',async()=>{
 vi.restoreAllMocks()
 vi.spyOn(apiClient,'get').mockResolvedValue({data:{result:{items:[{id:'1'}]}}})
 const post=vi.spyOn(apiClient,'post')
 const w=mount(Write,{global,props:{cap:financeCap}})
 await w.get('select').setValue('25')
 await flushPromises()
 expect(w.text()).toContain('财务期初已初始化')
 expect(w.find('option[value="25"]').exists()).toBe(false)
 await w.get('form').trigger('submit')
 expect(post).not.toHaveBeenCalled()
 w.unmount()
 vi.restoreAllMocks()
})
it.each([409,422])('retains evidence after finance rejection %s',async status=>{
 vi.restoreAllMocks()
 vi.spyOn(apiClient,'post').mockRejectedValue({status})
 const w=await fillFinance(0)
 await w.get('form').trigger('submit')
 await flushPromises()
 expect(w.text()).toContain(status===409?'记录冲突':'登记未通过')
 expect(w.get('input').element.value).toBe('42')
 expect(w.find('pre').exists()).toBe(false)
 w.unmount()
 vi.restoreAllMocks()
})
it('allows read only history with refund and reversal magnitudes',async()=>{
 vi.restoreAllMocks()
 const w=mount(Write,{global,props:{cap:{...financeCap,permissions:['ledger:read']}}})
 expect(w.find('select').exists()).toBe(false)
 const h=mount(History,{global,props:{finance:true}})
 const get=vi.spyOn(apiClient,'get').mockResolvedValue({data:{result:{items:[{cash_cny:'7.00',reversal_of:null},{cash_cny:'7.00',reversal_of:id}]}}})
 for(const [i,path] of ['subscription-settlements','subscription-refunds','financial-cutover'].entries()){
  await h.get('select').setValue(String(i+9))
  await h.get('form').trigger('submit')
  await flushPromises()
  expect(get.mock.calls[i][0]).toContain('/'+path)
  if(i===1){
   expect(h.findAll('dl')[0].text()).toContain('幅值）退款')
   expect(h.findAll('dl')[1].text()).toContain('冲销整笔退款及手续费')
   expect(h.text()).not.toContain('-7.00')
  }
 }
 h.unmount()
 w.unmount()
 vi.restoreAllMocks()
})

it('uses only five supported metrics with one snapshot and signed subscription entries',async()=>{
 vi.restoreAllMocks()
 const w=mount(FinancialPanel,{global,props:{report:subReport,allowed:true,version}})
 const get=vi.spyOn(apiClient,'get')
 for(const [i,metric] of ['recognized_revenue','actual_cost','gross_profit','operating_expense','operating_profit'].entries()){
  get.mockResolvedValueOnce({data:{result:{report_version:version,metric,policy_version:subReport.policy_version,
   items:[{...cashRow,source_type:'subscription_settlement',source_id:id,entry_id:id,metric:'recognized_revenue'}]}}})
  await w.findAll('article button')[i].trigger('click')
  await flushPromises()
  expect(Object.fromEntries(get.mock.calls[i][1]?.params)).toEqual({metric,version})
  expect(w.get('li').text()).toContain('订阅结算')
  expect(w.get('li strong').text()).toBe('¥-0.25')
 }
 expect(get).toHaveBeenCalledTimes(5)
 w.unmount()
 vi.restoreAllMocks()
})
it('checks opening again if another operator initialized during editing',async()=>{
 vi.restoreAllMocks()
 vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{result:{items:[]}}}).mockResolvedValueOnce({data:{result:{items:[{id:'1'}]}}})
 const post=vi.spyOn(apiClient,'post')
 const w=await fillFinance(3)
 await w.get('form').trigger('submit')
 await flushPromises()
 expect(w.text()).toContain('财务期初已初始化')
 expect(post).not.toHaveBeenCalled()
 w.unmount()
 vi.restoreAllMocks()
})
it('blocks reversing another reversal and respects individual feature denial',async()=>{
 vi.restoreAllMocks()
 vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{result:{items:[{id,settlement_id:version,version:'2',reversal_of:version}]}}})
 const post=vi.spyOn(apiClient,'post')
 const w=await fillFinance(2)
 await w.get('form').trigger('submit')
 await flushPromises()
 expect(w.text()).toContain('登记未通过')
 expect(post).not.toHaveBeenCalled()
 await w.setProps({cap:{...financeCap,features:{...financeCap.features,subscription_refund_reversals:false}}})
 expect(w.find('option[value="24"]').exists()).toBe(false)
 expect(w.find('option[value="23"]').exists()).toBe(true)
 w.unmount()
 vi.restoreAllMocks()
})

it.each([
  [{ status: 503 }, '暂不可用'],
  [{ status: 202, reason: 'LEDGER_REPORT_PENDING' }, '正在生成'],
  [{ status: 503, reason: 'LEDGER_REPORT_TIMEOUT' }, '读取超时'],
  [{ status: 0, code: 'ECONNABORTED' }, '读取超时'],
  [{ status: 403 }, '没有经营核算读取权限']
])('shows safe report feedback and resets diagnostics on retry %j', async (failure, message) => {
  const get = vi.spyOn(apiClient, 'get')
    .mockRejectedValueOnce({ ...failure, message: 'SELECT private', metadata: { request_id: 'req-123' } })
    .mockRejectedValueOnce({ status: 503, metadata: { request_id: 'SELECT private' } })
  const app = mount(Ledger, { global })
  try {
    await flushPromises()
    const alert = () => app.get('[role="alert"], [role="status"]').text()
    expect(alert()).toContain(message)
    expect(alert()).toContain('req-123')
    expect(alert()).not.toContain('SELECT')
    const month = app.get<HTMLInputElement>('input[type=month]').element.value
    if (failure.status === 202) await new Promise(resolve => setTimeout(resolve, 2100))
    await app.get('button').trigger('click')
    await flushPromises()
    expect(alert()).not.toMatch(/req-123|SELECT/)
    expect(app.get<HTMLInputElement>('input[type=month]').element.value).toBe(month)
  } finally {
    app.unmount()
    get.mockRestore()
  }
})

it('retries a failed monthly read for the same Beijing month without inventing costs', async () => {
  const range = period('2026-12')
  const cap = { data: { capabilities: { schema_version: '0.2-write-1', permissions: ['ledger:read'],
    features: { summary: true, recorded_monthly_subtotals: true } } } }
  const summary = { data: { schema_version, period: range, observed_request_count: '2',
    completeness: { requests: { status: 'unknown' } }, as_of: '2026-12-23T00:00:00Z' } }
  const get = vi.spyOn(apiClient, 'get').mockRejectedValueOnce({ status: 403 })
    .mockResolvedValueOnce(cap).mockResolvedValueOnce(summary)
    .mockRejectedValueOnce({ status: 503, metadata: { request_id: 'monthly-123' } })
    .mockResolvedValueOnce(cap).mockResolvedValueOnce(summary)
    .mockResolvedValueOnce({ data: { result: { period: range, cash_in: { currency: 'CNY', known_total: '12.50', status: 'known' } } } })
  const app = mount(Ledger, { global })
  try {
    await flushPromises()
    const input = app.get<HTMLInputElement>('input[type=month]')
    if (input.element.value === '2026-12') await app.get('button').trigger('click')
    else await input.setValue('2026-12')
    await flushPromises()
    expect(app.get('[role=alert]').text()).toContain('monthly-123')
    await app.get('button').trigger('click')
    await flushPromises()
    expect(app.find('[role=alert]').exists()).toBe(false)
    expect(app.text()).toContain('¥12.50')
    expect(app.text()).toContain('上游成本待核')
    expect(app.text()).not.toContain('账本尚未初始化')
  } finally {
    app.unmount()
    get.mockRestore()
  }
})
