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
