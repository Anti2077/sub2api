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
 expect(w.find('form').exists()).toBe(false)
 await w.setProps({cap:{permissions:['ledger:read','ledger:evidence'],features}})
 await w.get('select').setValue(String(n+8))
 for(const [j,v] of [...values,'ref','test'].entries())await w.findAll('input')[j].setValue(v)
 const post=vi.spyOn(apiClient,'post').mockRejectedValueOnce({status:403})
 await w.get('form').trigger('submit')
 await flushPromises()
 const [url,body]=post.mock.calls[0]
 expect(url).toBe('/admin/operating-ledger/'+route+'/preview')
 if(kind)expect(body).toMatchObject({kind,expected_versions:{[n>=4?'allocation:8':'lot:7']:'1'}})
 if(kind==='gift')expect(body).toMatchObject({amount:'0.00',currency:'CNY'})
 if(kind==='unknown')for(const k of ['amount','currency','sale_id'])expect(body).not.toHaveProperty(k)
 if(n>=4)expect(body).toMatchObject({expected_versions:{['procurement:'+id]:'2'}})
 expect(w.text()).toContain('无操作权限')
 w.unmount()
 vi.restoreAllMocks()
}))
it('displays negative matched contribution while margin remains unknown',async()=>{
 const range=period(new Date(Date.now()+28800000).toISOString().slice(0,7))
 vi.spyOn(apiClient,'get')
 .mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',permissions:['ledger:read'],read_only:true,features:{payment_source_observations:true,summary:true,recorded_monthly_subtotals:true}}}})
 .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:'1',as_of:range.from,completeness:{requests:{}}}})
 .mockResolvedValueOnce({data:{result:{provider_receipt_observations:[{currency:null,paid_amount:'0',order_count:'1'},{currency:'USD',paid_amount:'12.20',order_count:'2'}],period:range,report_version:id,evidenced_consumption:{paired_contribution:{amount:'-2.00',currency:'CNY',status:'known'},revenue:{amount:'0',currency:'CNY',status:'known'}}}}})
 const w=mount(Ledger,{global})
 await flushPromises()
 for(const v of [id,'币种待核 0','USD 12.20','¥-2.00','¥0','配对贡献不代表净利润']) expect(w.text()).toContain(v)
 expect(w.findAll('article')[0].text()).toContain('待核')
 w.unmount()
 vi.restoreAllMocks()
})

