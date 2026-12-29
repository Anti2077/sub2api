import { DOMWrapper, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/types'
import AccountTestModal from '../AccountTestModal.vue'

// Exercise the real Select, BaseDialog, TextArea and account API adapter.
const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { get }, buildApiUrl: (url: string) => url }))
vi.mock('@/api/admin', async () => ({
  adminAPI: { accounts: (await import('@/api/admin/accounts')).default }
}))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const post = vi.fn()
const directory = vi.fn()
const describeModel = vi.fn()
const account = (id = 1, platform = 'openai') => ({
  id, name: 'Fixture ' + id, platform, type: 'apikey', status: 'active'
}) as Account
const models = (...ids: string[]) => ({ data: ids.map(id => ({ id })) })
const target = (id: string, kind = 'text', resolved = id) => ({
  data: {
    model_id: id, resolved_model_id: resolved, test_kind: kind,
    supports_compact: kind === 'text', fixed_model: kind === 'typesafe'
  }
})
function deferred() {
  let resolve!: (value: unknown) => void
  let reject!: (error: Error) => void
  const promise = new Promise((ok, fail) => { resolve = ok; reject = fail })
  return { promise, resolve, reject }
}

let wrapper: VueWrapper
const all = (selector: string) => Array.from(document.querySelectorAll<HTMLElement>(selector))
const trigger = (i = 0) => all('.select-trigger')[i] as HTMLButtonElement
const start = () => document.querySelector<HTMLButtonElement>('.modal-footer button:last-child')!
const textarea = () => document.querySelector('textarea')
const text = () => document.body.textContent!
const input = () => document.querySelector<HTMLInputElement>('.select-search-input')!
const options = () => all('[role="option"]')
const settle = () => flushPromises()
async function open(platform = 'openai', overrides: Partial<Account> = {}) {
  wrapper = mount(AccountTestModal, {
    attachTo: document.body,
    props: { show: false, account: { ...account(1, platform), ...overrides } }
  })
  await wrapper.setProps({ show: true })
  await settle()
}
async function switchAccount(id: number, reopen: boolean) {
  if (reopen) {
    await wrapper.setProps({ show: false })
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
  }
  await wrapper.setProps({ show: true, account: account(id) })
  await settle()
}
async function search(query: string, i = 0) {
  trigger(i).click()
  await settle()
  await new DOMWrapper(input()).setValue(query)
}
async function closed() {
  await vi.waitFor(() => expect(document.querySelector('[role="listbox"]')).toBeNull())
}
async function enter(query: string, i = 0) {
  await search(query, i)
  await new DOMWrapper(input()).trigger('keydown', { key: 'Enter' })
  await closed()
}
async function choose(i: number, j: number) {
  trigger(i).click()
  await settle()
  options()[j].click()
  await closed()
}
function blocked() {
  expect(start().disabled).toBe(true)
  start().click()
  expect(post).not.toHaveBeenCalled()
}
async function submit() {
  expect(start().disabled).toBe(false)
  start().click()
  await settle()
  expect(post).toHaveBeenCalledTimes(1)
  return JSON.parse(post.mock.calls[0][1].body)
}

