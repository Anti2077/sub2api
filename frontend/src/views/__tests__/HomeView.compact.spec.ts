import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'

import HomeView from '../HomeView.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.attributes('data-testid') === 'compact-account-link')
    ?.props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders the full Anti2077 vector once in the hero, without a duplicate masthead logo', () => {
    const wrapper = mountHome({ site_name: 'Anti2077 API', site_logo: '/logo.svg' })
    expect(wrapper.findAll('h1 .tide-wordmark.inverse img')).toHaveLength(1)
    expect(wrapper.get('h1 img').attributes('alt')).toBe('Anti2077 API')
    expect(wrapper.get('h1').text()).toBe('')
    expect(wrapper.find('header .tide-wordmark, header img').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    { path: '/login', reduced: false, allowed: true },
    { path: '/register', reduced: false, allowed: true },
    { path: '/register', reduced: true, allowed: true },
    { path: '/login', reduced: false, allowed: false },
  ])('reveals $path from its button only on accepted navigation (reduced=$reduced, allowed=$allowed)', async ({ path, reduced, allowed }) => {
    appStore.cachedPublicSettings = { site_name: 'Anti2077 API', registration_enabled: true }
    const original = Element.prototype.animate
    let finish!: () => void
    const finished = new Promise<void>(resolve => { finish = resolve })
    const animate = vi.fn(() => ({ finished }))
    Element.prototype.animate = animate as unknown as typeof original
    vi.mocked(window.matchMedia).mockImplementation(query => ({ matches: !reduced && query.includes('no-preference') }) as MediaQueryList)
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/home', component: HomeView },
      ...['/register', '/login'].map(url => ({ path: url, component: { template: '<main class="access-page" />' } })),
    ] })
    await router.push('/home')
    router.beforeEach(() => allowed)
    const wrapper = mount(RouterView, { attachTo: document.body, global: {
      plugins: [router], stubs: { LocaleSwitcher: true, Icon: true, OrbitalScene: true },
    } })
    try {
      const entry = wrapper.get(`main a[href="${path}"]`)
      vi.spyOn(entry.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(75, 150, 130, 48))
      await entry.trigger('click')
      await flushPromises()
      expect(router.currentRoute.value.path).toBe(allowed ? path : '/home')
      expect(animate).toHaveBeenCalledTimes(allowed && !reduced ? 1 : 0)
      if (allowed && !reduced) {
        expect(document.querySelector('.landing[aria-hidden="true"]')).not.toBeNull()
        expect(JSON.stringify(animate.mock.calls)).toContain('inset(150px -205px -198px 75px round 24px)')
      }
      finish()
      await flushPromises()
      expect(document.querySelector('.entry-reveal, .landing[aria-hidden="true"]')).toBeNull()
    } finally {
      finish()
      wrapper.unmount()
      Element.prototype.animate = original
      vi.restoreAllMocks()
    }
  })

  it('only offers public registration when the site permits it', () => {
    const hasRegistration = (settings: Record<string, unknown>) => {
      const wrapper = mountHome({ registration_enabled: true, ...settings })
      const visible = wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/register')
      wrapper.unmount()
      return visible
    }
    expect(hasRegistration({})).toBe(true)
    expect(hasRegistration({ backend_mode_enabled: true })).toBe(false)
    expect(hasRegistration({ registration_enabled: false })).toBe(false)
    expect(hasRegistration({ compact_home_enabled: true })).toBe(false)
    authStore.isAuthenticated = true
    expect(hasRegistration({})).toBe(false)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="default-home"] h1').text()).toBe('Test site')
    expect(wrapper.find('main nav, main code, .terminal-container').exists()).toBe(false)
    expect(wrapper.get('main').text()).toContain('Test subtitle')
    expect(wrapper.get('main').findAll('section')).toHaveLength(1)
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links compact home visitors to the Wiki', () => {
    const wrapper = mountHome({ compact_home_enabled: true })
    const wikiLink = wrapper
      .findAllComponents(RouterLinkStub)
      .find((link) => link.props('to') === '/wiki')

    expect(wikiLink?.exists()).toBe(true)
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it.each([true, false])('keeps discovery links only in the header with registration %s', (enabled) => {
    const wrapper = mountHome({
      registration_enabled: enabled,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    for (const path of ['/wiki', '/model-plaza', '/key-usage']) {
      const links = wrapper.findAllComponents(RouterLinkStub).filter(link => link.props('to') === path)
      expect(links).toHaveLength(1)
      expect(links[0].element.closest('header')).not.toBeNull()
    }
    expect(wrapper.find('.directory').exists()).toBe(false)
    expect(wrapper.get('main').text()).not.toContain('home.tags.')
    wrapper.unmount()
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })
})