import History from '../LedgerHistory.vue'
const oldId='22222222-2222-4222-8222-222222222222'
const amendments:[string,string,string[],Record<string,unknown>][]=[
 ['sale-amendments','sales',[id,'4','0'],{target_id:id,final_total:'0',currency:'CNY',expected_versions:{['sale:'+id]:'4'}}],
 ['adjustments','adjust',[id,'4','1',at],{target_id:id,target_type:'procurement',kind:'cash_refund',amount:'1',currency:'CNY',effective_at:at+':00+08:00',expected_versions:{['procurement:'+id]:'4'}}],
 ['cost-evidence','evidence',['5','1',oldId,'2',id,'3','0.0000000001'],{target_id:'5',previous_procurement_id:oldId,procurement_id:id,kind:'known',amount:'0.0000000001',currency:'CNY',expected_versions:{'allocation:5':'1',['procurement:'+oldId]:'2',['procurement:'+id]:'3'}}]
]
amendments.forEach(([route,scope,values,payload],i)=>it('checks grant, preview and commit '+route,async()=>{
 const features={sale_amendments:true,procurement_refunds:true,cost_evidence_transfers:true}
 const w=mount(Write,{global,props:{cap:{permissions:['ledger:read'],features}}})
 expect(w.find('form').exists()).toBe(false)
 await w.setProps({cap:{permissions:['ledger:'+scope],features}})
 await w.get('select').setValue(String(14+i))
 for(const [j,v] of [...values,'ref','test'].entries())await w.findAll('input')[j].setValue(v)
 const post=vi.spyOn(apiClient,'post').mockResolvedValueOnce({data:{result:{preview_token:'t',payload,expires_at:at}}}).mockResolvedValueOnce({data:{result:{status:'succeeded'}}})
 for(let j=0;j<2;j++){await w.get('form').trigger('submit');await flushPromises()}
 expect(post.mock.calls[0]).toEqual(['/admin/operating-ledger/'+route+'/preview',{...payload,external_ref:'ref',reason:'test'}])
 expect(post.mock.calls[1]).toEqual(['/admin/operating-ledger/'+route,{preview_token:'t',idempotency_key:expect.any(String)}])
 expect(w.emitted('saved')).toHaveLength(1)
 w.unmount()
 vi.restoreAllMocks()
}))
it('keeps filters on journal pagination and distinguishes null from zero',async()=>{
 const w=mount(History,{global})
 const get=vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{result:{items:[{net_received:'0',overpayment:null}],next_cursor:'second'}}}).mockResolvedValueOnce({data:{result:{items:[]}}})
 await w.get('input').setValue(id)
 await w.get('form').trigger('submit')
 await flushPromises()
 expect(w.text()).toContain('待核')
 expect(w.text()).toContain('净实收0')
 await w.findAll('button')[1].trigger('click')
 await flushPromises()
 expect(Object.fromEntries(get.mock.calls[1][1]?.params)).toEqual({target_type:'sale',target_id:id,cursor:'second'})
 w.unmount()
 vi.restoreAllMocks()
})
it('requests an immutable monthly version with read access',async()=>{
 const range=period('2026-12')
 const get=vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',permissions:['ledger:read'],read_only:true,features:{summary:true,recorded_monthly_subtotals:true,immutable_report_versions:true}}}})
 .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:'1',as_of:range.from,completeness:{requests:{}}}})
 .mockResolvedValueOnce({data:{result:{period:range,report_version:id,evidenced_consumption:{coverage:{paired:{numerator:'0',denominator:'10',status:'known'}}}}}})
 const r=await (await import('@/api/admin/ledger')).readMonth('2026-12',new AbortController().signal,id)
 expect(get.mock.calls[2][1]?.params.get('version')).toBe(id)
 expect(r.evidence?.coverage?.paired.numerator).toBe('0')
 expect(r.cap).toBeUndefined()
 vi.restoreAllMocks()
})
it.each(['payment-states','payment-receipts'])('orders pagination %s',async path=>{
 const w=mount(History,{global,props:{paymentSources:true}})
 const get=vi.spyOn(apiClient,'get').mockResolvedValue({data:{result:{items:[{income_origin:'automatic',income_evidence_id:null,revenue:'0'}],next_cursor:'page2'}}})
 await w.get('select').setValue(path==='payment-states'?'10':'9')
 await w.get('input').setValue('42')
 await w.get('form').trigger('submit')
 await flushPromises()
 expect(w.text()).toContain('收入来源automatic')
 expect(w.text()).toContain('收入0')
 await w.findAll('button')[1].trigger('click')
 expect(get.mock.calls[1][0]).toBe('/admin/operating-ledger/'+path)
 expect(Object.fromEntries(get.mock.calls[1][1]?.params)).toEqual({target_type:'order',target_id:'42',cursor:'page2'})
 await w.setProps({paymentSources:false})
 expect(w.findAll('option')).toHaveLength(9)
 w.unmount()
 vi.restoreAllMocks()
})

