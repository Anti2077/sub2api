import { beforeEach, expect, it, vi } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { issuePricedCodes, pricingEnabled, unitCents, stockTargets, stockReceiptEnabled, unresolvedWrite } from '@/api/admin/ownerLedger'
import StockReceipt from '../StockReceipt.vue'
import OwnerRules from '../OwnerRules.vue'
import LedgerWrite from '../LedgerWrite.vue'
import Ledger from '../OperatingLedger.vue'
import CodePriceField from '../CodePriceField.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))
const get = vi.mocked(apiClient.get)
const post = vi.mocked(apiClient.post)
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { nav: { ledger: '经营核算' } } } })] }
const cap = {
  schema_version: '0.2-write-1', read_only: false,
  permissions: ['ledger:read','ledger:expense','ledger:batches','ledger:sales','ledger:evidence','ledger:code_delivery'],
  features: { operation_lookup: true, summary: true, expenses: true, priced_codes: true, supplier_pricing: true, courtesy_accounts: true }
}
const target = { id: '21', version: '3', name: '示例一' }
const reply = (result: unknown) => ({ data: { result } })
const preview = reply({ preview_token: 'preview', affected: 9, skipped: 2 })
const success = reply({ status: 'succeeded' })
async function click(app: VueWrapper, label: string) {
  await app.findAll('button').find(item => item.text().includes(label))!.trigger('click')
  await flushPromises()
}
beforeEach(() => {
  vi.resetAllMocks()
  get.mockResolvedValue(reply({ items: [target] }))
})

it('calculates per-code cents, not face value, without recording stock as cash', async () => {
  const app = mount(CodePriceField, { global, props: { mode: 'paid', price: '0.29', count: 3 } })
  expect(app.text()).toContain('¥0.87')
  await app.setProps({ mode: 'stock' })
  expect(app.text()).toContain('不计收款')
  await app.setProps({ mode: 'gift' })
  expect(app.text()).toContain('¥0.00')
  expect(app.find('input').exists()).toBe(false)
  for (const amount of ['0','1.001','-1','1e2','', '1,000']) expect(unitCents(amount)).toBeNull()
})
it('requires a supported sales capability and effective ledger permission for stock receipts', async () => {
  const signal = new AbortController().signal
  get.mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',read_only:false,features:{sales:true},permissions:['ledger:sales']}}})
  expect(await stockReceiptEnabled(signal)).toBe(true)
  get.mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',read_only:false,features:{sales:true},permissions:['ledger:read']}}})
  expect(await stockReceiptEnabled(signal)).toBe(false)
  get.mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',read_only:false,features:{sales:false},permissions:['ledger:sales']}}})
  expect(await stockReceiptEnabled(signal)).toBe(false)
})