beforeEach(() => {
  post.mockReset().mockImplementation(async () =>
    new Response('data: {"type":"test_complete","success":true}\n'))
  vi.stubGlobal('fetch', post)
  directory.mockReset().mockResolvedValue(models())
  describeModel.mockReset().mockImplementation((id: string) => Promise.resolve(target(id)))
  get.mockReset().mockImplementation((url: string, config) => {
    if (url.endsWith('/models')) return directory(url)
    if (url.endsWith('/test-model')) return describeModel(config.params.model_id, url)
    throw new Error('Unexpected URL ' + url)
  })
})
afterEach(() => {
  wrapper?.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

describe('confirmed test model', () => {
  it('Enter accepts the unique directory match, not its substring', async () => {
    directory.mockResolvedValue(models('old', 'group-2-full'))
    await open()
    await enter('group-2')
    expect((await submit()).model_id).toBe('group-2-full')
  })

  it('allows explicit manual selection alongside a directory match', async () => {
    directory.mockResolvedValue(models('group-2-full'))
    await open()
    await search('group-2')
    expect(options()[0].textContent).toContain('group-2-full')
    options()[1].click()
    await closed()
    expect((await submit()).model_id).toBe('group-2')
  })

  it('blocks the old image while editing, restores it on clear or dismissal', async () => {
    directory.mockResolvedValue(models('gpt-image-2'))
    describeModel.mockResolvedValue(target('gpt-image-2', 'image'))
    await open()
    await search('new')
    blocked()
    await new DOMWrapper(input()).setValue('')
    expect(start().disabled).toBe(false)
    await new DOMWrapper(input()).setValue('new')
    blocked()
    document.body.click()
    await closed()
    expect(start().disabled).toBe(false)
    expect(trigger().textContent).toContain('gpt-image-2')
    expect(describeModel).toHaveBeenCalledTimes(1)
  })

  it('discards an unfinished draft on close and reopen', async () => {
    directory.mockResolvedValue(models('first'))
    await open()
    await search('draft')
    blocked()
    await switchAccount(1, true)
    await closed()
    expect(trigger().textContent).toContain('first')
    expect(start().disabled).toBe(false)
    expect(describeModel).toHaveBeenCalledTimes(2)
  })

  it.each([
    ['mapped alias', 'paint', 'image', 'gpt-image-2.5-flare'],
    ['manual wildcard match', 'paint-manual', 'image', 'gpt-image-2'],
    ['image name mapped to text', 'gpt-image-2', 'text', 'text-target'],
    ['plain passthrough', 'paint', 'text', 'paint'],
    ['filtered passthrough', 'paint', 'text', 'paint'],
    ['passthrough image', 'gpt-image-2', 'image', 'gpt-image-2']
  ])('uses the server decision for %s and posts the public ID', async (scenario, id, kind, resolved) => {
    const manual = scenario === 'manual wildcard match'
    directory.mockResolvedValue(manual ? models() : models(id))
    describeModel.mockResolvedValue(target(id, kind, resolved))
    await open('openai', {
      extra: {
        openai_passthrough: scenario.includes('passthrough'),
        openai_passthrough_model_filter: scenario === 'filtered passthrough'
      },
      credentials: { model_mapping: { paint: 'gpt-image-2', 'gpt-image-2': 'text-target' } }
    })
    if (manual) await enter('  ' + id + '  ')
    expect(get).toHaveBeenCalledWith('/admin/accounts/1/test-model', { params: { model_id: id } })
    expect(!!textarea()).toBe(kind === 'image')
    expect(text()).toContain(resolved)
    expect(text()).toContain(kind === 'image' ? 'admin.accounts.imageTestMode' : 'admin.accounts.testPrompt')
    if (textarea()) await new DOMWrapper(textarea()!).setValue(' draw ')
    expect(await submit()).toEqual({ model_id: id, mode: 'default', prompt: kind === 'image' ? 'draw' : '' })
  })

  it('blocks Compact for resolved images until switching back to regular mode', async () => {
    describeModel.mockResolvedValue(target('paint', 'image', 'gpt-image-2'))
    await open()
    await choose(1, 1)
    await enter('paint')
    blocked()
    expect(text()).toContain('admin.accounts.compactImageConflict')
    expect(text()).not.toContain('admin.accounts.imageTestHint')
    expect(textarea()).toBeNull()
    await choose(1, 0)
    expect(textarea()).not.toBeNull()
    expect((await submit()).mode).toBe('default')
  })

  it.each(['jev-latest', 'decision-model-preview'])('shows the TypeSafe fixed probe for %s', async resolved => {
    describeModel.mockResolvedValue(target('jev-latest', 'typesafe', resolved))
    await open('typesafe')
    expect(trigger()).toBeUndefined()
    expect(directory).not.toHaveBeenCalled()
    expect(text()).toContain('admin.accounts.fixedTestModel')
    expect(text()).toContain('jev-latest')
    expect(text()).toContain(resolved)
    expect(await submit()).toEqual({ model_id: 'jev-latest', prompt: '' })
  })
})

describe('test target lifetime', () => {
  it.each(['openai', 'typesafe'])('blocks pending and rejected %s resolution and retries', async platform => {
    directory.mockResolvedValue(models('paint'))
    const pending = deferred()
    describeModel.mockReturnValueOnce(pending.promise)
    await open(platform)
    blocked()
    expect(text()).toContain('admin.accounts.resolvingTestModel')
    pending.reject(new Error('simulated failure'))
    await settle()
    blocked()
    expect(text()).toContain('admin.accounts.testModelUnavailable')
    const fixed = platform === 'typesafe'
    describeModel.mockResolvedValue(fixed ? target('jev-latest', 'typesafe') : target('paint', 'image'))
    document.querySelector<HTMLButtonElement>('[data-testid="retry-test-model"]')!.click()
    await settle()
    expect((await submit()).model_id).toBe(fixed ? 'jev-latest' : 'paint')
  })

  it.each([target('other'), target('paint', 'image', ''), target('paint', 'typesafe'),
    { data: null }])('rejects a malformed or mismatched description %j', async response => {
    directory.mockResolvedValue(models('paint'))
    describeModel.mockResolvedValue(response)
    await open()
    blocked()
    expect(text()).toContain('admin.accounts.testModelUnavailable')
  })

  it.each([true, false])('discards stale success and finally during directory reload, reopen=%s', async reopen => {
    const a = deferred()
    const b = deferred()
    directory.mockReturnValueOnce(a.promise).mockReturnValueOnce(b.promise)
    await open()
    await switchAccount(2, reopen)
    a.resolve(models('stale'))
    await settle()
    expect(directory).toHaveBeenCalledWith('/admin/accounts/2/models')
    expect(trigger().disabled).toBe(true)
    expect(describeModel).not.toHaveBeenCalled()
    blocked()
    b.resolve(models('current'))
    await settle()
    expect((await submit()).model_id).toBe('current')
  })

  it.each([true, false])('protects a manual choice from old directory completion, fail=%s', async fail => {
    const a = deferred()
    directory.mockReturnValueOnce(a.promise)
    await open()
    await switchAccount(2, true)
    await enter('manual-B')
    if (fail) a.reject(new Error('stale'))
    else a.resolve(models('stale'))
    await settle()
    expect(trigger().textContent).toContain('manual-B')
    expect((await submit()).model_id).toBe('manual-B')
    expect(post.mock.calls[0][0]).toBe('/admin/accounts/2/test')
  })

  it.each([true, false])('ignores old description and finally with identical public IDs, reopen=%s', async reopen => {
    const a = deferred()
    const b = deferred()
    directory.mockResolvedValue(models('paint'))
    describeModel.mockReturnValueOnce(a.promise).mockReturnValueOnce(b.promise)
    await open()
    await switchAccount(reopen ? 1 : 2, reopen)
    expect(describeModel).toHaveBeenCalledTimes(2)
    a.resolve(target('paint', 'image', 'stale'))
    await settle()
    blocked()
    expect(text()).toContain('admin.accounts.resolvingTestModel')
    expect(text()).not.toContain('stale')
    b.resolve(target('paint', 'text', 'current'))
    await settle()
    expect(text()).toContain('current')
    expect((await submit()).model_id).toBe('paint')
  })

  it.each([true, false])('discards stale description after switching model, fail=%s', async fail => {
    const a = deferred()
    directory.mockResolvedValue(models('first', 'second'))
    describeModel.mockReturnValueOnce(a.promise).mockResolvedValue(target('second', 'image', 'image-B'))
    await open()
    await choose(0, 1)
    expect(describeModel).toHaveBeenCalledTimes(2)
    if (fail) a.reject(new Error('stale'))
    else a.resolve(target('first'))
    await settle()
    expect(text()).not.toContain('admin.accounts.testModelUnavailable')
    expect(text()).toContain('image-B')
    expect(textarea()).not.toBeNull()
    expect((await submit()).model_id).toBe('second')
  })

  it('discards late rejection across accounts, even with the same ID selected', async () => {
    const a = deferred()
    directory.mockResolvedValue(models('same'))
    describeModel.mockReturnValueOnce(a.promise)
    await open()
    await switchAccount(2, false)
    expect(describeModel).toHaveBeenCalledTimes(2)
    a.reject(new Error('stale'))
    await settle()
    expect(text()).not.toContain('admin.accounts.testModelUnavailable')
    expect((await submit()).model_id).toBe('same')
    expect(post.mock.calls[0][0]).toBe('/admin/accounts/2/test')
  })
})

describe('other account protocols', () => {
  const modes = ['text', 'image', 'video', 'search', 'tts', 'stt', 'realtime']
  it.each(modes)('keeps Grok %s', async mode => {
    await open('grok')
    await choose(0, modes.indexOf(mode))
    const id = ['grok-test', 'grok-imagine-image', 'grok-imagine-video'][modes.indexOf(mode)] || ''
    expect(!!trigger(1)).toBe(!!id)
    expect(!!textarea()).toBe(['image', 'video', 'search', 'tts'].includes(mode))
    if (id) await enter(id, 1)
    expect(await submit()).toMatchObject({ mode, model_id: id })
    expect(describeModel).not.toHaveBeenCalled()
  })

  it.each(['anthropic', 'gemini', 'antigravity', 'deepseek'])('keeps manual input for %s', async platform => {
    const image = platform === 'gemini' || platform === 'antigravity'
    const id = image ? 'gemini-2.5-flash-image' : 'custom'
    await open(platform)
    await enter(id)
    expect(!!textarea()).toBe(image)
    expect((await submit()).model_id).toBe(id)
    expect(describeModel).not.toHaveBeenCalled()
  })
})

describe('confirmed model edge cases', () => {
  it('loads an already open dialog and keeps the previous ID on IME cancellation', async () => {
    directory.mockResolvedValue(models('gpt-image-2'))
    describeModel.mockResolvedValue(target('gpt-image-2', 'image'))
    wrapper = mount(AccountTestModal, { attachTo: document.body, props: { show: true, account: account() } })
    await settle()
    expect(start().disabled).toBe(false)
    await search('')
    const editor = new DOMWrapper(input())
    await editor.trigger('compositionstart')
    blocked()
    input().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, isComposing: true }))
    expect(input()).toBeTruthy()
    await editor.trigger('compositionend')
    await editor.setValue('   ')
    await editor.trigger('keydown', { key: 'Enter' })
    blocked()
    await editor.trigger('keydown', { key: 'Escape' })
    await closed()
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(document.activeElement).toBe(trigger())
    expect((await submit()).model_id).toBe('gpt-image-2')
  })

  it('accepts a manual ID after a directory error', async () => {
    directory.mockRejectedValue(new Error('unavailable'))
    await open()
    blocked()
    expect(text()).toContain('admin.accounts.testDirectoryFailed')
    expect(text()).not.toContain('admin.accounts.emptyTestModelsHint')
    await enter('new-name')
    expect((await submit()).model_id).toBe('new-name')
  })

  it('permits Compact only after the new target resolves to text', async () => {
    directory.mockResolvedValue(models('paint', 'gpt-image-2'))
    const current = deferred()
    describeModel.mockResolvedValueOnce(target('paint', 'image')).mockReturnValueOnce(current.promise)
    await open()
    expect(textarea()).not.toBeNull()
    await choose(1, 1)
    blocked()
    expect(textarea()).toBeNull()
    await choose(0, 1)
    blocked()
    current.resolve(target('gpt-image-2', 'text', 'actual-text'))
    await settle()
    expect(text()).not.toContain('admin.accounts.compactImageConflict')
    expect(text()).toContain('admin.accounts.openai.testModeCompact')
    expect(await submit()).toEqual({ model_id: 'gpt-image-2', prompt: '', mode: 'compact' })
  })

  it('rejects a different fixed model even when it has the expected kind', async () => {
    describeModel.mockResolvedValue(target('other', 'typesafe'))
    await open('typesafe')
    blocked()
    expect(trigger()).toBeUndefined()
    expect(text()).toContain('admin.accounts.testModelUnavailable')
  })

  it('keeps the new request pending after a late directory failure', async () => {
    const a = deferred()
    const b = deferred()
    directory.mockReturnValueOnce(a.promise).mockReturnValueOnce(b.promise)
    await open()
    await switchAccount(2, false)
    a.reject(new Error('stale'))
    await settle()
    expect(trigger().disabled).toBe(true)
    expect(text()).not.toContain('admin.accounts.testDirectoryFailed')
    blocked()
    b.resolve(models('current'))
    await settle()
    expect((await submit()).model_id).toBe('current')
  })

  it('ignores both previous responses when selecting A then B then A', async () => {
    const first = deferred()
    const second = deferred()
    const latest = deferred()
    directory.mockResolvedValue(models('A', 'B'))
    describeModel.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
      .mockReturnValueOnce(latest.promise)
    await open()
    await choose(0, 1)
    await choose(0, 0)
    expect(describeModel).toHaveBeenCalledTimes(3)
    first.resolve(target('A', 'image', 'stale'))
    second.reject(new Error('stale'))
    await settle()
    blocked()
    expect(text()).toContain('admin.accounts.resolvingTestModel')
    expect(text()).not.toContain('stale')
    latest.resolve(target('A', 'text', 'latest'))
    await settle()
    expect(text()).toContain('latest')
    expect((await submit()).model_id).toBe('A')
  })
})
