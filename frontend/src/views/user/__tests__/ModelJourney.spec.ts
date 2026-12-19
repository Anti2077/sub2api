import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import { createI18n } from 'vue-i18n'
import dashboard from '@/i18n/locales/zh/dashboard'
import common from '@/i18n/locales/zh/common'
import AvailableChannelsView from '../AvailableChannelsView.vue'
import ChannelStatusV1View from '../ChannelStatusV1View.vue'
import ModelServiceNav from '@/components/modelPlaza/ModelServiceNav.vue'

const mocks = vi.hoisted(() => ({
  channels: vi.fn(), rates: vi.fn(), list: vi.fn(),
  auth: { isAuthenticated: true, isSimpleMode: false },
  app: { backendModeEnabled: false, cachedPublicSettings: {
    channel_monitor_enabled: true, model_plaza_enabled: true, available_channels_enabled: true,
  } },
}))
vi.mock('@/api/channels', () => ({ default: { getAvailable: mocks.channels } }))
vi.mock('@/api/groups', () => ({ default: { getUserGroupRates: mocks.rates } }))
vi.mock('@/api/channelMonitor', () => ({ list: mocks.list, status: vi.fn() }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks.app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => mocks.auth }))

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.resetAllMocks()
  mocks.auth.isSimpleMode = false
  mocks.app.backendModeEnabled = false
  mocks.app.cachedPublicSettings.channel_monitor_enabled = true
  mocks.rates.mockResolvedValue({})
  mocks.channels.mockResolvedValue([{ name: 'Atlas', platforms: [{ platform: 'openai', groups: [],
    supported_models: [{ name: 'Atlas' }, { name: 'Atlas Pro' }] }] }])
  mocks.list.mockResolvedValue({ items: [] })
})

async function setup(path: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: ['/model-plaza', '/available-channels', '/monitor']
    .map(url => ({ path: url, component: { template: '<div />' } })) })
  await router.push(path)
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...dashboard, ...common } } })
  return { plugins: [router, i18n], stubs: {
    AppLayout: { template: '<div><slot /></div>' },
    TablePageLayout: { template: '<div><slot name="actions"/><slot name="filters"/><slot name="table"/></div>' },
    AvailableChannelsTable: { props: ['rows'], template: '<output>{{ JSON.stringify(rows) }}</output>' },
    MonitorCardGrid: true, MonitorDetailDialog: true, AutoRefreshButton: true,
  } }
}

describe('model journey', () => {
  it('keeps an exact model even if the channel itself shares its name', async () => {
    const wrapper = mount(AvailableChannelsView, { global: await setup('/available-channels?model=Atlas') })
    await flushPromises()
    expect(wrapper.get('output').text()).not.toContain('Atlas Pro')
    expect(wrapper.get('a[href^="/monitor"]').attributes('href')).toBe('/monitor?model=Atlas')
    await wrapper.get('input').setValue('At')
    expect(wrapper.get('output').text()).toContain('Atlas Pro')
    expect(wrapper.get('a[href^="/monitor"]').attributes('href')).toBe('/monitor')
    await wrapper.get('input').setValue('Pro')
    expect(wrapper.get('a[href^="/model-plaza"]').attributes('href')).toBe('/model-plaza?embedded=1&model=Atlas+Pro')
  })

  it('reports missing rates separately and recovers without dropping the model', async () => {
    mocks.rates.mockRejectedValueOnce(new Error())
    const wrapper = mount(AvailableChannelsView, { global: await setup('/available-channels?model=Atlas') })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('专属倍率')
    mocks.channels.mockRejectedValueOnce(new Error())
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('渠道列表更新失败')
    expect(wrapper.get('output').text()).toContain('Atlas')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.get('input').element.value).toBe('Atlas')
  })

  it('does not report healthy on missing or stale monitoring data', async () => {
    const wrapper = mount(ChannelStatusV1View, { global: await setup('/monitor?model=Atlas') })
    await flushPromises()
    expect(wrapper.text()).toContain('不代表模型不可用')
    expect(wrapper.text()).not.toContain('全部正常')
    mocks.list.mockResolvedValueOnce({ items: [{ primary_model: 'Atlas', primary_status: 'operational' }] })
    await wrapper.get('button[title="刷新"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('全部正常')
    mocks.list.mockRejectedValueOnce(new Error())
    await wrapper.get('button[title="刷新"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('全部正常')
    expect(wrapper.get('[role="alert"]').text()).toContain('过时')
  })

  it('respects disabled features and simple mode', async () => {
    mocks.auth.isSimpleMode = true
    mocks.app.cachedPublicSettings.channel_monitor_enabled = false
    const wrapper = mount(ModelServiceNav, { props: { busy: false, summary: 'Demo' }, global: await setup('/model-plaza') })
    expect(wrapper.find('a').exists()).toBe(false)
  })
})