it.each([['inactive','activate'],['active','pause'],['paused','resume']])('guards runtime %s and submits the observed version',async(status,kind)=>{
  const runtime={status,version:'9'}
  const features={runtime_control:true}
  const w=mount(Write,{global,props:{runtime,cap:{features,permissions:['ledger:read','ledger:sales']}}})
  expect(w.find('form').exists()).toBe(false)
  await w.setProps({cap:{features,permissions:['ledger:runtime']}})
  await w.get('select').setValue('17')
  await w.get('input').setValue('test')
  const post=vi.spyOn(apiClient,'post').mockResolvedValueOnce({data:{result:{preview_token:id}}})
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(post).toHaveBeenCalledWith(expect.stringMatching(/runtime\/preview$/),{kind,reason:'test',expected_versions:{'runtime:1':'9'}})
  w.unmount()
  vi.restoreAllMocks()
})
it('does not substitute live processing for historical data',async()=>{
  const {readMonth}=await import('@/api/admin/ledger')
  const range=period('2026-12')
  const get=vi.spyOn(apiClient,'get')
    .mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',permissions:['ledger:read'],read_only:true,
      features:{summary:true,runtime_status:true,immutable_report_versions:true,recorded_monthly_subtotals:true}}}})
    .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:'1',as_of:range.from,completeness:{requests:{}}}})
    .mockResolvedValueOnce({data:{result:{period:range,report_version:id,runtime:{status:'paused'}}}})
  const r=await readMonth('2026-12',new AbortController().signal,id)
  expect(r.snapshot?.status).toBe('paused')
  expect(r.live).toBeUndefined()
  expect(r.cap).toBeUndefined()
  expect(get).toHaveBeenCalledTimes(3)
  vi.restoreAllMocks()
})

it.each([
  [18, ['7','3',id,'2','0.0000000001'], {kind:'known',amount:'0.0000000001',currency:'CNY'}],
  [19, ['7','3',id,'2'], {kind:'unknown'}],
  [20, ['7','3',oldId,'4',id,'2','0'], {kind:'known',amount:'0',currency:'CNY',previous_procurement_id:oldId}],
] as const)('binds request and procurement versions for action %s',async(action,values,payload)=>{
  const features={request_cost_evidence:true}
  const w=mount(Write,{global,props:{cap:{features,permissions:['ledger:read']}}})
  expect(w.find('form').exists()).toBe(false)
  await w.setProps({cap:{features,permissions:['ledger:evidence']}})
  await w.get('select').setValue(String(action))
  for(const [j,v] of [...values,'proof','verify'].entries()) await w.findAll('input')[j].setValue(v)
  const post=vi.spyOn(apiClient,'post').mockResolvedValueOnce({data:{result:{preview_token:'sample',expires_at:at,payload}}}).mockResolvedValueOnce({data:{result:{status:'succeeded'}}})
  for(let j=0;j<2;j++){await w.get('form').trigger('submit');await flushPromises()}
  expect(post.mock.calls[0]).toEqual(['/admin/operating-ledger/request-cost-evidence/preview',{
    ...payload,target_id:'7',procurement_id:id,reason:'verify',external_ref:'proof',
    expected_versions:{'billing-fact:7':'3',['procurement:'+id]:'2',...(action===20?{['procurement:'+oldId]:'4'}:{})}
  }])
  expect(post.mock.calls[1]).toEqual(['/admin/operating-ledger/request-cost-evidence',{preview_token:'sample',idempotency_key:expect.any(String)}])
  w.unmount()
  vi.restoreAllMocks()
})
it('keeps original currency and settlement evidence separate from CNY',async()=>{
  const w=mount(Write,{global,props:{cap:{features:{procurements:true},permissions:['ledger:evidence']}}})
  await w.get('select').setValue('21')
  for(const [j,v] of ['vendor','7.20',at,'purchase','1.00','USD','7.20','bank','check'].entries()) await w.findAll('input')[j].setValue(v)
  const post=vi.spyOn(apiClient,'post').mockRejectedValueOnce({status:422})
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(post.mock.calls[0]).toEqual(['/admin/operating-ledger/procurements/preview',{supplier:'vendor',amount:'7.20',paid_at:at+':00+08:00',currency:'CNY',external_ref:'purchase',original_amount:'1.00',original_currency:'USD',exchange_rate:'7.20',exchange_ref:'bank',reason:'check'}])
  expect(w.findAll('input')[7].element.value).toBe('bank')
  w.unmount()
  vi.restoreAllMocks()
})
it.each([true,false])('gates cost and source coverage on read permissions %s',async allowed=>{
  const {readMonth}=await import('@/api/admin/ledger')
  const range=period('2026-12')
  const costs={known_requests:'0',unknown_requests:'1',known_cost:{status:'unknown',amount:null,currency:'CNY'}}
  const contexts={captured_contexts:'1',missing_contexts:'0'}
  vi.spyOn(apiClient,'get')
    .mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',permissions:['ledger:read'],read_only:true,
      features:{summary:true,request_context_snapshots:allowed,request_cost_reporting:allowed,recorded_monthly_subtotals:true}}}})
    .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:'1',as_of:range.from,completeness:{requests:{}}}})
    .mockResolvedValueOnce({data:{result:{period:range,request_costs:costs,request_contexts:contexts}}})
  const r=await readMonth('2026-12',new AbortController().signal)
  expect(r.requests).toEqual(allowed?{contexts,costs}:{})
  expect(r.cap).toBeUndefined()
  vi.restoreAllMocks()
})

