import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import LoginView from '@/views/auth/LoginView.vue'

const { getPublicSettingsMock, policyMock, loginMock, pushMock } = vi.hoisted(() => ({
  getPublicSettingsMock: vi.fn(),
  policyMock: vi.fn(),
  loginMock: vi.fn(),
  pushMock: vi.fn()
}))

const publicSettings = {
  registration_enabled: true,
  turnstile_enabled: false,
  turnstile_site_key: '',
  tencent_captcha_enabled: false,
  tencent_captcha_app_id: '',
  aliyun_captcha_enabled: false,
  aliyun_captcha_scene_id: '',
  aliyun_captcha_prefix: '',
  linuxdo_oauth_enabled: false,
  dingtalk_oauth_enabled: false,
  wechat_oauth_enabled: false,
  backend_mode_enabled: false,
  oidc_oauth_enabled: false,
  oidc_oauth_provider_name: 'OIDC',
  github_oauth_enabled: false,
  google_oauth_enabled: false,
  password_reset_enabled: false,
  passkey_enabled: false,
  login_agreement_enabled: false,
  login_agreement_documents: []
}

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: pushMock,
    currentRoute: { value: { query: {} } }
  })
}))

vi.mock('vue-i18n', () => ({
  createI18n: () => ({
    global: {
      t: (key: string) => key
    }
  }),
  useI18n: () => ({
    t: (key: string) => key
  })
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({
    login: loginMock,
    loginWithPasskey: vi.fn(),
    login2FA: vi.fn()
  }),
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: vi.fn()
  })
}))

vi.mock('@/api/auth', () => ({
  buildOAuthLoginStartURL: vi.fn(),
  getPublicSettings: (...args: unknown[]) => getPublicSettingsMock(...args),
  getLoginTurnstileRequired: policyMock,
  isTotp2FARequired: vi.fn(() => false),
  isWeChatWebOAuthEnabled: vi.fn(() => false),
  startOAuthLogin: vi.fn()
}))

function mountLogin() {
  return mount(LoginView, {
    global: {
      stubs: {
        AuthLayout: { template: '<div><slot /><slot name="footer" /></div>' },
        DingTalkOAuthSection: true,
        EmailOAuthButtons: true,
        Icon: true,
        LinuxDoOAuthSection: true,
        LoginAgreementPrompt: true,
        OidcOAuthSection: true,
        RouterLink: { template: '<a><slot /></a>' },
        TotpLoginModal: true,
        TurnstileWidget: { template: '<div data-test="challenge" />', methods: { reset: vi.fn() } },
        WechatOAuthSection: true,
        transition: false
      }
    }
  })
}

describe('LoginView registration entry', () => {
  beforeEach(() => {
    getPublicSettingsMock.mockReset()
    loginMock.mockReset()
    policyMock.mockReset()
    pushMock.mockReset()
    getPublicSettingsMock.mockResolvedValue(publicSettings)
  })

  const protectedSettings = { ...publicSettings, turnstile_enabled: true, turnstile_site_key: 'demo' }

  it('omits the widget and accepts a tokenless submission only after an exemption', async () => {
    getPublicSettingsMock.mockResolvedValueOnce(protectedSettings)
    let resolvePolicy!: (value: boolean) => void
    policyMock.mockReturnValueOnce(new Promise<boolean>((resolve) => { resolvePolicy = resolve }))
    const wrapper = mountLogin()
    await flushPromises()
    expect(wrapper.find('[data-test=challenge]').exists()).toBe(false)
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeDefined()
    resolvePolicy(false)
    await flushPromises()
    expect(wrapper.find('[data-test=challenge]').exists()).toBe(false)
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeUndefined()
    await wrapper.get('#email').setValue('demo@example.org')
    await wrapper.get('#password').setValue('longer-example')
    loginMock.mockRejectedValueOnce({ reason: 'TURNSTILE_VERIFICATION_FAILED' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(loginMock).toHaveBeenCalledWith(expect.objectContaining({ turnstile_token: undefined }))
    expect(wrapper.find('[data-test=challenge]').exists()).toBe(true)
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it.each(['required', 'offline'])('keeps verification when policy is %s', async (state) => {
    getPublicSettingsMock.mockResolvedValueOnce(protectedSettings)
    if (state === 'required') policyMock.mockResolvedValueOnce(true)
    else policyMock.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountLogin()
    await flushPromises()
    expect(wrapper.find('[data-test=challenge]').exists()).toBe(true)
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeDefined()
    await wrapper.get('#email').setValue('demo@example.org')
    await wrapper.get('#password').setValue('longer-example')
    await wrapper.get('form').trigger('submit')
    expect(loginMock).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps sign-in closed until verification settings can be loaded again', async () => {
    getPublicSettingsMock.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountLogin()
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toContain('accessPanel.unavailable')
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeDefined()
    await wrapper.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(getPublicSettingsMock).toHaveBeenCalledTimes(2)
    expect(wrapper.get('button[type=submit]').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('links a persistent error to the invalid input and keeps the other field intact', async () => {
    const wrapper = mountLogin()
    await flushPromises()
    const email = wrapper.get('#email')
    const password = wrapper.get('#password')
    await email.setValue('user@example.com')
    await password.setValue('short')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(password.attributes('aria-invalid')).toBe('true')
    expect(wrapper.get(`#${password.attributes('aria-describedby')}`).text()).toBe('auth.passwordMinLength')
    await password.setValue('longer-example')
    expect(password.attributes('aria-invalid')).toBe('false')
    expect(password.attributes('aria-describedby')).toBeUndefined()
    expect((email.element as HTMLInputElement).value).toBe('user@example.com')
    wrapper.unmount()
  })

  it('shows the registration entry when registration is enabled', async () => {
    const wrapper = mountLogin()
    await flushPromises()

    expect(policyMock).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('auth.signUp')
  })

  it('hides the registration entry when registration is disabled', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      registration_enabled: false
    })

    const wrapper = mountLogin()
    await flushPromises()

    expect(wrapper.text()).not.toContain('auth.signUp')
  })
})
