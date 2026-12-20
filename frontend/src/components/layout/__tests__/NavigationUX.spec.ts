import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AppLayout from '../AppLayout.vue'
import { motionOverride } from '@/components/common/motionPreference'

const desktop = ref(true)
const system = vi.hoisted(() => {
  const media = Object.assign(new EventTarget(), { matches: true })
  const original = window.matchMedia
  vi.stubGlobal('matchMedia', (query: string) => query.includes('prefers-reduced-motion') ? media : original(query))
  return media
})

function setSystemReduced(reduced: boolean) {
  system.matches = !reduced
  system.dispatchEvent(new Event('change'))
}
const app = reactive({
  mobileOpen: false,
  sidebarCollapsed: false,
  sidebarScrollTop: 0,
  backendModeEnabled: false,
  siteName: 'Test Coast',
  docUrl: '',
  siteLogo: '/example.svg',
  publicSettingsLoaded: true,
  cachedPublicSettings: {
    subscription_enabled: true,
    model_plaza_enabled: true,
    channel_monitor_enabled: true,
    available_channels_enabled: true,
    custom_menu_items: [
      { id: 'tide', visibility: 'user', label: 'Tide tables', sort_order: 2 },
      { id: 'buoy', visibility: 'user', label: 'Buoy', sort_order: 1 },
      { id: 'restricted', visibility: 'admin', label: 'Restricted', sort_order: 0 }
    ]
  },
  toggleMobileSidebar() { this.mobileOpen = !this.mobileOpen },
  setMobileOpen(open: boolean) { this.mobileOpen = open },
  toggleSidebar() { this.sidebarCollapsed = !this.sidebarCollapsed }
})
const auth = reactive({
  isAdmin: true,
  isSimpleMode: false,
  user: { username: 'Sample', role: 'admin', balance: 12.34, frozen_balance: 0.56 }
})
const admin = {
  fetch: vi.fn(),
  paymentEnabled: true,
  customMenuItems: [{ id: 'control', visibility: 'admin', label: 'Harbor control', sort_order: 0 }]
}
const onboarding = {
  setReplayCallback: vi.fn(),
  isCurrentStep: (selector: string) => selector === '[data-tour="sidebar-my-keys"]',
  nextStep: vi.fn(),
  replay: vi.fn()
}
const translate = (key: string) => key

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate }) }))
vi.mock('@/i18n', () => ({ i18n: {} }))
vi.mock('@vueuse/core', () => ({ useMediaQuery: () => desktop }))
vi.mock('@/stores', () => ({
  useAppStore: () => app,
  useAuthStore: () => auth,
  useAdminSettingsStore: () => admin,
  useOnboardingStore: () => onboarding
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => admin }))
vi.mock('@/stores/onboarding', () => ({ useOnboardingStore: () => onboarding }))
vi.mock('@/composables/useOnboardingTour', () => ({ useOnboardingTour: () => ({ replayTour: vi.fn() }) }))
vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({ canUseBatchImage: ref(false), refreshBatchImageAccess: vi.fn() })
}))
vi.mock('@/components/common/VersionBadge.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/common/AnnouncementBell.vue', () => ({ default: { template: '<button />' } }))
vi.mock('@/components/common/LocaleSwitcher.vue', () => ({ default: { template: '<button />' } }))
vi.mock('@/components/common/SubscriptionProgressMini.vue', () => ({ default: { template: '<button />' } }))

const scroll = vi.fn()
let wrapper: VueWrapper
async function render(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/custom/:id', name: 'CustomPage', component: {} },
      { path: '/:pathMatch(.*)*', component: {}, meta: { title: 'Example' } }
    ]
  })
  await router.push(path)
  wrapper = mount(AppLayout, {
    attachTo: document.body,
    global: { plugins: [router], mocks: { $t: translate }, stubs: { transition: true } }
  })
  await flushPromises()
  return router
}