it.each([
  ['0', 'unknown', null, '待核'],
  ['1', 'known', '0.0000000000', '¥0.0000000000'],
  ['1', 'known', null, '待核'],
  ['1', 'known', '0.6000000000', '¥0.6000000000'],
] as const)('renders supplier coverage %s %s %s without implying profit', async (known, status, amount, display) => {
  const get = vi.spyOn(apiClient, 'get').mockImplementation(async (url, config) => {
    const range = Object.fromEntries(config?.params ?? [])
    if (url.endsWith('/capabilities')) return { data: { capabilities: {
      schema_version: '0.2-write-1', read_only: true, permissions: ['ledger:read'],
      features: { summary: true, recorded_monthly_subtotals: true, request_cost_reporting: true, request_context_snapshots: true },
    } } } as never
    if (url.endsWith('/summary')) return { data: { schema_version, period: range, observed_request_count: '2', as_of: range.from, completeness: { requests: {} } } } as never
    return { data: { result: { period: range,
      request_contexts: { captured_contexts: '1', missing_contexts: '1', subscription_requests:'1', missing_subscription_source:'0', benefit_requests:'0' },
      request_costs: { known_requests: known, unknown_requests: known === '0' ? '2' : '1', known_cost: { status, amount, currency: amount === null ? null : 'CNY' } },
    } } } as never
  })
  const app = mount(Ledger, { global })
  try {
    await flushPromises()
    expect(app.text()).toContain('仅已知部分 ' + display)
    expect(app.text()).toContain('请求来源 · 已记录 / 缺失 1 / 1')
    expect(app.text()).toContain('订阅请求 / 缺少来源 · 1 / 0')
    expect(app.text()).toContain('权益请求 / 缺少回执 · 0 / 待核')
    expect(app.text()).toContain('待处理钱包事件（全部月份）')
    expect(app.text()).toContain('收入、成本和毛利待核')
    expect(app.findComponent(Write).find('form').exists()).toBe(false)
    if (display === '待核') expect(app.text()).not.toContain('¥0')
  } finally {
    app.unmount()
    get.mockRestore()
  }
})

it('looks up all-month wallet progress without treating zero as missing', async () => {
  const w = mount(History, {global, props:{walletReview:true}})
  const get = vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{result:{items:[
    {wallet_id:'82',event_seq:'5',processed_seq:'5',unattributed_event_count:'0',available_difference:null},
  ]}}})
  try {
    await w.get('select').setValue('9')
    await w.get('input').setValue('82')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(get.mock.calls[0][0]).toBe('/admin/operating-ledger/pending')
    expect(Object.fromEntries(get.mock.calls[0][1]?.params)).toEqual({target_type:'wallet',target_id:'82'})
    expect(w.text()).toContain('这里列出全部钱包')
    expect(w.text()).toContain('来源待核事件数0')
    expect(w.text()).toContain('可用额度差额待核')
  } finally { w.unmount(); get.mockRestore() }
})

