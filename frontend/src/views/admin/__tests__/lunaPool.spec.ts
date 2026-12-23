import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import LunaPool from '../LunaPool.vue'
import LedgerCharts from '../LedgerCharts.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn(), post: vi.fn() } }))
const global = { plugins: [createI18n({ legacy: false, locale: 'zh' })] }
const get = vi.mocked(apiClient.get)
const post = vi.mocked(apiClient.post)
const list = { data: [{ name: 'Luna', account_count: 80 }, { name: 'Review', account_count: 35 }] }
async function openPool() {
  const app = mount(LunaPool, { global })
  if (!app.find('input').exists()) await app.get('button').trigger('click')
  await flushPromises()
  return app
}
async function check(app: VueWrapper, index: number) {
  await app.findAll('input[type=checkbox]')[index].setValue(true)
  await flushPromises()
}
beforeEach(() => {
  vi.resetAllMocks()
  get.mockResolvedValue(list)
  post.mockResolvedValue({ data: { total: 80, samples: [] } })
})
afterEach(() => {
  localStorage.removeItem('auth_user')
  localStorage.removeItem('ledger.luna.tags.42')
})
it('uses the server account union, not tag counts, samples or per-model usage', async () => {
  const app = await openPool()
  expect(get).toHaveBeenCalledWith('/admin/accounts/tags')
  expect(post).not.toHaveBeenCalled()
  await check(app, 0)
  expect(app.text()).toContain('80 个号 · ¥56.00')
  post.mockResolvedValueOnce({ data: { total: 100 } })
  await check(app, 1)
  expect(post).toHaveBeenLastCalledWith('/admin/accounts/folders/preview', {
    parent_id: null, rules: { tags: ['Luna','Review'], tag_match: 'any' }
  })
  expect(app.text()).toContain('100 个号 · ¥70.00')
  post.mockResolvedValueOnce({ data: { total: 15 } })
  await app.get('select').setValue('all')
  await flushPromises()
  expect(post.mock.calls[2][1]).toMatchObject({ rules: { tag_match: 'all' } })
  expect(app.text()).toContain('15 个号 · ¥10.50')
  await app.get('[inputmode=decimal]').setValue('0.29')
  expect(app.text()).toContain('¥4.35')
  expect(post).toHaveBeenCalledTimes(3)
  expect(app.text()).toContain('不计入月利润')
})
it('does not match tags by substring or drop a hidden selection', async () => {
  const app = await openPool()
  await check(app, 0)
  await app.get('[type=search]').setValue('rev')
  expect(app.findAll('input[type=checkbox]')).toHaveLength(2)
  expect(post).toHaveBeenCalledTimes(1)
  await app.get('input[type=checkbox]').setValue(false)
  expect(app.text()).not.toContain('¥56.00')
})
it('separates a failed match from a genuine zero', async () => {
  const app = await openPool()
  post.mockRejectedValueOnce({ status: 403 })
  await check(app, 0)
  expect(app.get('[role=alert]').text()).toContain('匹配失败')
  expect(app.text()).not.toContain('¥0.00')
  post.mockResolvedValueOnce({ data: { total: 0 } })
  await app.get('[role=alert] button').trigger('click')
  await flushPromises()
  expect(app.text()).toContain('0 个号 · ¥0.00')
})
it('ignores a late total from the previous selection', async () => {
  let resolve!: (response: { data: { total: number } }) => void
  post.mockImplementationOnce(() => new Promise(done => { resolve = done }))
  const app = await openPool()
  await check(app, 0)
  await check(app, 1)
  resolve({ data: { total: 999 } })
  await flushPromises()
  expect(app.text()).toContain('80 个号')
  expect(app.text()).not.toContain('999')
})
it('preserves the saved rule per admin but recounts instead of storing totals', async () => {
  localStorage.setItem('auth_user', '{"id":42}')
  const app = await openPool()
  await check(app, 0)
  await app.get('button.btn-primary').trigger('click')
  expect(JSON.parse(localStorage.getItem('ledger.luna.tags.42')!)).toEqual({tags:['Luna'],match:'any',price:'0.70'})
  app.unmount()
  post.mockResolvedValueOnce({ data: { total: 97 } })
  const again = mount(LunaPool, { global })
  await flushPromises()
  expect(again.text()).toContain('¥67.90')
  await again.get('button').trigger('click')
  await again.findAll('button').find(button => button.text() === '清除设置')!.trigger('click')
  expect(localStorage.getItem('ledger.luna.tags.42')).toBeNull()
})
it('does not broaden a rule after a selected tag disappears', async () => {
  localStorage.setItem('auth_user', '{"id":42}')
  localStorage.setItem('ledger.luna.tags.42', '{"tags":["Luna","gone"],"match":"all","price":"0.70"}')
  const app = await openPool()
  expect(app.text()).toContain('标签已失效')
  expect(post).not.toHaveBeenCalled()
})
it.each(['', '0', '0.001', '-1', '1e3'])('rejects invalid unit cost: %s', async price => {
  const app = await openPool()
  await check(app, 0)
  await app.get('[inputmode=decimal]').setValue(price)
  expect(app.text()).toContain('输入正数')
  expect(app.text()).not.toContain('¥56.00')
})
it('switches from upstream share to request coverage and preserves missing states', async () => {
  const cards = [100, 200, 180, 60, 20].map(numeric => ({ label: String(numeric), amount: '¥' + numeric, numeric }))
  const app = mount(LedgerCharts, { global, props: { cards, costs: { known_requests:'39',unknown_requests:'1' } } })
  expect(app.text()).toContain('75%')
  await app.findAll('button')[1].trigger('click')
  expect(app.text()).toContain('97.5%')
  await app.setProps({ costs: undefined })
  expect(app.text()).toContain('待核')
  await app.setProps({ costs: {known_requests:'0', unknown_requests:'0'} })
  expect(app.text()).toContain('暂无')
  await app.findAll('button')[0].trigger('click')
  await app.setProps({ cards: cards.map(card => ({...card, numeric: null, amount: '待核'})) })
  expect(app.find('.ledger-bar').exists()).toBe(false)
  expect(app.text()).not.toContain('NaN')
})