it('requires the feature and sales permission', async () => {
  const signal = new AbortController().signal
  get.mockResolvedValueOnce({ data: { capabilities: cap } })
  expect(await pricingEnabled(signal)).toBe(true)
  get.mockResolvedValueOnce({ data: { capabilities: { ...cap, permissions: ['ledger:batches'] } } })
  expect(await pricingEnabled(signal)).toBe(false)
})
it('rejects missing codes and preserves the original idempotency key', async () => {
  post.mockResolvedValueOnce(success)
  await expect(issuePricedCodes(1, 20, 7, { mode: 'paid', unit_cny: '6.00' }, 'abc')).rejects.toThrow()
  expect(post).toHaveBeenCalledWith('/admin/operating-ledger/owner/codes', {
    count: 1, type: 'balance', value: 20, mode: 'paid', unit_cny: '6.00', expires_in_days: 7, idempotency_key: 'abc'
  }, {headers:{'Idempotency-Key':'abc'}})
})
it('checks independent delivery permission before returning full codes', async () => {
  get.mockResolvedValueOnce({data:{capabilities:{...cap,permissions:['ledger:sales','ledger:batches']}}})
  expect(await pricingEnabled(new AbortController().signal)).toBe(false)
})
it('only enables stock collection for matching unused records with version metadata', () => {
  const item = {id:1,code:'demo',type:'balance',status:'unused',value:10,used_at:null,used_by:null,created_at:'',ledger_stock:{version:'2',unit_cny:'3.50'}} as const
  expect(stockTargets([item])).toEqual([{id:'1',version:'2',unit_cny:'3.50'}])
  expect(stockTargets([{...item,ledger_stock:undefined}])).toEqual([])
  expect(stockTargets([{...item,status:'used'}])).toEqual([])
  expect(stockTargets([item,{...item,id:2,value:20}])).toEqual([])
})
it('collects stock in one sale and checks 409 before any retry', async () => {
  const items = ['41','43'].map(id => ({id,version:'8',unit_cny:'0.29'}))
  const app = mount(StockReceipt,{global,props:{items}})
  const submit = async () => { await app.get('form').trigger('submit'); await flushPromises() }
  post.mockResolvedValueOnce(preview).mockRejectedValueOnce({status:409,reason:'IDEMPOTENCY_IN_PROGRESS'})
  await submit()
  expect(post.mock.calls[0][1]).toMatchObject({code_ids:['41','43'],amount:'0.58',final_total:'0.58',expected_versions:{'code:41':'8','code:43':'8'}})
  await submit()
  expect(app.text()).toContain('查单')
  get.mockResolvedValueOnce(reply({status:'succeeded',operation:'sales'}))
  await submit()
  expect(get.mock.calls[0][0]).toContain('operations/' + (post.mock.calls[1][1] as {idempotency_key:string}).idempotency_key)
  expect(post).toHaveBeenCalledTimes(2)
  expect(app.emitted('saved')).toHaveLength(1)
})
it('distinguishes preview expiry and version conflicts from ambiguous 409s', () => {
  for (const reason of ['LEDGER_PREVIEW_EXPIRED','LEDGER_VERSION_CONFLICT']) expect(unresolvedWrite({status:409,reason})).toBe(false)
  for (const reason of ['IDEMPOTENCY_RETRY_BACKOFF','IDEMPOTENCY_IN_PROGRESS',undefined]) expect(unresolvedWrite({status:409,reason})).toBe(true)
})
it('selects a rate without using customer debits, and clears stale targets', async () => {
  const app = mount(OwnerRules, { global, props: { kind: 'suppliers' } })
  await flushPromises()
  await app.get('input[type=checkbox]').setValue(true)
  expect(app.text()).toContain('¥10.00')
  await click(app, '美元结算')
  await app.get('[inputmode=decimal]').setValue('7.15')
  expect(app.text()).toContain('¥71.50')
  await app.get('input[type=search]').setValue('new')
  expect(app.text()).not.toContain('预览影响')
  expect(app.text()).not.toContain('示例一')
})
it('previews versions and retries the exact same change after timeout', async () => {
  const app = mount(OwnerRules, { global, props: { kind: 'suppliers' } })
  await flushPromises()
  await app.get('input[type=checkbox]').setValue(true)
  post.mockResolvedValueOnce(preview).mockRejectedValueOnce({ status: 504 }).mockResolvedValueOnce(success)
  await click(app, '预览影响')
  expect(post.mock.calls[0][1]).toEqual({ targets: [{id:'21',version:'3'}], mode:'equal', unit_cny:'1' })
  expect(app.text()).toContain('跳过 2')
  await click(app, '确认保存')
  get.mockResolvedValueOnce(reply({status:'not_found'}))
  await click(app, '原单重试')
  expect(post.mock.calls[1]).toEqual(post.mock.calls[2])
  expect(app.emitted('saved')).toHaveLength(1)
})
it.each([[false,false],[true,false],[false,true]])('courtesy history %s removal %s', async (history,remove) => {
  const app = mount(OwnerRules, { global, props: { kind: 'customers' } })
  expect(get).not.toHaveBeenCalled()
  await app.get('input').setValue('示例')
  await app.get('form').trigger('submit')
  await flushPromises()
  await app.get('input[type=checkbox]').setValue(true)
  if (history) await app.findAll('input[type=checkbox]')[2].setValue(true)
  if (remove) await app.findAll('input[type=checkbox]')[1].setValue(true)
  post.mockResolvedValueOnce(preview)
  await click(app, '预览影响')
  expect(post.mock.calls[0][1]).toMatchObject({ courtesy:!remove, include_history:history })
})
it('rejects zero and combines the expense and its payment in one operation', async () => {
  const app = mount(LedgerWrite, { global, props: { quick: true, cap } })
  expect(app.find('select').exists()).toBe(false)
  await click(app,'域名')
  const amount = app.get('[inputmode=decimal]')
  await amount.setValue('0')
  await app.get('form').trigger('submit')
  expect(post).not.toHaveBeenCalled()
  await amount.setValue('28.50')
  await app.get('[type=datetime-local]').setValue('2026-12-01T10:20')
  post.mockResolvedValueOnce(preview).mockResolvedValueOnce(success)
  await app.get('form').trigger('submit')
  await flushPromises()
  expect(post.mock.calls[0][1]).toEqual({ currency:'CNY', category:'域名', reason:'域名', amount:'28.50', incurred_at:'2026-12-01T10:20:00+08:00', paid_at:'2026-12-01T10:20:00+08:00' })
  await app.get('form').trigger('submit')
  await flushPromises()
  expect(post.mock.calls[1][0]).toBe('/admin/operating-ledger/expenses')
  expect(app.emitted('saved')).toHaveLength(1)
})
it('hides disabled write actions and shows unknown profit, not zero', async () => {
  get.mockResolvedValueOnce({ data:{ capabilities:{...cap,permissions:['ledger:read']} } })
    .mockImplementationOnce(async (_,config) => ({ data:{schema_version:'0.2-read-2', period:Object.fromEntries(config!.params), as_of:new Date().toISOString(), observed_request_count:'0', completeness:{requests:{}}} }))
  const app = mount(Ledger,{ global })
  await flushPromises()
  expect(app.get('article').text()).toContain('待核')
  expect(app.text()).not.toMatch(/上游计价|人情账号|记一笔支出|选择登记事项/)
  expect(post).not.toHaveBeenCalled()
})