it.each([
 ['recorded', true, '2026-12-01T00:00:00Z → 2026-12-08T00:00:00Z'],
 ['unknown_not_captured', false, '未采集，待核'],
 ['unknown_invalid_term', true, '待核'],
 ['no_extension', false, '未延长'],
 ['legacy', false, '待核']
] as const)('subscription receipt source %s', async (status, captured, expected) => {
 const w = mount(History, { global, props: { paymentSources: true } })
 const receipt = { order_id: '42', wallet_id: '8', currency: 'USD', paid_amount: '0.0000000000' }
 const grant = { term_status: status, subscription_id: '9876543210987654321',
   grant_starts_at: '2026-12-01T00:00:00Z', grant_expires_at: '2026-12-08T00:00:00Z',
   receipt_snapshot: captured ? receipt : null, recognized_revenue: null }
 const item = { ...receipt, paid_amount: '70', order_type: 'subscription', recognized_revenue: null,
   ...(status === 'legacy' ? {} : { subscription_grant: grant }) }
 vi.spyOn(apiClient, 'get').mockResolvedValue({ data: { result: { items: [item,
   { order_type: 'balance', subscription_grant: null }] } } })
 await w.get('select').setValue('9')
 await w.get('form').trigger('submit')
 await flushPromises()
 const [first, second] = w.findAll('dl')
 expect(first.text()).toContain('实授期间' + expected)
 expect(first.text()).toContain('原币收款快照' + (captured ? 'USD 0.0000000000' : '待核'))
 expect(first.text()).toContain('已确认收入待核')
 expect(first.text().includes('9876543210987654321')).toBe(status === 'recorded')
 if (status !== 'recorded') expect(first.text()).not.toContain('2026-12')
 expect(second.text()).not.toMatch(/实授期间|subscription_grant/)
 w.unmount()
})

it.each(['unknown_legacy_audit','unknown_unsupported_term','recorded'])('reject reversed term and mismatched snapshot %s', async term_status => {
 const w = mount(History, { global, props: { paymentSources: true } })
 const item = { order_type:'subscription', order_id:'42', wallet_id:'8', recognized_revenue:null, cash_refund:null,
   subscription_grant:{ term_status, grant_starts_at:'2026-12-08T00:00:00Z', grant_expires_at:'2026-12-01T00:00:00Z',
    receipt_snapshot:{ order_id:'42', wallet_id:'9', currency:'USD', paid_amount:'210.0000000000' } } }
 vi.spyOn(apiClient,'get').mockResolvedValue({data:{result:{items:[item]}}})
 await w.get('select').setValue('9')
 await w.get('form').trigger('submit')
 await flushPromises()
 const row = w.get('dl').text()
 expect(row).toContain('实授期间待核')
 expect(row).toContain('原币收款快照待核')
 expect(row).toContain('现金退款待核')
 expect(row).not.toMatch(/2026-12|210\.000/)
 w.unmount()
})

import FinancialPanel from '../LedgerFinancial.vue'
import fixture from './financial.fixture.json'
import { readMonth as loadFinancialMonth } from '@/api/admin/ledger'
const { report, page } = fixture
const version = page.report_version
const financialPanel = () => mount(FinancialPanel, { global, props: { version, report, allowed: true } })

it('replays the PG snapshot, preserves signed contributions and binds cursor to metric and version', async () => {
 const w = financialPanel()
 expect(w.text()).toContain('¥-0.0100000000')
 expect(w.text()).toContain('¥0.0000000000')
 expect(w.text()).toContain('双侧已知 / 捕获请求 1 / 3')
 expect(w.text()).toContain('支付、退款和汇率未核对')
 const get = vi.spyOn(apiClient,'get').mockResolvedValueOnce({data:{result:{...page,next_cursor:'more'}}})
   .mockResolvedValueOnce({data:{result:{...page,items:[]}}})
 await w.findAll('article button')[4].trigger('click')
 await flushPromises()
 expect(w.get('li').text()).toContain('收入')
 expect(w.text()).toContain('¥-0.0200000000')
 expect(w.findAll('li strong').filter(n=>n.text()==='待核')).toHaveLength(2)
 await w.findAll('button')[5].trigger('click')
 await flushPromises()
 expect(get.mock.calls.at(-1)?.[0]).toBe('/admin/operating-ledger/financial-entries')
 expect(Object.fromEntries(get.mock.calls.at(-1)?.[1]?.params)).toEqual({version,metric:'operating_profit',cursor:'more'})
 expect(w.text()).toContain('此版本无明细行')
 w.unmount()
 vi.restoreAllMocks()
})

