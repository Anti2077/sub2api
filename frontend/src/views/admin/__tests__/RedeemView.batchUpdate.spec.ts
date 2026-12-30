import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import RedeemView from '../RedeemView.vue'
import { adminAPI } from '@/api/admin'
import { apiClient } from '@/api/client'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))

const { listRedeemCodes, batchUpdateRedeemCodes, getAllGroups, showSuccess, showError, showInfo } =
  vi.hoisted(() => ({
    listRedeemCodes: vi.fn(),
    batchUpdateRedeemCodes: vi.fn(),
    getAllGroups: vi.fn(),
    showSuccess: vi.fn(),
    showError: vi.fn(),
    showInfo: vi.fn()
  }))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    redeem: {
      list: listRedeemCodes,
      generate: vi.fn(),
      delete: vi.fn(),
      batchDelete: vi.fn(),
      batchUpdate: batchUpdateRedeemCodes,
      exportCodes: vi.fn()
    },
    groups: {
      getAll: getAllGroups
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess,
    showError,
    showInfo
  })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: vi.fn()
  })
}))

vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue')
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      locale: ref('zh'),
      t: (key: string) => key
    })
  }
})

const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <table>
      <thead>
        <tr>
          <th v-for="column in columns" :key="column.key">
            <slot :name="'header-' + column.key" :column="column">{{ column.label }}</slot>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in data" :key="row.id">
          <td v-for="column in columns" :key="column.key">
            <slot :name="'cell-' + column.key" :row="row" :value="row[column.key]">
              {{ row[column.key] }}
            </slot>
          </td>
        </tr>
      </tbody>
    </table>
  `
}

const SelectStub = {
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  setup(props: { options: Array<{ value: unknown; label: string }> }, { emit }: { emit: (event: string, ...args: unknown[]) => void }) {
    const onChange = (event: Event) => {
      const raw = (event.target as HTMLSelectElement).value
      const option = props.options.find((item) => String(item.value ?? '') === raw)
      const value = option ? option.value : raw
      emit('update:modelValue', value)
      emit('change', value, option ?? null)
    }
    return { onChange }
  },
  template: `
    <select v-bind="$attrs" :value="modelValue ?? ''" @change="onChange">
      <option v-for="option in options" :key="String(option.value ?? '')" :value="option.value ?? ''">
        {{ option.label }}
      </option>
    </select>
  `
}

describe('admin RedeemView batch update', () => {
  beforeEach(() => {
    vi.mocked(apiClient.post).mockReset()
    localStorage.clear()
    sessionStorage.clear()
    document.body.innerHTML = ''

    listRedeemCodes.mockReset()
    batchUpdateRedeemCodes.mockReset()
    getAllGroups.mockReset()
    showSuccess.mockReset()
    showError.mockReset()
    showInfo.mockReset()

    listRedeemCodes.mockResolvedValue({
      items: [
        {
          id: 1,
          code: 'CODE-1',
          type: 'balance',
          value: 10,
          status: 'unused',
          used_by: null,
          used_at: null,
          created_at: '2026-01-01T00:00:00Z',
          expires_at: null
        },
        {
          id: 2,
          code: 'CODE-2',
          type: 'balance',
          value: 20,
          status: 'unused',
          used_by: null,
          used_at: null,
          created_at: '2026-01-01T00:00:00Z',
          expires_at: null
        }
      ],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1
    })
    batchUpdateRedeemCodes.mockResolvedValue({ updated: 1, message: 'ok' })
    getAllGroups.mockResolvedValue([])
  })

  it('contains keyboard focus in the teleported generator and restores the opener', async () => {
    const wrapper = mount(RedeemView, { attachTo: document.body, global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, ConfirmDialog: true
    } } })
    try {
      await flushPromises()
      const opener = wrapper.get<HTMLButtonElement>('button.btn-primary')
      opener.element.focus()
      await opener.trigger('click')
      await flushPromises()
      const dialog = document.querySelector<HTMLElement>('[aria-labelledby="issue-title"]')!
      const first = document.activeElement as HTMLElement
      expect(dialog.contains(first)).toBe(true)
      const key = (key: string, shiftKey = false) => document.activeElement!.dispatchEvent(
        new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true }))
      expect(key('Tab', true)).toBe(false)
      const last = document.activeElement
      expect(last).not.toBe(first)
      expect(dialog.contains(last)).toBe(true)
      expect(key('Tab')).toBe(false)
      expect(document.activeElement).toBe(first)
      key('Escape')
      await flushPromises()
      expect(dialog.isConnected).toBe(false)
      expect(document.activeElement).toBe(opener.element)
    } finally {
      wrapper.unmount()
    }
  })

  async function openEstimate(enabled = true) {
    vi.mocked(apiClient.get).mockReset().mockResolvedValueOnce({data:{capabilities:{
      schema_version:'0.2-write-1',read_only:false,features:{redeem_batches:true,redeem_cost_preview:enabled,operation_lookup:true},
      permissions:['ledger:sales','ledger:batches','ledger:code_delivery']
    }}})
    localStorage.setItem('auth_user',JSON.stringify({id:19}))
    window.location.hash = '#generate'
    const wrapper = mount(RedeemView, { global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, Teleport: true, ConfirmDialog:true
    } } })
    window.location.hash = ''
    await flushPromises()
    const form = () => wrapper.get('[data-test=generate-codes]')
    const submit = async () => { await form().trigger('submit'); await flushPromises() }
    return {wrapper,form,submit,price:() => form().get('[inputmode=decimal]'),post:vi.mocked(apiClient.post)}
  }
  const preview = {data:{result:{preview_token:'example-preview',report_version:'v1',expires_at:'2099-01-01T00:00:00Z',
    allocations:[{face_value_cny:'10',received_amount_cny:'2.50'}],face_value_cny:'10',received_amount_cny:'2.50',estimated_cost_cny:'3.00',
    gross_margin_cny:'-0.50',loss_warning:true,status:'known'}}}
  it('previews before generating, invalidates edited totals and reuses the original key',async () => {
    const {wrapper,form,submit,price,post} = await openEstimate()
    await price().setValue('1.111')
    await submit()
    expect(post).not.toHaveBeenCalled()
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview)
    await submit()
    expect(form().get('[role=alert]').text()).toContain('亏本')
    expect(form().findAll('dd').map(item=>item.text())).toEqual(['¥10.00','¥2.50','¥3.00','−¥0.50'])
    expect(post).toHaveBeenCalledTimes(1)
    await price().setValue('4.00')
    expect(form().find('dd').exists()).toBe(false)
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview).mockRejectedValueOnce({status:504})
    await submit()
    await submit()
    expect(post.mock.calls[0][0]).toBe('/admin/operating-ledger/redeem-batches/preview')
    expect(post.mock.calls[0][1]).toEqual({count:1,credit:'10',received_amount_cny:'2.50',reason:expect.any(String)})
    expect(post.mock.calls[2][0]).toBe('/admin/operating-ledger/redeem-batches')
    expect(post.mock.calls[2][1]).toEqual({preview_token:'example-preview',idempotency_key:expect.stringMatching(/^[a-f0-9]{32}$/)})
    expect(sessionStorage.getItem('ledger.pending.codes.19')).not.toContain('example-preview')
    expect(form().text()).toContain('原单重试')
    vi.mocked(apiClient.get).mockResolvedValueOnce({data:{result:{status:'not_found'}}})
    post.mockResolvedValueOnce({data:{status:'succeeded',operation:'redeem-batches',codes:[{value:10,type:'balance',code:'TEST'}],operating_ledger:preview.data.result}})
    await submit()
    expect(post.mock.calls[3]).toEqual(post.mock.calls[2])
    expect(wrapper.find('[data-test=generate-codes]').exists()).toBe(false)
    expect(sessionStorage.getItem('ledger.pending.codes.19')).toBeNull()
    wrapper.unmount()
  })
  it('locks a conflicting key and never makes a second issuance', async()=>{
    const {wrapper,form,submit,price,post}=await openEstimate()
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview).mockRejectedValueOnce({status:409,reason:'IDEMPOTENCY_KEY_REUSED'})
    await submit()
    await submit()
    expect(form().text()).toContain('批次号冲突')
    expect(form().get('[type=submit]').attributes('disabled')).toBeDefined()
    await submit()
    expect(post).toHaveBeenCalledTimes(2)
    expect(JSON.parse(sessionStorage.getItem('ledger.pending.codes.19')!).conflict).toBe(true)
    wrapper.unmount()
  })
  it('resolves an ambiguous generation by lookup on reload without another post',async()=>{
    const {wrapper,submit,price,post}=await openEstimate()
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview).mockRejectedValueOnce({status:504})
    await submit()
    await submit()
    wrapper.unmount()
    const recovered=await openEstimate()
    vi.mocked(apiClient.get).mockResolvedValueOnce({data:{result:{status:'succeeded',operation:'redeem-batches',
      codes:[{type:'balance',value:10,code:'TEST'}],operating_ledger:preview.data.result}}})
    await recovered.submit()
    expect(vi.mocked(apiClient.get).mock.calls.at(-1)?.[1]?.params.get('operation')).toBe('redeem-batches')
    expect(post).toHaveBeenCalledTimes(2)
    expect(sessionStorage.getItem('ledger.pending.codes.19')).toBeNull()
    recovered.wrapper.unmount()
  })
  it('requires a new preview if the previous one expired before generation', async()=>{
    const {wrapper,form,submit,price,post}=await openEstimate()
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview)
    await submit()
    const time=vi.spyOn(Date,'now').mockReturnValue(Date.parse('2099-01-02T00:00:00Z'))
    try { await submit() } finally { time.mockRestore() }
    expect(form().text()).toContain('预览已过期')
    expect(post).toHaveBeenCalledTimes(1)
    expect(sessionStorage.getItem('ledger.pending.codes.19')).toBeNull()
    wrapper.unmount()
  })
  it('discards stale previews, preserves input on error and keeps unpaid distinct',async () => {
    const {wrapper,form,submit,price,post} = await openEstimate()
    let complete!: (value: typeof preview) => void
    post.mockImplementationOnce(()=>new Promise(resolve=>{complete=resolve}))
    await price().setValue('2.50')
    await submit()
    await price().setValue('3.00')
    complete(preview)
    await flushPromises()
    expect(form().find('dd').exists()).toBe(false)
    post.mockRejectedValueOnce({status:503})
    await submit()
    expect(form().text()).toContain('估算失败')
    expect((price().element as HTMLInputElement).value).toBe('3.00')
    await price().setValue('')
    post.mockResolvedValueOnce({data:{result:{...preview.data.result,received_amount_cny:null,gross_margin_cny:null,allocations:[{face_value_cny:'10',received_amount_cny:null}],
      loss_warning:false,status:'pending'}}})
    await submit()
    expect(post.mock.calls[2][1]).not.toHaveProperty('received_amount_cny')
    expect(form().findAll('dd').map(item=>item.text())).toEqual(['¥10.00','未收款','¥3.00','待核'])
    expect(post.mock.calls.every(call=>call[0].endsWith('/preview'))).toBe(true)
    wrapper.unmount()
  })

  it('shows native credit and pending profit in the revised batch response',async()=>{
    const {wrapper,form,submit,price,post}=await openEstimate()
    await form().findAll('input[type=number]').at(-1)!.setValue('3')
    await price().setValue('1.00')
    post.mockResolvedValueOnce({data:{result:{...preview.data.result,report_version:'redeem-estimate-v1-pending-basis',
      payload:{count:3,credit:'10.00000000'},face_value_cny:null,face_value_credit:'30.00000000',credit_unit:'site_balance',
      received_amount_cny:'1.00',estimated_cost_cny:null,gross_margin_cny:null,status:'pending',loss_warning:false,
      allocations:['0.33','0.33','0.34'].map(received_amount_cny=>({face_value_cny:null,received_amount_cny}))}}})
    await submit()
    expect(form().findAll('dd').map(el=>el.text())).toEqual(['30.00 站内额度','¥1.00','待核','待核'])
    expect(form().text()).toContain('暂时无法判断盈亏')
    expect(form().text()).not.toContain('¥30')
    expect(form().findAll('tbody tr').map(row=>row.findAll('td')[0].text())).toEqual(Array(3).fill('10.00 站内额度'))
    expect(post).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
  it('keeps native Tab order through the per-code allocation disclosure', async () => {
    vi.mocked(apiClient.get).mockReset().mockResolvedValueOnce({ data: { capabilities: {
      schema_version: '0.2-write-1', read_only: false,
      features: { redeem_batches: true, redeem_cost_preview: true, operation_lookup: true },
      permissions: ['ledger:sales', 'ledger:batches', 'ledger:code_delivery']
    } } })
    localStorage.setItem('auth_user', JSON.stringify({ id: 19 }))
    const post = vi.mocked(apiClient.post)
    const wrapper = mount(RedeemView, { attachTo: document.body, global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, ConfirmDialog: true
    } } })
    try {
      await flushPromises()
      await wrapper.get('button.btn-primary').trigger('click')
      await flushPromises()
      const form = document.querySelector<HTMLFormElement>('[data-test=generate-codes]')!
      for (const [selector, value] of [['input[max="100"]', '3'], ['input[inputmode=decimal]', '1']]) {
        const input = form.querySelector<HTMLInputElement>(selector)!
        input.value = value
        input.dispatchEvent(new Event('input', { bubbles: true }))
      }
      await flushPromises()
      post.mockResolvedValueOnce({ data: { result: {
        ...preview.data.result, face_value_cny: '30', received_amount_cny: '1.00', gross_margin_cny: '-2',
        allocations: ['0.33', '0.33', '0.34'].map(received_amount_cny => ({ face_value_cny: '10', received_amount_cny }))
      } } })
      form.dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))
      await flushPromises()
      const disclosure = form.querySelector<HTMLElement>('details > summary')!
      for (const open of [false, true]) {
        disclosure.closest('details')!.open = open
        disclosure.focus()
        expect(document.activeElement).toBe(disclosure)
        for (const shiftKey of [false, true]) {
          const tab = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
          expect(disclosure.dispatchEvent(tab)).toBe(true)
          expect(tab.defaultPrevented).toBe(false)
        }
      }
      expect(post).toHaveBeenCalledOnce()
    } finally {
      wrapper.unmount()
    }
  })

  it('renders per-code cents including the final remainder and only generates on confirmation',async()=>{
    const {wrapper,form,submit,price,post}=await openEstimate()
    await form().findAll('input[type=number]').at(-1)!.setValue('3')
    await price().setValue('1')
    const snapshot={...preview.data.result,face_value_cny:'30',received_amount_cny:'1.00',
      gross_margin_cny:'-2',allocations:['0.33','0.33','0.34'].map(received_amount_cny=>({face_value_cny:'10',received_amount_cny}))}
    post.mockResolvedValueOnce({data:{result:snapshot}})
    await submit()
    expect(form().findAll('tbody tr').map(row=>row.findAll('td')[1].text())).toEqual(['¥0.33','¥0.33','¥0.34'])
    expect(post).toHaveBeenCalledTimes(1)
    expect(form().text()).toContain('亏本')
    const codes=['DEMO-A','DEMO-B','DEMO-C'].map(code=>({type:'balance',value:10,code}))
    post.mockResolvedValueOnce({data:{result:{status:'succeeded',operation:'redeem-batches',codes,operating_ledger:snapshot}}})
    await submit()
    expect(post.mock.calls[0][1]).toMatchObject({received_amount_cny:'1',count:3})
    expect(wrapper.find('[data-test=generate-codes]').exists()).toBe(false)
    expect(sessionStorage.getItem('ledger.pending.codes.19')).toBeNull()
    wrapper.unmount()
  })
  it('refuses to silently accept an array on the new paid flow',async()=>{
    const {wrapper,submit,price,post,form}=await openEstimate()
    await price().setValue('2.50')
    post.mockResolvedValueOnce(preview).mockResolvedValueOnce({data:[{type:'balance',value:10,code:'DEMO'}]})
    await submit()
    await submit()
    expect(form().text()).toContain('结果待查')
    expect(sessionStorage.getItem('ledger.pending.codes.19')).not.toBeNull()
    wrapper.unmount()
  })
  it('retains the original code-only flow when the new capability is disabled', async()=>{
    const {wrapper,submit,form,post}=await openEstimate(false)
    expect(form().find('[inputmode=decimal]').exists()).toBe(false)
    const generate=vi.mocked(adminAPI.redeem.generate)
    generate.mockResolvedValueOnce([])
    await submit()
    expect(generate).toHaveBeenCalledOnce()
    expect(post).not.toHaveBeenCalled()
    generate.mockClear()
    wrapper.unmount()
  })
  it('opens directly from the ledger and keeps the same paid batch on retry', async () => {
    const get = vi.mocked(apiClient.get)
    const post = vi.mocked(apiClient.post)
    get.mockResolvedValueOnce({ data:{ capabilities: {
      schema_version:'0.2-write-1', read_only:false, features:{priced_codes:true, operation_lookup:true}, permissions:['ledger:batches','ledger:sales','ledger:code_delivery']
    } } })
    localStorage.setItem('auth_user', JSON.stringify({id:11}))
    window.location.hash = '#generate'
    const wrapper = mount(RedeemView, { global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, Teleport: true, ConfirmDialog:true
    } } })
    window.location.hash = ''
    await flushPromises()
    const form = () => wrapper.get('[data-test=generate-codes]')
    expect(form().get('[type=submit]').attributes('disabled')).toBeDefined()
    await form().get('[inputmode=decimal]').setValue('6.30')
    await flushPromises()
    expect(form().text()).toContain('¥6.30')
    expect(form().get('[type=submit]').attributes('disabled')).toBeUndefined()
    post.mockRejectedValueOnce({status:504}).mockResolvedValueOnce({data:{result:{
      status:'succeeded', codes:[{type:'balance',code:'EXAMPLE',value:10}]
    }}})
    await form().trigger('submit')
    await flushPromises()
    expect(form().text()).toContain('原单重试')
    await form().get('.btn-secondary').trigger('click')
    await wrapper.findAll('button').find(button => button.text().includes('待确认批次'))!.trigger('click')
    get.mockResolvedValueOnce({data:{result:{status:'not_found'}}})
    await wrapper.get('[data-test=generate-codes]').trigger('submit')
    await flushPromises()
    expect(post.mock.calls[0][1]).toMatchObject({mode:'paid',unit_cny:'6.30',value:10,count:1})
    expect(post.mock.calls[0]).toEqual(post.mock.calls[1])
    expect(adminAPI.redeem.generate).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test=generate-codes]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('restores a pending batch after reload without issuing or storing codes again', async () => {
    const key = 'a'.repeat(32)
    localStorage.setItem('auth_user',JSON.stringify({id:12}))
    sessionStorage.setItem('ledger.pending.codes.12',JSON.stringify({key,mode:'paid',count:1,value:10,price:'2.50'}))
    const get = vi.mocked(apiClient.get)
    const post = vi.mocked(apiClient.post)
    post.mockClear()
    get.mockResolvedValueOnce({data:{capabilities:{schema_version:'0.2-write-1',read_only:false,
      features:{operation_lookup:true,priced_codes:true},permissions:['ledger:sales','ledger:batches','ledger:code_delivery']}}})
      .mockResolvedValueOnce({data:{result:{operation:'owner-codes',status:'succeeded',codes:[{code:'DEMO',type:'balance',value:10}]}}})
    const wrapper = mount(RedeemView, { global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, Teleport: true, ConfirmDialog:true
    } } })
    await flushPromises()
    expect(wrapper.text()).toContain('¥2.50')
    await wrapper.get('[data-test=generate-codes]').trigger('submit')
    await flushPromises()
    expect(get.mock.calls.at(-1)?.[0]).toContain('operations/' + key)
    expect(post).not.toHaveBeenCalled()
    expect(sessionStorage.getItem('ledger.pending.codes.12')).toBeNull()
    expect(wrapper.find('[data-test=generate-codes]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('limits deletion to checked visible IDs and clears targets on a filter change', async () => {
    const remove = vi.mocked(adminAPI.redeem.batchDelete)
    remove.mockResolvedValue({ deleted: 2, message: 'ok' })
    const wrapper = mount(RedeemView, { global: { stubs: {
      AppLayout: { template: '<slot />' }, DataTable: DataTableStub, Select: SelectStub,
      BaseDialog: true, Icon: true, Pagination: true, Teleport: true,
      ConfirmDialog: { props: ['show', 'busy'], template: '<button v-if="show" data-approve :disabled="busy" @click="$emit(\'confirm\')"><slot /></button>' }
    } } })
    await flushPromises()
    await wrapper.get('[data-test="select-all-codes"]').setValue(true)
    await wrapper.get('select').setValue('balance')
    await flushPromises()
    expect(wrapper.find('[data-test="delete-selected"]').exists()).toBe(false)
    await wrapper.get('[data-test="select-all-codes"]').setValue(true)
    await wrapper.get('[data-test="delete-selected"]').trigger('click')
    expect(remove).not.toHaveBeenCalled()
    await wrapper.get('[data-approve]').trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledExactlyOnceWith([1, 2])
    expect(listRedeemCodes.mock.calls.every(call => call[1] !== 1000)).toBe(true)
    wrapper.unmount()
  })

  it('submits only checked fields for selected redeem codes', async () => {
    const wrapper = mount(RedeemView, {
      attachTo: document.body,
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: {
            template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
          },
          DataTable: DataTableStub,
          Pagination: true,
          ConfirmDialog: true,
          Select: SelectStub,
          GroupBadge: true,
          GroupOptionItem: true,
          Icon: true,
          Teleport: true
        }
      }
    })

    await flushPromises()
    await wrapper.findAll('[data-test="select-code"]')[0].setValue(true)
    await wrapper.get('[data-test="batch-update-open"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-test="batch-field-status"]').setValue(true)
    await wrapper.get('[data-test="batch-status-select"]').setValue('disabled')
    await wrapper.get('[data-test="batch-field-notes"]').setValue(true)
    await wrapper.get('[data-test="batch-notes-input"]').setValue('maintenance')
    await wrapper.get('[data-test="batch-update-form"]').trigger('submit')
    await flushPromises()

    expect(batchUpdateRedeemCodes).toHaveBeenCalledWith([1], {
      status: 'disabled',
      notes: 'maintenance'
    })
    expect(showSuccess).toHaveBeenCalledWith('admin.redeem.batchUpdateSuccess')
  })
})
