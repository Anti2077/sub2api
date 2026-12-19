import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { beforeEach, expect, it, vi } from 'vitest'
import ResetPasswordView from '../ResetPasswordView.vue'

const route = reactive<{ query: Record<string, string | string[]> }>({ query: {} })
const reset = vi.fn()
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout', () => ({ AuthLayout: { name: 'AuthLayout' } }))
vi.mock('@/api/auth', () => ({ resetPassword: (data: unknown) => reset(data) }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

function mountReset() {
  return mount(ResetPasswordView, { global: { stubs: {
    AuthLayout: { template: '<div><slot /><slot name="footer" /></div>' }, Icon: true, RouterLink: true
  } } })
}

beforeEach(() => {
  reset.mockReset()
  route.query = { email: 'sample@example.invalid', token: 'sample' }
})

it('rejects ambiguous reset links and offers a new link', () => {
  route.query.token = ['one', 'two']
  const wrapper = mountReset()
  expect(wrapper.find('form').exists()).toBe(false)
  expect(wrapper.get('[role=alert]').text()).toContain('auth.invalidResetLink')
  expect(wrapper.get('[to="/forgot-password"]').exists()).toBe(true)
  wrapper.unmount()
})

it('shows one login destination and no password form after success', async () => {
  reset.mockResolvedValueOnce({ message: 'ok' })
  const wrapper = mountReset()
  await wrapper.get('#password').setValue('demo-input')
  await wrapper.get('#confirmPassword').setValue('demo-input')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.find('form').exists()).toBe(false)
  expect(wrapper.get('[role=status]').text()).toContain('auth.passwordResetSuccess')
  expect(wrapper.findAll('[to="/login"]')).toHaveLength(1)
  wrapper.unmount()
})

it('drops expired credentials and clears both fields when the link changes', async () => {
  reset.mockRejectedValueOnce({ reason: 'INVALID_RESET_TOKEN' })
  const wrapper = mountReset()
  await wrapper.get('#password').setValue('demo-input')
  await wrapper.get('#confirmPassword').setValue('demo-input')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.find('form').exists()).toBe(false)
  route.query.token = 'another'
  await flushPromises()
  expect((wrapper.get('#password').element as HTMLInputElement).value).toBe('')
  expect((wrapper.get('#confirmPassword').element as HTMLInputElement).value).toBe('')
  wrapper.unmount()
})
