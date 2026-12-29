import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { apiClient } from '@/api/client'
import VideoOrders from '../VideoOrders.vue'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn() } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({
  t: (k: string, p?: { price: string }) => k + (p?.price || ''), locale: { value: 'zh-CN' }
}) }))
const get = vi.mocked(apiClient.get)
const order = { id: 'vid_demo', account: 'Mock video', username: 'demo', model: 'demo-video',
  seconds: 5, resolution: '720p', amount: '10.00000000', status: 'unknown',
  created_at: '2026-12-29T01:02:03Z', updated_at: '2026-12-29T01:02:03Z' }
function response(status: string, next = '') {
  return { data: { items: [{ ...order, status }], next } }
}
let wrapper: VueWrapper
async function open() {
  wrapper = mount(VideoOrders, { attachTo: document.body, global: { stubs: { teleport: true } } })
  await flushPromises()
}
afterEach(() => { wrapper.unmount(); get.mockReset(); document.body.innerHTML = '' })
describe('admin video orders', () => {
  it('shows holds and exact amounts, filters by status and reference, pages both ways', async () => {
    get.mockResolvedValueOnce(response('unknown'))
    await open()
    expect(wrapper.text()).toContain('video.holdNotice')
    expect(wrapper.text()).toContain('video.held10')
    expect(wrapper.text()).toContain('09:02:03')
    await wrapper.get('input').setValue(' demo ')
    expect(wrapper.text()).toContain('video.searchHint')
    wrapper.get('select').element.focus()
    get.mockResolvedValueOnce(response('failed', 'vid_demo'))
    await wrapper.get('select').setValue('failed')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('select').element)
    expect(get).toHaveBeenLastCalledWith('/admin/video-orders', expect.objectContaining({ params: { q: 'demo', status: 'failed', before: '' } }))
    expect(wrapper.text()).toContain('video.returned10')
    get.mockResolvedValueOnce(response('failed'))
    await wrapper.findAll('button').find(b => b.text() === 'video.next')!.trigger('click')
    await flushPromises()
    expect(get.mock.calls[2][1]?.params.before).toBe('vid_demo')
    get.mockResolvedValueOnce(response('failed', 'vid_demo'))
    await wrapper.findAll('button').find(b => b.text() === 'video.previous')!.trigger('click')
    await flushPromises()
    expect(get.mock.calls[3][1]?.params.before).toBe('')
  })
  it('keeps keyboard focus across repeated status changes, paging and searches', async () => {
    get.mockImplementation(async (_url, config) => {
      const { before, status } = config!.params
      return response(status || 'unknown', before ? '' : 'vid_demo') as Awaited<ReturnType<typeof get>>
    })
    await open()
    const filter = wrapper.get('select')
    const input = wrapper.get('input')
    async function choose(status: string) {
      // A native arrow selection fires change. Do not refocus between changes.
      await filter.setValue(status)
      await flushPromises()
      expect(get.mock.calls.at(-1)?.[1]?.params).toMatchObject({ status, before: '' })
      expect(document.activeElement).toBe(filter.element)
    }
    async function page(direction: 'next' | 'previous') {
      const button = wrapper.findAll('button').find(b => b.text() === 'video.' + direction)!
      button.element.focus()
      await button.trigger('click')
      await flushPromises()
      expect(get.mock.calls.at(-1)?.[1]?.params.before).toBe(direction === 'next' ? 'vid_demo' : '')
      expect(document.activeElement).toBe(input.element)
    }
    filter.element.focus()
    await choose('unknown')
    await choose('submitting')
    await page('next')
    filter.element.focus()
    await choose('queued')
    await choose('in_progress')
    await page('next')
    await page('previous')
    await page('next')
    await input.setValue('  demo  ')
    const submit = wrapper.get<HTMLButtonElement>('button[type="submit"]')
    submit.element.focus()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(document.activeElement).toBe(submit.element)
    expect(get.mock.calls.at(-1)?.[1]?.params).toEqual({ q: 'demo', status: 'in_progress', before: '' })
  })
  it('ignores stale results, handles failures and cancels requests when closed', async () => {
    let resolve!: () => void
    get.mockImplementationOnce(() => new Promise(done => { resolve = () => done(response("unknown") as Awaited<ReturnType<typeof get>>) }))
    await open()
    get.mockResolvedValueOnce(response('completed'))
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    resolve()
    await flushPromises()
    expect(wrapper.text()).toContain('video.charged10')
    expect(wrapper.text()).not.toContain('video.holdNotice')
    get.mockRejectedValueOnce(new Error('internal message'))
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('video.orderError')
    expect(wrapper.text()).not.toContain('internal message')
    get.mockImplementationOnce(() => new Promise(() => {}))
    await wrapper.get('form').trigger('submit')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
    expect(get.mock.calls[3][1]?.signal?.aborted).toBe(true)
  })
})