it('separates live and snapshot times, refreshes via reads only and ignores late monthly results', async () => {
  const clock = vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-12-31T19:46:32+08:00'))
  let amount = '1.00'
  let status = 'known'
  let delayed = false
  let release!: () => void
  get.mockImplementation(async (url, config) => {
    if (url.endsWith('/capabilities')) return { data: { capabilities: {
      ...cap, features: { ...cap.features, recorded_monthly_subtotals: true }
    } } }
    const period = Object.fromEntries(config!.params)
    if (url.endsWith('/summary')) return { data: {
      schema_version: '0.2-read-2', period, observed_request_count: '0', completeness: { requests: {} },
      as_of: '2026-12-31T19:46:32+08:00',
      recorded_subtotals: { cash_in: { status, amount: '2.0000000000', currency: 'CNY' } }
    } }
    const report = reply({ period, as_of: '2026-12-31T19:42:22+08:00',
      cash_in: { status: 'known', known_total: amount, currency: 'CNY' } })
    if (delayed) await new Promise<void>(resolve => { release = resolve })
    return report
  })
  const app = mount(Ledger, { global })
  const warning = '月报尚未包含最新收款'
  try {
    await flushPromises()
    expect(app.text()).toContain(warning)
    expect(app.text()).toMatch(/汇总截至.*19:46:32/)
    expect(app.text()).toMatch(/月报截至.*19:42:22/)
    amount = '2.00'
    await click(app, '刷新月报')
    expect(app.text()).not.toContain(warning)
    amount = '1.00'
    status = 'unknown'
    await click(app, '刷新')
    expect(app.text()).not.toContain(warning)
    status = 'known'
    delayed = true
    await click(app, '刷新')
    delayed = false
    await app.get('input[type=month]').setValue('2026-11')
    await flushPromises()
    expect(app.text()).toContain('汇总截至')
    expect(app.text()).not.toContain(warning)
    release()
    await flushPromises()
    expect(app.text()).not.toContain(warning)
    expect(post).not.toHaveBeenCalled()
  } finally {
    app.unmount()
    clock.mockRestore()
  }
})
