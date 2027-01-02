import { fixtures, loginRow } from '@/features/media/__tests__/fixtures'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { routeLocationKey } from 'vue-router'
import { nextTick } from 'vue'

import type { ApiKey } from '@/types'
import { keysAPI } from '@/api'
import KeysView from '../KeysView.vue'

const {
  listKeys,
  updateKey,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getAvailableGroups,
  getUserGroupRates,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  updateKey: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
}))

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.name': 'Name',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.id': 'ID',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.lastUsedAt': 'Last Used',
  'keys.lastUsedIP': 'Last Used IP',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.usage': 'Usage',
}

const directory = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ apiClient: { get: directory } }))
const offer = { group_id: 1, group_name: 'Demo', model: 'test-video', unit: 'request', prices: { '720p': 3 },
  durations: [5], ratios: ['16:9'], supports_image: false, format: 'prompt' }
vi.mock('@/api', () => ({
  keysAPI: {
    list: listKeys,
    create: vi.fn(),
    update: updateKey,
    delete: vi.fn(),
    toggleStatus: vi.fn(),
  },
  authAPI: {
    getPublicSettings,
  },
  usageAPI: {
    getDashboardApiKeysUsage,
  },
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
}))

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isSimpleMode: false }) }))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: { count: number }) => key === 'keys.modelRateSummary' ? `Rates: ${params?.count}` : messages[key] ?? key,
    }),
  }
})

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  last_used_ip: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  name: 'DataTable',
  props: { columns: Array, data: Array, selectedKeys: Array, selectable: Boolean, loading: Boolean },
  emits: ['sort', 'update:selectedKeys'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="columns-meta">{{ JSON.stringify(columns.map((col) => ({ key: col.key, sortable: !!col.sortable }))) }}</div>
      <button data-test="sort-current-concurrency" @click="$emit('sort', 'current_concurrency', 'asc')">
        Sort Current Concurrency
      </button>
      <div v-for="row in data" :key="row.id">
        <div
          v-if="columns.some((col) => col.key === 'id')"
          data-test="key-id"
        >
          <slot name="cell-id" :value="row.id" :row="row" />
        </div>
        <slot name="cell-name" :value="row.name" :row="row" />
        <slot name="cell-actions" :row="row" />
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <div data-test="usage">
          <slot name="cell-usage" :row="row" />
        </div>
        <div
          v-if="columns.some((col) => col.key === 'last_used_ip')"
          data-test="last-used-ip"
        >
          <slot name="cell-last_used_ip" :value="row.last_used_ip" :row="row" />
        </div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  name: 'Select',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"></select>',
}