beforeEach(() => {
  localStorage.setItem('admin-navigation', 'rail')
  desktop.value = true
  Object.assign(app, { mobileOpen: false, sidebarCollapsed: false, sidebarScrollTop: 0, backendModeEnabled: false })
  app.cachedPublicSettings.subscription_enabled = true
  app.cachedPublicSettings.model_plaza_enabled = true
  app.cachedPublicSettings.channel_monitor_enabled = true
  app.cachedPublicSettings.available_channels_enabled = true
  auth.isAdmin = true
  auth.user.role = 'admin'
  auth.isSimpleMode = false
  Object.defineProperty(Element.prototype, 'scrollIntoView', { configurable: true, value: scroll })
})

it('本站展示完整横标，配置自定义图标或其他站名时保留原品牌', async () => {
  await render('/dashboard')
  try {
    app.siteName = 'Anti2077 API'
    app.siteLogo = ''
    await nextTick()
    expect(wrapper.findAll('.tide-wordmark img')).toHaveLength(2)
    app.siteLogo = '/example.svg'
    await nextTick()
    expect(wrapper.find('.tide-wordmark').exists()).toBe(false)
    expect(wrapper.get('img[src="/example.svg"]').exists()).toBe(true)
    app.siteName = 'Test Coast'
    app.siteLogo = ''
    await nextTick()
    expect(wrapper.find('.tide-wordmark').exists()).toBe(false)
  } finally {
    Object.assign(app, { siteName: 'Test Coast', siteLogo: '/example.svg' })
  }
})

afterEach(() => {
  localStorage.removeItem('admin-navigation')
  localStorage.removeItem('user-navigation')
  wrapper?.unmount()
  localStorage.removeItem('anti2077:reduce-motion')
  motionOverride.value = null
  setSystemReduced(false)
  Reflect.deleteProperty(Element.prototype, 'scrollIntoView')
  vi.clearAllMocks()
  document.body.style.overflow = ''
})