it.each([true,false])('gates monthly fields and detail access %s', async allowed=>{
 const range=period('2026-12')
 vi.spyOn(apiClient,'get')
 .mockResolvedValueOnce({data:{capabilities:{permissions:['ledger:read'],schema_version:'0.2-write-1',features:{
   summary:true,recorded_monthly_subtotals:true,financial_monthly:allowed,financial_entries:false}}}})
 .mockResolvedValueOnce({data:{schema_version,period:range,observed_request_count:"3",as_of:range.from,completeness:{requests:{}}}})
 .mockResolvedValueOnce({data:{result:{period:range,report_version:version,financial:report}}})
 const data=await loadFinancialMonth('2026-12',new AbortController().signal)
 expect(data.financial).toEqual(allowed?report:undefined)
 expect(data.detailsAllowed).toBe(false)
 const w=financialPanel()
 await w.setProps({allowed:false})
 expect(w.find('button').exists()).toBe(false)
 w.unmount()
 vi.restoreAllMocks()
})

it('keeps full captured coverage partial, clears missing fields, limited and legacy reports',async()=>{
 const w=financialPanel()
 await w.setProps({report:{...report,operating_profit:{...report.operating_profit,coverage:{...report.operating_profit.coverage,numerator:'3'}}}})
 expect(w.text()).toContain('3 / 3')
 expect(w.text()).toContain('全站收入和利润待核')
 await w.setProps({report:{}})
 expect(w.text()).not.toContain('¥')
 await w.setProps({report:{...report,entries_available:false}})
 expect(w.text()).toContain('缩小期间')
 expect(w.find('button').exists()).toBe(false)
 expect(w.text()).not.toContain('¥')
 await w.setProps({report:null})
 expect(w.text()).toContain('此版本未提供试算')
 w.unmount()
})

it.each([['LEDGER_REPORT_FEATURE_UNAVAILABLE','旧版快照'],['LEDGER_FINANCIAL_DETAILS_UNAVAILABLE','缩小期间'],['403','无明细权限'],['stale','读取失败']])('rejects unavailable or inconsistent details %s',async(reason,message)=>{
 const w=financialPanel()
 const get=vi.spyOn(apiClient,'get')
 if(reason==='stale') get.mockResolvedValueOnce({data:{result:{...page,report_version:id}}})
 else get.mockRejectedValueOnce({status:reason==='403'?403:409,reason})
 await w.findAll('article button')[4].trigger('click')
 await flushPromises()
 expect(w.get('[role=alert]').text()).toContain(message)
 expect(w.find('li strong').exists()).toBe(false)
 w.unmount()
 vi.restoreAllMocks()
})

it('discards late responses after switching versions and revoking access',async()=>{
 const w=financialPanel()
 let finish!: () => void
 const get=vi.spyOn(apiClient,'get').mockImplementationOnce(()=>new Promise(resolve=>{
   finish=()=>resolve({data:{result:page}} as never)
 }))
 await w.findAll('article button')[4].trigger('click')
 expect(w.get('[role=status]').text()).toContain('读取中')
 await w.setProps({version:id,allowed:false,report:null})
 expect(get.mock.calls[0][1]?.signal?.aborted).toBe(true)
 finish()
 await flushPromises()
 expect(w.text()).not.toContain(version)
 expect(w.find('li strong').exists()).toBe(false)
 w.unmount()
 vi.restoreAllMocks()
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