const SearchInputStub = {
  name: 'SearchInput',
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const PaginationStub = {
  name: 'Pagination',
  props: ['page', 'total', 'pageSize'],
  emits: ['update:page', 'update:pageSize'],
  template: `
    <div>
      <button data-test="page-size-50" @click="$emit('update:pageSize', 50)">50</button>
      <button data-test="page-2" @click="$emit('update:page', 2)">Page 2</button>
    </div>
  `,
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountView = async (query = {}) => {
  const wrapper = mount(KeysView, {
    global: {
      provide: { [routeLocationKey as symbol]: { query } },
      stubs: {
        AppLayout: AppLayoutStub,
        RouterLink: { props: ['to'], template: '<a :href="JSON.stringify(to)"><slot /></a>' },
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: PaginationStub,
        BaseDialog: {
          props: ['show', 'title'],
          emits: ['close'],
          template: '<div v-if="show" role="dialog" :aria-label="title"><button data-test="close-dialog" @click="$emit(\'close\')">Close</button><slot /><slot name="footer" /></div>',
        },
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        SearchInput: SearchInputStub,
        Icon: IconStub,
        UseKeyModal: true,
        BulkEditKeysModal: true,
        EndpointPopover: true,
        GroupBadge: true,
        GroupOptionItem: true,
        Teleport: true,
      },
    },
  })
  await flushPromises()
  await nextTick()
  return wrapper
}

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const visibleColumnMeta = (wrapper: VueWrapper): Array<{ key: string; sortable: boolean }> =>
  JSON.parse(wrapper.get('[data-test="columns-meta"]').text())

const getButtonByText = (wrapper: VueWrapper, text: string) => {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('user KeysView column settings', () => {
  beforeEach(() => {
    localStorage.clear()
    directory.mockReset().mockResolvedValue({ data: [offer] })

    listKeys.mockReset()
    updateKey.mockReset()
    vi.mocked(keysAPI.create).mockReset()
    vi.mocked(keysAPI.delete).mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it('links to usage by ID only and clears the no-group filter and selection', async () => {
    const wrapper = await mountView()
    expect(JSON.parse(wrapper.get('[data-test="usage"] a').attributes('href'))).toEqual({ name: 'Usage', query: { api_key_id: 1 } })
    wrapper.findAllComponents(SelectStub)[0].vm.$emit('update:modelValue', 0)
    await flushPromises()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    await getButtonByText(wrapper, 'common.reset').trigger('click')
    await flushPromises()
    expect(listKeys.mock.calls.at(-1)?.[2]).not.toHaveProperty('group_id')
    expect(table.props('selectedKeys')).toEqual([])
    wrapper.unmount()
  })

  it('cancels deletion, retries failure and prevents duplicate submissions', async () => {
    const wrapper = await mountView()
    const openDelete = () => wrapper.get('.key-delete').trigger('click')
    await openDelete()
    expect(wrapper.get('[role="dialog"]').text()).toContain('#1')
    expect(wrapper.get('[role="dialog"]').text()).not.toContain(createApiKey().key)
    await wrapper.get('[data-test="close-dialog"]').trigger('click')
    expect(keysAPI.delete).not.toHaveBeenCalled()
    await openDelete()
    vi.mocked(keysAPI.delete).mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('[data-testid="delete-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('keys.failedToDelete')
    let finish!: () => void
    vi.mocked(keysAPI.delete).mockImplementationOnce(() => new Promise(resolve => { finish = () => resolve({ message: 'ok' }) }))
    const confirm = wrapper.get('[data-testid="delete-confirm"]')
    await confirm.trigger('click')
    await confirm.trigger('click')
    expect(keysAPI.delete).toHaveBeenCalledTimes(2)
    finish()
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([{ variants: [] }, { variants: null }, { variants: [{ id: 'bad', available: false }] }])('blocks invalid variants without falling back to legacy prices %#', async ({ variants }) => {
    const row = { media_type: 'image', unit: 'image', model: 'test-image', group_id: 4,
      group_name: 'Images', prices: { default: 0.2 }, sizes: ['square'], available: true, variants }
    directory.mockImplementation(async path => ({ data: path === '/image/models' ? [row] : [] }))
    getAvailableGroups.mockResolvedValue([{ id: 4, platform: 'openai', name: 'Images', media_type: 'image' }])
    const wrapper = await mountView({ image: row.model, group: '4' })
    expect(wrapper.get('[role=dialog]').attributes('aria-label')).toBe('video.chooseImageKey')
    expect(wrapper.text()).toContain('video.unavailable')
    expect(wrapper.find('#key-form').exists()).toBe(false)
    expect(keysAPI.create).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it.each(fixtures)('binds $model from a mixed group using only its declared retail variants', async m => {
    directory.mockImplementation(async path => ({ data: path === '/' + m.media_type + '/models' ? [loginRow(m)] : [] }))
    getAvailableGroups.mockResolvedValue([{ id: 3, platform: 'openai', subscription_type: 'standard',
      name: '内部线路', description: 'private-account', media_models: [m] }])
    const w = await mountView({ [m.media_type]: m.model, group: '3', variant: m.variants[0].id })
    expect(w.get('#key-form-group').attributes('value')).toBe('3')
    expect(w.text()).toContain(m.media_type === 'image' ? '0.47 video.balance' : '0.57 video.balance')
    expect(w.html()).not.toMatch(/private-|purchase_fen|内部线路/)
    expect(keysAPI.create).not.toHaveBeenCalled()
    w.unmount()
  })

  it.each([[], null, [fixtures[0], fixtures[0]], [{ ...fixtures[0], media_type: 'other' }],
    [{ ...fixtures[0], available: false }], [{ ...fixtures[0], variants: [{ ...fixtures[0].variants[0], total_cost: 0.1 }] }]
  ].map(media_models => ({ media_models })))('never uses legacy permits over a declared restriction %#', async ({ media_models }) => {
    const m = fixtures[0]
    directory.mockImplementation(async path => ({ data: path === '/image/models' ? [loginRow(m)] : [] }))
    getAvailableGroups.mockResolvedValue([{ id: 3, platform: 'openai', name: '图片生成', media_type: 'image',
      allow_image_generation: true, media_models }])
    const w = await mountView({ image: m.model, group: '3', variant: m.variants[0].id })
    expect(w.text()).toContain('video.unavailable')
    expect(w.find('#key-form').exists()).toBe(false)
    expect(keysAPI.create).not.toHaveBeenCalled()
    w.unmount()
  })

  it('carries the image size to the key receipt and hides the route description', async () => {
    const image = { media_type: 'image', unit: 'image', model: 'test-image', group_id: 4,
      group_name: 'Images', prices: { default: 0.2 }, price_cny: 0.2, sizes: ['square', 'wide'], available: true }
    directory.mockImplementation(async path => ({ data: path === '/image/models' ? [image] : [] }))
    getAvailableGroups.mockResolvedValue([{ id: 4, platform: 'openai', name: 'Images', media_type: 'image', description: 'private-route' }])
    vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), group_id: 4 })
    const wrapper = await mountView({ image: image.model, group: '4', size: 'wide' })
    expect(wrapper.text()).toContain('0.2 video.balance')
    expect(wrapper.text()).not.toContain('private-route')
    expect(wrapper.get('#key-form-group').attributes('value')).toBe('4')
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('/v1/images/generations')
    expect(wrapper.text()).toContain('"size": "wide"')
    wrapper.unmount()
  })

  it('scopes video actions to groups with actual offers', async () => {
    directory.mockResolvedValue({ data: [{ ...offer, group_id: 2 }] })
    const key = { ...createApiKey(), group_id: 1, group: { id: 1, platform: 'openai', subscription_type: 'standard' } }
    listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, pages: 1, page_size: 20 })
    const wrapper = await mountView()
    expect(wrapper.text()).not.toContain('video.action')
    wrapper.unmount()
  })

  it('preselects a video-only group without creating a key when none match', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 1, platform: 'openai', subscription_type: 'standard', name: 'Demo' }])
    const wrapper = await mountView({ video: offer.model, group: '1' })
    expect(wrapper.text()).toContain('video.noKey')
    expect(wrapper.get('#key-form-group').attributes('value')).toBe('1')
    expect(wrapper.find('[data-testid="key-aggregate-toggle"]').exists()).toBe(false)
    expect(keysAPI.create).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('offers video only for the eligible row, fetching no key catalog until opened', async () => {
    const key = { ...createApiKey(), group_id: 1, group: { id: 1, platform: 'openai', subscription_type: 'standard' } }
    listKeys.mockResolvedValue({ items: [key, { ...key, id: 2, group_ids: [1, 2] }], total: 2, page: 1, pages: 1, page_size: 20 })
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [] }) })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountView()
    try {
      const buttons = wrapper.findAll('button').filter(b => b.text().includes('video.action'))
      expect(buttons).toHaveLength(1)
      expect(fetchMock).not.toHaveBeenCalled()
      await buttons[0].trigger('click')
      await flushPromises()
      expect(fetchMock).toHaveBeenCalledWith('/v1/videos/models', expect.objectContaining({ method: 'GET' }))
      expect(wrapper.text()).toContain('video.empty')
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
  })

  describe('CC Switch default model selection', () => {
    const setGroup = (platform: string, models: string[], enabled = true) => {
      const key = { ...createApiKey(), group_id: 1, group: { id: 1, name: 'Test', platform, model_allowlist: { enabled, models } } }
      listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    }
    const importButton = (wrapper: VueWrapper) => getButtonByText(wrapper, 'keys.importToCcSwitch')

    it.each([
      { platform: 'openai', choice: 'codexHttp', webSocket: false },
      { platform: 'openai', choice: 'codexWebSocket', webSocket: true },
      { platform: 'grok', choice: '', webSocket: undefined },
      { platform: 'anthropic', choice: '', webSocket: undefined },
      { platform: 'gemini', choice: '', webSocket: undefined },
    ])('imports the selected allowlisted model for $platform $choice only after confirmation', async ({ platform, choice, webSocket }) => {
      setGroup(platform, ['custom-first', 'custom-second'])
      const open = vi.spyOn(window, 'open').mockImplementation(() => null)
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (choice) await getButtonByText(wrapper, `keys.ccsClientSelect.${choice}`).trigger('click')
      await flushPromises()
      expect(open).not.toHaveBeenCalled()
      expect(wrapper.get<HTMLSelectElement>('#ccs-default-model').element.value).toBe('custom-first')
      expect(wrapper.findAll('[role="dialog"]')).toHaveLength(1)
      await wrapper.get('#ccs-default-model').setValue('custom-second')
      await getButtonByText(wrapper, 'common.confirm').trigger('click')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('model')).toBe('custom-second')
      if (platform === 'openai') {
        const payload = JSON.parse(atob(params.get('config') || '')) as { config: string }
        expect(payload.config).toContain('model = "custom-second"')
        expect(payload.config).toContain(`supports_websockets = ${webSocket}`)
      }
      wrapper.unmount()
      open.mockRestore()
    })

    it('cancels without launching CC Switch', async () => {
      setGroup('openai', ['custom-model'])
      const open = vi.spyOn(window, 'open').mockImplementation(() => null)
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      await flushPromises()
      await getButtonByText(wrapper, 'common.cancel').trigger('click')
      expect(open).not.toHaveBeenCalled()
      expect(wrapper.find('#ccs-default-model').exists()).toBe(false)
      wrapper.unmount()
      open.mockRestore()
    })

    it('blocks an empty enabled allowlist', async () => {
      setGroup('openai', [])
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toBe('keys.ccsModelSelect.empty')
      expect(getButtonByText(wrapper, 'common.confirm').attributes('disabled')).toBeDefined()
      wrapper.unmount()
    })

    it.each(['claudeCode', 'geminiCli'])('preserves the Antigravity client choice %s', async (client) => {
      setGroup('antigravity', ['custom-model'])
      const open = vi.spyOn(window, 'open').mockImplementation(() => null)
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      await getButtonByText(wrapper, `keys.ccsClientSelect.${client}`).trigger('click')
      await flushPromises()
      await getButtonByText(wrapper, 'common.confirm').trigger('click')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(client === 'claudeCode' ? 'claude' : 'gemini')
      expect(params.get('model')).toBe('custom-model')
      wrapper.unmount()
      open.mockRestore()
    })

    it('shows a failure and blocks importing if wildcard discovery fails', async () => {
      setGroup('openai', ['gpt-*'])
      vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('network')))
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toBe('keys.ccsModelSelect.loadFailed')
      expect(getButtonByText(wrapper, 'common.confirm').attributes('disabled')).toBeDefined()
      wrapper.unmount()
      vi.unstubAllGlobals()
    })

    it('ignores a wildcard response after cancelling and reopening another key', async () => {
      setGroup('openai', ['gpt-*'])
      let resolveResponse!: (value: unknown) => void
      vi.stubGlobal('fetch', vi.fn().mockReturnValue(new Promise(resolve => { resolveResponse = resolve })))
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      expect(getButtonByText(wrapper, 'common.confirm').attributes('disabled')).toBeDefined()
      await getButtonByText(wrapper, 'common.cancel').trigger('click')
      setGroup('openai', ['other-model'])
      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      await flushPromises()
      resolveResponse({ ok: true, json: async () => ({ data: [{ id: 'gpt-old' }] }) })
      await flushPromises()
      expect(wrapper.get<HTMLSelectElement>('#ccs-default-model').element.value).toBe('other-model')
      wrapper.unmount()
      vi.unstubAllGlobals()
    })

    it('retains the existing default when allowlisting is disabled', async () => {
      setGroup('openai', ['custom-model'], false)
      const open = vi.spyOn(window, 'open').mockImplementation(() => null)
      const wrapper = await mountView()
      await importButton(wrapper).trigger('click')
      if (wrapper.text().includes('keys.ccsClientSelect.codexHttp')) {
        await getButtonByText(wrapper, 'keys.ccsClientSelect.codexHttp').trigger('click')
      }
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('model')).toBe('gpt-6.1-sol')
      const payload = JSON.parse(atob(params.get('config') || '')) as { config: string }
      expect(payload.config).toContain('model = "gpt-6.1-sol"')
      expect(wrapper.find('#ccs-default-model').exists()).toBe(false)
      wrapper.unmount()
      open.mockRestore()
    })
  })

  it.each([
    { platform: 'openai', choice: 'codexHttp', app: 'codex', webSocket: false },
    { platform: 'openai', choice: 'codexWebSocket', app: 'codex', webSocket: true },
    { platform: 'antigravity', choice: 'geminiCli', app: 'gemini', webSocket: undefined },
  ])('imports a $platform key to CC Switch after choosing $choice', async ({ platform, choice, app, webSocket }) => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group: { id: 1, name: 'Test group', platform } }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)

    try {
      const importButton = getButtonByText(wrapper, 'keys.importToCcSwitch')
      await importButton.trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).not.toHaveBeenCalled()

      await importButton.trigger('click')
      await getButtonByText(wrapper, `keys.ccsClientSelect.${choice}`).trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).toHaveBeenCalledTimes(1)
      expect(open).toHaveBeenCalledWith(expect.stringMatching(/^ccswitch:\/\/v1\/import\?/), '_self')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(app)

      if (webSocket === undefined) {
        expect(params.get('endpoint')).toBe(`${window.location.origin}/antigravity`)
        expect(params.has('config')).toBe(false)
      } else {
        const { config } = JSON.parse(atob(params.get('config') || '')) as { config: string }
        const [, provider] = config.split('[model_providers.sub2api]\n')
        expect(provider).toContain(`\nsupports_websockets = ${webSocket}\n`)
        expect(provider).toContain(`base_url = "${window.location.origin}"`)
        expect(provider).toContain('experimental_bearer_token = "sk-test-key"')
      }
    } finally {
      open.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { choice: 'claudeCode', app: 'claude' },
    { choice: 'codexHttp', app: 'codex' },
    { choice: 'geminiCli', app: 'gemini' },
  ])('imports a composite key to CC Switch as $app after choosing $choice', async ({ choice, app }) => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group: { id: 1, name: 'Composite group', platform: 'composite' } }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)

    try {
      await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      expect(open).not.toHaveBeenCalled()
      const dialogText = wrapper.get('[role="dialog"]').text()
      expect(dialogText).toContain('keys.ccsClientSelect.claudeCode')
      expect(dialogText).toContain('keys.ccsClientSelect.codexHttp')
      expect(dialogText).toContain('keys.ccsClientSelect.geminiCli')
      expect(dialogText).not.toContain('keys.ccsClientSelect.codexWebSocket')

      await getButtonByText(wrapper, `keys.ccsClientSelect.${choice}`).trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).toHaveBeenCalledTimes(1)
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(app)

      if (app === 'claude' || app === 'gemini') {
        expect(params.get('endpoint')).toBe(window.location.origin)
        expect(params.has('config')).toBe(false)
      } else {
        const { config } = JSON.parse(atob(params.get('config') || '')) as { config: string }
        const [, provider] = config.split('[model_providers.sub2api]\n')
        expect(provider).toContain('\nsupports_websockets = false\n')
        expect(provider).toContain(`base_url = "${window.location.origin}"`)
      }
    } finally {
      open.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { initialStatus: 'quota_exhausted', status: 'active', formStatus: 'active' },
    { initialStatus: 'inactive', status: 'inactive', formStatus: 'inactive' },
    { initialStatus: 'active', status: 'active', formStatus: 'inactive' },
  ] as const)('syncs quota reset from $initialStatus to $status with form status $formStatus', async ({ initialStatus, status, formStatus }) => {
    const key: ApiKey = {
      ...createApiKey(), group_id: 1, quota: 10, quota_used: 10,
      status: initialStatus,
    }
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockResolvedValue({ ...key, status, quota_used: 0 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Unsaved name')
    const statusSelect = wrapper.findAllComponents({ name: 'Select' })
      .find((select) => select.props('options').length === 2 &&
        select.props('options')[0].value === 'active')!
    statusSelect.vm.$emit('update:modelValue', 'inactive')
    await wrapper.get('button[title="keys.resetQuotaUsed"]').trigger('click')
    const confirmation = wrapper.findAllComponents({ name: 'ConfirmDialog' })
      .find((dialog) => dialog.props('title') === 'keys.resetQuotaTitle')!
    confirmation.vm.$emit('confirm')
    await flushPromises()

    expect(updateKey).toHaveBeenNthCalledWith(1, key.id, { reset_quota: true })
    expect(wrapper.findComponent({ name: 'DataTable' }).props('data')[0])
      .toMatchObject({ status, quota_used: 0 })
    expect(statusSelect.props('modelValue')).toBe(formStatus)
    expect((wrapper.get('[data-tour="key-form-name"]').element as HTMLInputElement).value)
      .toBe('Unsaved name')

    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenNthCalledWith(2, key.id, expect.objectContaining({ name: 'Unsaved name', status: formStatus }))
    wrapper.unmount()
  })

  it('uses the default API key columns with low-frequency columns hidden', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'group',
      'current_concurrency',
      'usage',
      'expires_at',
      'status',
      'created_at',
      'actions',
    ])
    expect(visibleColumnKeys(wrapper)).not.toContain('rate_limit')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_at')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_ip')
    expect(visibleColumnKeys(wrapper)).not.toContain('id')
  })

  it('opens bulk editing with only selected visible keys', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    expect(table.props('selectable')).toBe(true)
    table.vm.$emit('update:selectedKeys', [1, 99])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    const modal = wrapper.findComponent({ name: 'BulkEditKeysModal' })
    expect(modal.props('show')).toBe(true)
    expect(modal.props('selectedKeys').map((key: ApiKey) => key.id)).toEqual([1])
    wrapper.unmount()
  })

  it.each(['filter', 'page size', 'sort'])('clears selection on %s changes', async (change) => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    if (change === 'filter') {
      wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    } else if (change === 'page size') {
      await wrapper.get('[data-test="page-size-50"]').trigger('click')
    } else {
      table.vm.$emit('sort', 'created_at', 'asc')
    }
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    expect(wrapper.find('[data-test="bulk-edit-keys"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('removes successful keys from the selection and refreshes the table', async () => {
    listKeys.mockResolvedValue({
      items: [createApiKey(), { ...createApiKey(), id: 2, name: 'Second' }],
      total: 2, pages: 1
    })
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1, 2])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    wrapper.findComponent({ name: 'BulkEditKeysModal' }).vm.$emit('updated', [1])
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(2)
    expect(table.props('selectedKeys')).toEqual([2])
    wrapper.unmount()
  })

  it('drops keys that are no longer visible after a refresh', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    listKeys.mockResolvedValue({ items: [], total: 0, pages: 0 })
    await wrapper.get('button[title="Refresh"]').trigger('click')
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    wrapper.unmount()
  })

  it('shows a hidden column when toggled and persists the preference', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Rate Limit').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('rate_limit')
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['id', 'last_used_at', 'last_used_ip'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('shows the API key ID column when toggled', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'ID').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('id')
    expect(wrapper.get('[data-test="key-id"]').text()).toBe('#1')
    expect(visibleColumnMeta(wrapper).find((column) => column.key === 'id')?.sortable).toBe(true)
  })

  it('shows the last used IP column when toggled', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), last_used_ip: '203.0.113.10' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Last Used IP').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('last_used_ip')
    expect(wrapper.get('[data-test="last-used-ip"]').text()).toBe('203.0.113.10')
  })

  it('restores column preferences from localStorage on mount', async () => {
    localStorage.setItem('api-key-hidden-columns', JSON.stringify(['group', 'created_at']))
    localStorage.setItem('api-key-column-settings-version', '1')

    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'current_concurrency',
      'usage',
      'rate_limit',
      'expires_at',
      'status',
      'last_used_at',
      'actions',
    ])
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['group', 'created_at', 'last_used_ip', 'id'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('does not include always-visible columns in the toggleable menu', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await nextTick()

    const columnMenuText = wrapper.text()
    expect(columnMenuText).toContain('API Key')
    expect(columnMenuText).toContain('ID')
    expect(columnMenuText).toContain('Current Concurrency')
    expect(columnMenuText).toContain('Rate Limit')
    expect(columnMenuText).toContain('Last Used IP')
    expect(columnMenuText).not.toContain('Name')
    expect(columnMenuText).not.toContain('Actions')
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })

  it('marks current concurrency as sortable', async () => {
    const wrapper = await mountView()

    const currentConcurrencyColumn = visibleColumnMeta(wrapper).find(
      (column) => column.key === 'current_concurrency'
    )
    expect(currentConcurrencyColumn?.sortable).toBe(true)
  })

  it.each([
    { key: 'current_concurrency', order: 'asc' },
    { key: 'group', order: 'asc' },
    { key: 'group', order: 'desc' },
  ] as const)('keeps filters and resets pagination and selection when sorting $key $order', async ({ key, order }) => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'OpenAI' }])
    const wrapper = await mountView()

    await wrapper.get('[data-test="page-size-50"]').trigger('click')
    await flushPromises()

    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('update:modelValue', 'target')
    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'Select' })
    await selects[0].vm.$emit('update:modelValue', 42)
    await flushPromises()
    await selects[1].vm.$emit('update:modelValue', 'active')
    await flushPromises()

    await wrapper.get('[data-test="page-2"]').trigger('click')
    await flushPromises()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    expect(table.props('selectedKeys')).toEqual([1])
    expect(visibleColumnMeta(wrapper).find((column) => column.key === key)?.sortable).toBe(true)
    listKeys.mockClear()

    table.vm.$emit('sort', key, order)
    await flushPromises()

    expect(table.props('selectedKeys')).toEqual([])
    expect(listKeys).toHaveBeenLastCalledWith(
      1,
      50,
      {
        search: 'target',
        status: 'active',
        group_id: 42,
        sort_by: key,
        sort_order: order,
      },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })

  describe('create provider selection', () => {
    const platforms = ['anthropic', 'openai', 'kimi', 'zhipu', 'deepseek', 'minimax', 'gemini', 'grok', 'antigravity', 'composite', 'opencode_go', 'typesafe']
    const availableGroups = platforms.map((platform, index) => ({
      id: index + 1,
      // Deliberately ambiguous names: classification must follow the platform.
      name: `Shared group ${index + 1}`,
      platform,
      rate_multiplier: 1,
      subscription_type: 'standard',
    }))
    const groupSelect = (wrapper: VueWrapper) => wrapper.findComponent('[data-tour="key-form-group"]')
    const optionIds = (wrapper: VueWrapper) => groupSelect(wrapper).props('options').map((option: { value: number }) => option.value)
    const chooseProvider = (wrapper: VueWrapper, value: string) => wrapper.get(`input[name="key-provider"][value="${value}"]`).setValue()
    const openCreate = async () => {
      const wrapper = await mountView()
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      return wrapper
    }

    beforeEach(() => {
      getAvailableGroups.mockResolvedValue(availableGroups)
    })

    it.each(['active', 'empty', 'failed'])('preserves the ordinary option and blocks unrelated products in a mixed group (%s)', async state => {
      const m = fixtures[1]
      getAvailableGroups.mockResolvedValue([{ id: 3, name: '图片生成', platform: 'openai',
        media_models: state === 'empty' ? [] : [m], allow_image_generation: true }])
      directory.mockImplementation(async path => {
        if (state === 'failed') throw { status: 503 }
        return { data: [loginRow(path === '/video/models' ? m : fixtures[0])] }
      })
      const w = await openCreate()
      await flushPromises()
      expect(optionIds(w)).toEqual([3])
      await getButtonByText(w, 'video.imageUse').trigger('click')
      await flushPromises()
      expect(optionIds(w)).toEqual([])
      await getButtonByText(w, 'video.videoUse').trigger('click')
      await flushPromises()
      expect(optionIds(w)).toEqual(state === 'active' ? [3] : [])
      expect(keysAPI.create).not.toHaveBeenCalled()
      w.unmount()
    })

    it.each(['ready', 'empty', 'error', 'legacy'])('retains authorized images when adapter catalog is %s', async mode => {
      const old = {
        id: 73, name: 'GPT 图像', media_type: 'image', status: 'active', platform: 'openai',
        subscription_type: 'standard', allow_image_generation: true, image_count_billing: true,
        image_price_1k: 0.2, model_allowlist: { enabled: true, models: ['gpt-image-2'] }
      }
      const extra = { ...old, id: 74, name: 'Seedream', image_price_1k: 0.20, model_allowlist: { enabled: true, models: ['sr-5.5'] } }
      const sr = {
        model: 'sr-5.5', media_type: 'image', available: true, group_id: 74, group_name: 'Seedream', unit: 'image', price_cny: 0.20,
        prices: { '1024x1024': 0.20 }, sizes: ['1024x1024'], qualities: ['1k'], brand: 'Seedream',
        icon_key: 'seedream', supports_edit: false, max_images: 1
      }
      getAvailableGroups.mockResolvedValue([old, extra])
      directory.mockImplementation(async (path: string) => {
        if (path !== '/image/models') return { data: [] }
        if (mode === 'legacy' || mode === 'error') throw { status: mode === 'legacy' ? 404 : 503 }
        return { data: mode === 'empty' ? [] : [sr] }
      })
      const w = await openCreate()
      await getButtonByText(w, 'video.imageUse').trigger('click')
      await flushPromises()
      expect(optionIds(w)).toEqual(mode === 'ready' ? [73, 74] : [73])
      expect(keysAPI.create).not.toHaveBeenCalled()
      if (mode === 'ready') {
        groupSelect(w).vm.$emit('update:modelValue', 74)
        await nextTick()
        expect(w.text()).toContain('0.2 video.balance')
        expect(w.text()).toContain('1024x1024')
        groupSelect(w).vm.$emit('update:modelValue', 73)
        await nextTick()
        expect(w.text()).not.toContain('1024x1024')
      }
      w.unmount()
    })

    it('hands the new key directly to copy and setup even if not in the refreshed page', async () => {
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('Example')
      await groupSelect(wrapper).vm.$emit('update:modelValue', 1)
      const created = { ...createApiKey(), id: 22, name: 'Example', group_id: 1, key: 'sk-synthetic-key-example' }
      vi.mocked(keysAPI.create).mockResolvedValue(created)
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      const result = wrapper.get('[data-testid="created-key"]')
      expect(result.text()).toContain('Example')
      expect(result.html()).not.toContain(created.key)
      expect(copyToClipboard).not.toHaveBeenCalled()
      copyToClipboard.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
      await result.get('.btn-primary').trigger('click')
      await flushPromises()
      expect(result.text()).not.toContain('keys.copied')
      await result.get('.btn-primary').trigger('click')
      await flushPromises()
      expect(copyToClipboard).toHaveBeenLastCalledWith(created.key, 'keys.copied')
      expect(result.text()).toContain('keys.copied')
      await result.get('.btn-secondary').trigger('click')
      await flushPromises()
      expect(wrapper.findComponent({ name: 'UseKeyModal' }).props()).toMatchObject({ show: true, apiKey: created.key, platform: availableGroups[0].platform })
      wrapper.unmount()
    })

    it('shows only configured rate counts for single and aggregate choices', async () => {
      getAvailableGroups.mockResolvedValue([
        { ...availableGroups[0], description: 'Original', model_rate_multiplier_count: 2 },
        { ...availableGroups[1], model_rate_multiplier_count: 0 },
        availableGroups[2],
      ])
      const wrapper = await openCreate()
      expect(groupSelect(wrapper).props('options')[0].description).toBe('Rates: 2\nOriginal')
      await groupSelect(wrapper).vm.$emit('update:modelValue', 1)
      expect(wrapper.text()).toContain('Rates: 2')
      await chooseProvider(wrapper, 'openai')
      expect(wrapper.text()).not.toContain('Rates:')
      await wrapper.get('[data-testid="key-aggregate-toggle"]').setValue(true)
      const rows = wrapper.findAll('[data-testid="key-aggregate-groups"] label')
      expect(rows.map((row) => row.text())).toEqual(['Rates: 2', '', ''])
    })

    it('classifies all configured platforms and retains the complete table filter', async () => {
      const wrapper = await openCreate()
      expect(wrapper.findAll('input[name="key-provider"]')).toHaveLength(4)
      expect(optionIds(wrapper)).toEqual([1])
      await chooseProvider(wrapper, 'openai')
      expect(optionIds(wrapper)).toEqual([2])
      await chooseProvider(wrapper, 'domestic')
      expect(optionIds(wrapper)).toEqual([3, 4, 5, 6])
      await chooseProvider(wrapper, 'other')
      expect(optionIds(wrapper)).toEqual([7, 8, 9, 10, 11, 12])
      expect(wrapper.findAllComponents({ name: 'Select' })[0].props('options')).toHaveLength(14)
    })

    it('clears the previous group on provider change and submits only the newly selected group', async () => {
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('My key')
      await groupSelect(wrapper).vm.$emit('update:modelValue', 1)
      await chooseProvider(wrapper, 'domestic')
      expect(groupSelect(wrapper).props('modelValue')).toBeNull()
      await wrapper.get('#key-form').trigger('submit')
      expect(keysAPI.create).not.toHaveBeenCalled()
      expect(showError).toHaveBeenCalledWith('keys.groupRequired')

      await groupSelect(wrapper).vm.$emit('update:modelValue', 5)
      vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), group_id: 5 })
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(keysAPI.create).toHaveBeenCalledOnce()
      expect(vi.mocked(keysAPI.create).mock.calls[0].slice(0, 2)).toEqual(['My key', 5])
    })

    it('defaults to a provider with available groups and disables empty categories', async () => {
      getAvailableGroups.mockResolvedValue([availableGroups[5]])
      const wrapper = await openCreate()
      expect(wrapper.get<HTMLInputElement>('input[value="domestic"]').element.checked).toBe(true)
      expect(wrapper.get<HTMLInputElement>('input[value="anthropic"]').element.disabled).toBe(true)
      expect(optionIds(wrapper)).toEqual([6])
    })

    it('shows the empty state when no groups are available', async () => {
      getAvailableGroups.mockResolvedValue([])
      const wrapper = await openCreate()
      expect(wrapper.get('[data-tour="key-form-provider"]').text()).toContain('common.noGroupsAvailable')
      expect(optionIds(wrapper)).toEqual([])
      expect(wrapper.findAll<HTMLInputElement>('input[name="key-provider"]').every((input) => input.element.disabled)).toBe(true)
    })

    it('selects an available provider when groups arrive after opening', async () => {
      let resolveGroups!: (value: typeof availableGroups) => void
      getAvailableGroups.mockReturnValue(new Promise((resolve) => { resolveGroups = resolve }))
      const wrapper = await openCreate()
      resolveGroups([availableGroups[1]])
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('input[value="openai"]').element.checked).toBe(true)
      expect(optionIds(wrapper)).toEqual([2])
    })

    it('resets provider and group when reopening create, and preserves edit options', async () => {
      const wrapper = await openCreate()
      await chooseProvider(wrapper, 'domestic')
      await groupSelect(wrapper).vm.$emit('update:modelValue', 5)
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      expect(optionIds(wrapper)).toEqual([1])
      expect(groupSelect(wrapper).props('modelValue')).toBeNull()
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      expect(wrapper.find('[data-tour="key-form-provider"]').exists()).toBe(false)
      expect(optionIds(wrapper)).toHaveLength(12)
    })
  })

  describe('aggregate keys', () => {
    it('imports aggregate keys with an explicitly chosen merged model and no unsupported transport', async () => {
      listKeys.mockResolvedValue({ items: [{ ...createApiKey(), group_id: 1, group_ids: [1, 2], group: { id: 1, platform: 'openai' } }], total: 1, page: 1, page_size: 20, pages: 1 })
      const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'claude-test' }, { id: 'gpt-test' }] }) })
      vi.stubGlobal('fetch', fetchMock)
      const open = vi.spyOn(window, 'open').mockImplementation(() => null)
      try {
        const wrapper = await mountView()
        await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
        await flushPromises()
        expect(open).not.toHaveBeenCalled()
        expect(wrapper.find('[data-testid="ccs-codex-websocket"]').exists()).toBe(false)
        await wrapper.get('#ccs-default-model').setValue('gpt-test')
        await getButtonByText(wrapper, 'common.confirm').trigger('click')
        const params = new URL(open.mock.calls[0][0] as string).searchParams
        expect(params.get('app')).toBe('claude')
        expect(params.get('model')).toBe('gpt-test')
        wrapper.unmount()
      } finally {open.mockRestore(); vi.unstubAllGlobals()}
    })

    const groups = [
      { id: 1, name: 'Claude', platform: 'anthropic', rate_multiplier: 1, subscription_type: 'standard' },
      { id: 2, name: 'GPT', platform: 'openai', rate_multiplier: 2, subscription_type: 'standard' },
    ]
    it('requires multiple selections and creates one key across providers', async () => {
      getAvailableGroups.mockResolvedValue(groups)
      vi.mocked(keysAPI.create).mockResolvedValue(createApiKey())
      const wrapper = await mountView()
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      await wrapper.get('[data-tour="key-form-name"]').setValue('Maus')
      await wrapper.get('[data-testid="key-aggregate-toggle"]').setValue(true)
      expect(wrapper.find('[data-tour="key-form-provider"]').exists()).toBe(false)
      const options = wrapper.findAll('[data-testid="key-aggregate-groups"] input')
      await options[0].setValue(true)
      await wrapper.get('#key-form').trigger('submit')
      expect(keysAPI.create).not.toHaveBeenCalled()
      expect(showError).toHaveBeenCalledWith('keys.aggregate.required')
      await options[1].setValue(true)
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      const request = vi.mocked(keysAPI.create).mock.calls[0]
      expect(request[0]).toBe('Maus')
      expect(request[7]).toMatchObject({ group_ids: [1, 2] })
      wrapper.unmount()
    })
    it('preserves aggregate membership when renaming an existing key', async () => {
      getAvailableGroups.mockResolvedValue(groups)
      listKeys.mockResolvedValue({ items: [{ ...createApiKey(), group_id: 1, group_ids: [1, 2] }], total: 1, page: 1, page_size: 20, pages: 1 })
      updateKey.mockResolvedValue(createApiKey())
      const wrapper = await mountView()
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      expect(wrapper.get<HTMLInputElement>('[data-testid="key-aggregate-toggle"]').element.checked).toBe(true)
      expect(wrapper.findAll<HTMLInputElement>('[data-testid="key-aggregate-groups"] input').map(input => input.element.checked)).toEqual([true, true])
      await wrapper.get('[data-tour="key-form-name"]').setValue('Renamed')
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(updateKey).toHaveBeenCalledWith(1, expect.objectContaining({ name: 'Renamed', group_ids: [1, 2] }))
      expect(updateKey.mock.calls[0][1]).not.toHaveProperty('group_id')
      wrapper.unmount()
    })
  })

  describe('usage stats loading', () => {
    it.each([{}, { stats: null }, { stats: { 1: {} } }])('keeps keys usable with unavailable amounts: %o', async (response) => {
      getDashboardApiKeysUsage.mockResolvedValueOnce(response)
      const wrapper = await mountView()
      expect(wrapper.findComponent({ name: 'DataTable' }).props('data')).toHaveLength(1)
      expect(wrapper.get('[data-test="usage"]').text()).toContain('—')
      expect(wrapper.get('[data-test="usage"]').text()).not.toContain('$')
      wrapper.unmount()
    })

    it('renders the key list without waiting for slow usage stats', async () => {
      let resolveUsage!: (value: { stats: Record<string, unknown> }) => void
      getDashboardApiKeysUsage.mockReturnValue(new Promise((resolve) => { resolveUsage = resolve }))
      const wrapper = await mountView()

      const table = wrapper.findComponent({ name: 'DataTable' })
      expect(table.props('loading')).toBe(false)
      expect(table.props('data')).toHaveLength(1)
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)

      resolveUsage({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0.5, total_actual_cost: 12.25 } },
      })
      await flushPromises()
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      expect(wrapper.get('[data-test="usage"]').text()).toContain('$12.2500')
    })

    it('stops showing usage placeholders when the usage request fails', async () => {
      const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
      getDashboardApiKeysUsage.mockRejectedValue(new Error('timeout'))
      const wrapper = await mountView()

      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      const usage = () => wrapper.get('[data-test="usage"]').text()
      expect(usage()).not.toContain('$')
      expect(usage()).toContain('—')

      getDashboardApiKeysUsage.mockResolvedValueOnce({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0, total_actual_cost: 12 } },
      })
      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).toContain('$0.0000')
      expect(usage()).toContain('$12.0000')

      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).not.toContain('$')
      consoleError.mockRestore()
    })
  })
})