describe('navigation journeys', () => {
  it('remembers the user layout independently of admin navigation, motion and the mobile drawer', async () => {
    auth.isAdmin = false
    auth.user.role = 'user'
    await render('/usage')
    const toRail = 'button[aria-label="admin.workbench.switchRail"]'
    const toBar = 'button[aria-label="admin.workbench.switchBar"]'
    expect(wrapper.get('.tide-bar a[href="/usage"]').classes()).toContain('selected')
    await wrapper.get(toRail).trigger('click')
    expect(wrapper.get('.chart-rail .is-current').attributes('href')).toBe('/usage')
    expect(wrapper.find('a[href^="/admin/"]').exists()).toBe(false)
    expect(wrapper.find('a[href="/custom/control"]').exists()).toBe(false)
    expect(localStorage.getItem('user-navigation')).toBe('rail')
    await wrapper.get('.motion-switch').trigger('click')
    expect(wrapper.find('.chart-rail').exists()).toBe(true)
    wrapper.unmount()

    await render('/keys')
    expect(wrapper.get('.chart-rail .is-current').attributes('href')).toBe('/keys')
    desktop.value = false
    await nextTick()
    expect(wrapper.find(toBar).exists()).toBe(false)
    await wrapper.get('.menu-trigger').trigger('click')
    expect(wrapper.get('aside[role="dialog"]').attributes('aria-modal')).toBe('true')
    desktop.value = true
    await nextTick()
    expect(app.mobileOpen).toBe(false)
    await wrapper.get(toBar).trigger('click')
    expect(localStorage.getItem('user-navigation')).toBe('bar')
    expect(localStorage.getItem('admin-navigation')).toBe('rail')
    expect(wrapper.find('.tide-bar').exists()).toBe(true)
    auth.isAdmin = true
    auth.user.role = 'admin'
    await nextTick()
    expect(wrapper.find('.chart-rail').exists()).toBe(true)
    auth.isAdmin = false
    auth.user.role = 'user'
    await nextTick()
    expect(wrapper.find('.tide-bar').exists()).toBe(true)
  })

  it('places the motion setting before navigation and keeps it when the account or page changes', async () => {
    const router = await render('/dashboard')
    const control = wrapper.get('.bar-actions > [role="switch"]:first-child')
    expect(control.element.nextElementSibling?.getAttribute('aria-label')).toBe('admin.workbench.switchBar')
    expect(control.attributes('aria-label')).toBe('accessPanel.reduceMotion')
    expect(control.attributes('aria-checked')).toBe('false')
    await control.trigger('click')
    expect(localStorage.getItem('anti2077:reduce-motion')).toBe('1')
    expect(wrapper.get('.chart-shell').attributes('data-reduced-motion')).toBe('true')
    expect(localStorage.getItem('admin-navigation')).toBe('rail')
    auth.isAdmin = false
    auth.user.role = 'user'
    await router.push('/usage')
    await flushPromises()
    const userControl = wrapper.get('.bar-actions > [role="switch"]')
    expect(userControl.attributes('aria-checked')).toBe('true')
    await userControl.trigger('click')
    expect(wrapper.get('.chart-shell').attributes('data-reduced-motion')).toBeUndefined()
    expect(localStorage.getItem('anti2077:reduce-motion')).toBe('0')
  })

  it('allows opting out of system reduction and returning to system control', async () => {
    await render('/dashboard')
    const control = wrapper.get('.motion-switch')
    setSystemReduced(true)
    await nextTick()
    expect(control.attributes('aria-checked')).toBe('true')
    expect(control.attributes('aria-disabled')).toBeUndefined()
    expect(control.attributes('aria-label')).toBe('accessPanel.motionSystem')
    await control.trigger('click')
    expect(control.attributes('aria-checked')).toBe('false')
    expect(control.attributes('aria-label')).toBe('accessPanel.reduceMotion')
    expect(wrapper.get('.chart-shell').attributes('data-reduced-motion')).toBeUndefined()
    expect(localStorage.getItem('anti2077:reduce-motion')).toBe('full')
    expect(localStorage.getItem('admin-navigation')).toBe('rail')
    setSystemReduced(false)
    setSystemReduced(true)
    await nextTick()
    expect(control.attributes('aria-checked')).toBe('false')
    await control.trigger('click')
    expect(control.attributes('aria-checked')).toBe('true')
    expect(control.attributes('aria-label')).toBe('accessPanel.motionSystem')
    expect(wrapper.get('.chart-shell').attributes('data-reduced-motion')).toBe('true')
    setSystemReduced(false)
    await nextTick()
    expect(control.attributes('aria-checked')).toBe('false')
  })

  it('tracks the expanded menu and restores the route marker after dismissal', async () => {
    auth.isAdmin = false
    auth.user.role = 'user'
    const disconnect = vi.fn()
    vi.stubGlobal('ResizeObserver', class { observe = vi.fn(); disconnect = disconnect })
    const bounds = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      return new DOMRect(this.closest('.models') ? 420 : 100, 10, 90, 42)
    })
    try {
      await render('/usage')
      const bar = wrapper.get<HTMLElement>('.tide-bar').element
      expect(bar.style.getPropertyValue('--track-x')).toBe('0px')
      await wrapper.get('.models button').trigger('click')
      expect(bar.style.getPropertyValue('--track-x')).toBe('320px')
      await wrapper.get('#tide-models').trigger('keydown', { key: 'Escape' })
      expect(bar.style.getPropertyValue('--track-x')).toBe('0px')
      desktop.value = false
      await nextTick()
      expect(disconnect).toHaveBeenCalled()
    } finally {
      bounds.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it('opens only one disclosure, follows keyboard focus and returns it on Escape', async () => {
    auth.isAdmin = false
    auth.user.role = 'user'
    const router = await render('/usage')
    expect(wrapper.find('aside').exists()).toBe(false)
    expect(wrapper.findAll('.tide-bar > a.entry').map(link => link.attributes('href'))).toEqual(['/dashboard', '/keys', '/usage'])
    const models = wrapper.get('.models button')
    await models.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement?.getAttribute('href')).toBe('/model-plaza?embedded=1')
    await wrapper.get('#tide-models a').trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement?.getAttribute('href')).toBe('/available-channels')
    await wrapper.get('#tide-models').trigger('keydown', { key: 'Escape' })
    expect(document.activeElement).toBe(models.element)
    expect(models.attributes('aria-expanded')).toBe('false')
    await models.trigger('click')
    await wrapper.get('.billing button').trigger('click')
    expect(models.attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('#tide-billing').isVisible()).toBe(true)
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await nextTick()
    expect(wrapper.get('#tide-billing').isVisible()).toBe(false)
    await models.trigger('click')
    await router.push('/incentives')
    await nextTick()
    expect(models.attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('.billing button').classes()).toContain('selected')
    expect(wrapper.get('#tide-billing .is-current').attributes('href')).toBe('/cards')
    expect(wrapper.find('a[href="/farm"]').exists()).toBe(false)
  })

  it('omits empty groups and swaps the desktop bar for a single mobile drawer', async () => {
    auth.isAdmin = false
    auth.user.role = 'user'
    Object.assign(app.cachedPublicSettings, { model_plaza_enabled: false, channel_monitor_enabled: false, available_channels_enabled: false })
    await render('/keys')
    expect(wrapper.find('.models').exists()).toBe(false)
    expect(wrapper.find('a[href^="/model-plaza"]').exists()).toBe(false)
    await wrapper.get('[data-tour="sidebar-my-keys"]').trigger('click')
    expect(onboarding.nextStep).toHaveBeenCalledWith(500)
    desktop.value = false
    await nextTick()
    expect(wrapper.find('.tide-bar').exists()).toBe(false)
    expect(wrapper.get('aside').attributes('inert')).toBeDefined()
    await wrapper.get('.menu-trigger').trigger('click')
    expect(wrapper.findAll('nav a[href="/keys"]')).toHaveLength(1)
  })

  it('keeps a single rewards link selected across the bag and benefits, without farm links', async () => {
    const router = await render('/incentives')
    expect(wrapper.findAll('nav a[href="/cards"].is-current')).toHaveLength(1)
    expect(wrapper.find('nav a[href="/incentives"], nav a[href="/farm"], nav a[href="/admin/farm"]').exists()).toBe(false)
    await router.push('/cards?tab=records')
    await flushPromises()
    expect(wrapper.get('nav .is-current').attributes('href')).toBe('/cards')
    await router.push('/purchase?tab=redeem')
    await flushPromises()
    expect(wrapper.get('nav .is-current').attributes('href')).toBe('/purchase')
  })

  it('shows admin shortcuts and permitted child pages, with a persistent rail option', async () => {
    localStorage.removeItem('admin-navigation')
    await render('/admin/accounts')
    expect(wrapper.get('.tide-bar a[href="/admin/accounts"]').classes()).toContain('selected')
    await wrapper.get('button[aria-label="admin.workbench.operations"]').trigger('click')
    expect(wrapper.get('#tide-models a[href="/admin/channels/pricing"]').isVisible()).toBe(true)
    expect(wrapper.find('a[href="/admin/channels"]').exists()).toBe(false)
    auth.isSimpleMode = true
    await nextTick()
    expect(wrapper.find('a[href="/admin/users"]').exists()).toBe(false)
    expect(wrapper.find('a[href="/admin/channels/pricing"]').exists()).toBe(false)
    await wrapper.get('button[aria-label="admin.workbench.switchRail"]').trigger('click')
    expect(wrapper.find('.chart-rail').exists()).toBe(true)
    expect(localStorage.getItem('admin-navigation')).toBe('rail')
  })

  it('locates the active child after manual group closure and after a rail collapse', async () => {
    app.sidebarScrollTop = 800
    await render('/admin/orders/plans')
    const group = wrapper.get('button[aria-label="nav.orderManagement"]')
    expect(wrapper.get('nav').element.scrollTop).toBe(800)
    expect(scroll.mock.contexts).toContain(wrapper.get('nav .is-current').element)
    expect(wrapper.get('nav .is-current').attributes('aria-current')).toBe('page')
    await group.trigger('click')
    expect(group.attributes('aria-expanded')).toBe('false')
    expect(group.classes()).toContain('is-current')
    await wrapper.get('[aria-label="nav.locatePage"]').trigger('click')
    expect(document.activeElement?.getAttribute('href')).toBe('/admin/orders/plans')
    await wrapper.get('[aria-label="nav.collapse"]').trigger('click')
    expect(group.attributes('aria-expanded')).toBe('false')
    await group.trigger('click')
    expect(app.sidebarCollapsed).toBe(false)
    expect(group.attributes('aria-expanded')).toBe('true')
  })

  it('jumps between admin and personal without navigating away until a link is chosen', async () => {
    const router = await render('/admin/accounts')
    expect(wrapper.get('#sidebar-channel-manage').classes()).toContain('is-current')
    expect(wrapper.get('.rail-logo').attributes('aria-label')).toBe('Test Coast')
    await wrapper.get('[title="nav.jumpPersonal"]').trigger('click')
    expect(document.activeElement?.getAttribute('href')).toBe('/dashboard')
    expect(router.currentRoute.value.path).toBe('/admin/accounts')
    await wrapper.get('[data-tour="sidebar-my-keys"]').trigger('click')
    await flushPromises()
    expect(onboarding.nextStep).toHaveBeenCalledWith(500)
    expect(wrapper.get('[title="nav.jumpPersonal"]').attributes('aria-current')).toBe('location')
    await wrapper.get('[title="nav.jumpAdmin"]').trigger('click')
    expect(document.activeElement?.getAttribute('href')).toBe('/admin/dashboard')
  })

  it('opens the full mobile menu, cycles focus, clears search before Escape and restores focus', async () => {
    desktop.value = false
    app.sidebarCollapsed = true
    document.body.style.overflow = 'auto'
    await render('/keys')
    const toggle = wrapper.get('.menu-trigger')
    expect(wrapper.get('aside').attributes('inert')).toBeDefined()
    await toggle.trigger('click')
    expect(wrapper.get('aside').attributes('inert')).toBeUndefined()
    expect(wrapper.get('aside').attributes('aria-modal')).toBe('true')
    expect(wrapper.get('.chart-page').attributes('inert')).toBeDefined()
    expect(document.body.style.overflow).toBe('hidden')
    expect(document.activeElement).toBe(wrapper.get('[aria-label="common.close"]').element)
    await wrapper.get('.theme-tool').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(wrapper.get('.rail-logo').element)
    await wrapper.get('.rail-logo').trigger('keydown', { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(wrapper.get('.theme-tool').element)
    const search = wrapper.get('input')
    await search.setValue('Tide')
    await search.trigger('keydown', { key: 'Escape' })
    expect(search.element.value).toBe('')
    expect(app.mobileOpen).toBe(true)
    await search.trigger('keydown', { key: 'Escape' })
    expect(document.activeElement).toBe(toggle.element)
    expect(document.body.style.overflow).toBe('auto')
    expect(app.sidebarCollapsed).toBe(true)
    for (const exit of ['.rail-scrim', '[aria-label="common.close"]', 'a[href="/keys"]']) {
      await toggle.trigger('click')
      await wrapper.get(exit).trigger('click')
      expect(app.mobileOpen).toBe(false)
      expect(document.activeElement).toBe(toggle.element)
    }
  })

  it('releases the drawer when the viewport widens or history navigates', async () => {
    desktop.value = false
    const router = await render('/keys')
    await wrapper.get('.menu-trigger').trigger('click')
    await router.push('/usage')
    await nextTick()
    expect(app.mobileOpen).toBe(false)
    await wrapper.get('.menu-trigger').trigger('click')
    desktop.value = true
    await nextTick()
    expect(app.mobileOpen).toBe(false)
    expect(wrapper.get('.chart-page').attributes('inert')).toBeUndefined()
    expect(document.body.style.overflow).toBe('')
  })

  it('finds nested routes from compact mode without activating a result during IME composition', async () => {
    app.sidebarCollapsed = true
    const router = await render('/admin/groups')
    await wrapper.get('[aria-label="nav.findEntry"]').trigger('click')
    const search = wrapper.get('input')
    expect(document.activeElement).toBe(search.element)
    await search.setValue('paymentplans')
    expect(wrapper.findAll('nav a')).toHaveLength(1)
    await search.trigger('keydown', { key: 'Enter', isComposing: true })
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/groups')
    await search.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/orders/plans')
    expect(search.element.value).toBe('')
    expect(wrapper.get('nav .is-current').attributes('href')).toBe('/admin/orders/plans')
  })

  it('only searches permitted entries and respects simple mode, backend mode and billing flags', async () => {
    auth.isAdmin = false
    auth.user.role = 'user'
    app.cachedPublicSettings.subscription_enabled = false
    await render('/custom/tide')
    expect(wrapper.get('h1').text()).toBe('Tide tables')
    expect(wrapper.find('.workspace-jumps').exists()).toBe(false)
    expect(wrapper.find('.bar-subscriptions').exists()).toBe(false)
    expect(wrapper.get('a[href="/purchase"]').text()).toBe('nav.recharge')
    expect(wrapper.find('a[href="/subscriptions"]').exists()).toBe(false)
    await wrapper.get('.search > button').trigger('click')
    const search = wrapper.get('input')
    expect(document.activeElement).toBe(search.element)
    await search.setValue('control')
    expect(wrapper.get('[role="status"]').text()).toBe('nav.noEntry')
    await search.setValue('/custom/')
    expect(wrapper.findAll('#tide-search a').map(link => link.text())).toEqual(['Buoy', 'Tide tables'])
    await search.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement?.getAttribute('href')).toBe('/custom/buoy')
    await wrapper.get('[aria-label="common.clear"]').trigger('click')
    expect(document.activeElement).toBe(search.element)
    app.backendModeEnabled = true
    await nextTick()
    expect(wrapper.findAll('nav a')).toHaveLength(0)
    expect(wrapper.find('button[aria-label="admin.workbench.switchBar"]').exists()).toBe(false)
    auth.isAdmin = true
    auth.isSimpleMode = true
    await nextTick()
    expect(wrapper.find('.workspace-jumps').exists()).toBe(false)
    expect(wrapper.find('a[href="/keys"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/custom/control"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/custom/tide"]').exists()).toBe(false)
  })

  it('keeps available, frozen and total balances distinct and returns focus on account Escape', async () => {
    await render('/dashboard')
    await wrapper.get('.balance-trigger').trigger('click')
    expect(wrapper.get('#balance-detail').isVisible()).toBe(true)
    await wrapper.get('.balance-trigger').trigger('keydown', { key: 'Escape' })
    expect(wrapper.get('#balance-detail').isVisible()).toBe(false)
    await wrapper.get('.account-trigger').trigger('click')
    for (const panel of ['#balance-detail', '#account-panel']) {
      expect(wrapper.findAll(`${panel} dd`).map(row => row.text())).toEqual(['$12.34', '$0.56', '$12.90'])
    }
    await wrapper.get('#account-panel a').trigger('keydown', { key: 'Escape' })
    expect(wrapper.get('.account-trigger').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('#account-panel').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('.account-trigger').element)
  })
})
