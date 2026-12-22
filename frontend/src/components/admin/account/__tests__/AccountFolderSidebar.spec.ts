import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AccountFolderSidebar from '../AccountFolderSidebar.vue'

enableAutoUnmount(afterEach)
const api = vi.hoisted(() => ({ overview: vi.fn(), preview: vi.fn(), save: vi.fn(), delete: vi.fn(), tags: vi.fn(), updateTags: vi.fn() }))
vi.mock('@/api/admin/accountFolders', () => ({ accountFoldersAPI: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const folders = [
  { id: 1, name: 'Main', parent_id: null, account_count: 3, error_count: 1 },
  { id: 2, name: 'OpenAI', parent_id: 1, account_count: 2, error_count: 0 }
]
const create = (modelValue = '') => mount(AccountFolderSidebar, {
  props: { modelValue },
  global: { stubs: {
    Icon: true,
    BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
    ConfirmDialog: true
  } }
})
beforeEach(() => {
  vi.clearAllMocks(); localStorage.clear()
  api.overview.mockResolvedValue({ folders, total: 4, unfiled: 1 })
  api.tags.mockResolvedValue([])
  api.updateTags.mockResolvedValue({ updated: 2 })
})
describe('AccountFolderSidebar', () => {
  it('restores collapse state and selects a child without changing its parent scope', async () => {
    localStorage.setItem('account-folders-collapsed', '[1]')
    const wrapper = create(); await flushPromises()
    expect(wrapper.text()).not.toContain('OpenAI')
    await wrapper.get('button[aria-label="Main"]').trigger('click')
    await wrapper.findAll('button').find(b => b.text().includes('OpenAI'))!.trigger('click')
    expect(wrapper.emitted('select')).toEqual([['2']])
    expect(localStorage.getItem('account-folders-collapsed')).toBe('[]')
  })
  it('updates only the original selection and retains tags on server failure', async () => {
    const wrapper = create(); await flushPromises()
    const ids = [10, 20]
    wrapper.vm.openTags(ids); ids.push(30); await flushPromises()
    const input = wrapper.get('input[type="text"]')
    await input.setValue('batch A')
    await input.trigger('keydown', { key: 'Enter' })
    api.updateTags.mockRejectedValueOnce(new Error('network'))
    await wrapper.get('#account-tags-form').trigger('submit')
    await flushPromises()
    expect(api.updateTags).toHaveBeenCalledWith([10, 20], ['batch A'], 'add')
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.emitted('tagged')).toBeUndefined()
    await wrapper.get('#account-tags-form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('tagged')).toHaveLength(1)
  })
  it('saves conditions and keeps child rules independent from the parent', async () => {
    const wrapper = create(); await flushPromises()
    await wrapper.get('button[aria-label="admin.accounts.folders.create"]').trigger('click')
    const form = wrapper.get('#account-folder-form')
    await form.get('input').setValue('Important')
    expect(wrapper.get('button[form="account-folder-form"]').attributes('disabled')).toBeDefined()
    await form.findAll('input').find(input => input.attributes('maxlength') === '200')!.setValue('prod')
    await form.get('select').setValue('1')
    await form.trigger('submit'); await flushPromises()
    expect(api.save).toHaveBeenCalledWith({ id: undefined, name: 'Important', parent_id: 1, rules: { name: 'prod' } })
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })
  it('clears a saved folder that was deleted by another administrator', async () => {
    const wrapper = create('99'); await flushPromises()
    expect(wrapper.emitted('select')).toEqual([['']])
  })
})

it('previews exclusion rules and clears stale results when conditions change', async () => {
  const wrapper = create(); await flushPromises()
  await wrapper.get('button[aria-label="admin.accounts.folders.create"]').trigger('click')
  const form = wrapper.get('#account-folder-form')
  await form.findAll('input').find(input => input.attributes('maxlength') === '200')!.setValue('relay')
  api.preview.mockResolvedValueOnce({ total: 1, samples: [{ id: 7, name: 'Sample relay', matching_folder_ids: [2] }] })
  const button = () => wrapper.findAll('button').find(b => b.text() === 'admin.accounts.folders.preview')!
  await button().trigger('click'); await flushPromises()
  expect(api.preview).toHaveBeenCalledWith({ name: 'relay' }, { id: undefined, parent_id: null })
  expect(form.text()).toContain('Sample relay'); expect(form.text()).toContain('OpenAI')
  let resolvePreview!: (value: unknown) => void
  api.preview.mockImplementationOnce(() => new Promise(resolve => { resolvePreview = resolve }))
  await button().trigger('click')
  await form.findAll('input').find(input => input.attributes('maxlength') === '200')!.setValue('changed')
  resolvePreview({ total: 1, samples: [{ id: 9, name: 'Stale result', matching_folder_ids: [] }] }); await flushPromises()
  expect(form.text()).not.toContain('Stale result');expect(form.text()).not.toContain('Sample relay')
})

it('keeps the fourth-level selection and path when folding its ancestor', async () => {
  api.overview.mockResolvedValueOnce({ folders: [...folders,
    { ...folders[1], id: 3, parent_id: 2, name: 'Models' },
    { ...folders[1], id: 4, parent_id: 3, name: 'Example' }
  ], total: 4, unfiled: 1 })
  const wrapper = create()
  await flushPromises()
  await wrapper.findAll('section button').find(b => b.text().includes('Example'))!.trigger('click')
  await wrapper.setProps({ modelValue: '4' })
  await wrapper.get('button[aria-label="OpenAI"]').trigger('click')
  expect(wrapper.get('section').text()).not.toContain('Example')
  expect(wrapper.get('nav').text()).toContain('Example')
  expect(wrapper.emitted('select')).toEqual([['4']])
})

it('previews a nested inherited scope and drops inheritance when moved to root', async () => {
  const wrapper = create(); await flushPromises()
  await wrapper.get('button[aria-label="admin.accounts.folders.create"]').trigger('click')
  const form = wrapper.get('form')
  await form.get('input').setValue('Nested')
  await form.get('select').setValue('2')
  await form.get('[data-testid=inherit]').setValue(true)
  api.preview.mockResolvedValueOnce({ total: 2, samples: [] })
  await form.findAll('button').find(b => b.text() === 'admin.accounts.folders.preview')!.trigger('click')
  await flushPromises()
  expect(api.preview).toHaveBeenCalledWith({ inherit_parent: true }, { id: undefined, parent_id: 2 })
  expect(form.find('[aria-live]').exists()).toBe(true)
  await form.get('select').setValue(form.get('option').element.value)
  expect(form.find('[aria-live]').exists()).toBe(false)
  expect(form.find('[data-testid=inherit]').exists()).toBe(false)
  await form.get('[data-testid=container]').setValue(true)
  await form.trigger('submit')
  expect(api.save).toHaveBeenCalledWith({ id: undefined, name: 'Nested', parent_id: null, rules: {} })
})

it('excludes self and descendants and previews the edited subtree by ID', async () => {
  const wrapper = create(); await flushPromises()
  await wrapper.get('button[aria-label="admin.accounts.folders.manage: Main"]').trigger('click')
  const form = wrapper.get('form')
  expect(form.get('select').findAll('option')).toHaveLength(1)
  api.preview.mockResolvedValueOnce({ total: 3, samples: [] })
  await form.findAll('button').find(b => b.text() === 'admin.accounts.folders.preview')!.trigger('click')
  expect(api.preview).toHaveBeenCalledWith({}, { id: 1, parent_id: null })
})
it('retains fourth-level scope and frozen bulk IDs through folding and reopening', async () => {
  api.overview.mockResolvedValue({ folders: [...folders,
    { ...folders[1], id: 3, parent_id: 2, name: 'Models' },
    { ...folders[1], id: 4, parent_id: 3, name: 'Example' }
  ], total: 4, unfiled: 1 })
  const wrapper = create()
  await flushPromises()
  await wrapper.findAll('section button').find(b => b.text().includes('Example'))!.trigger('click')
  await wrapper.setProps({ modelValue: '4' })
  await wrapper.get('button[aria-label="OpenAI"]').trigger('click')
  expect(wrapper.get('section').text()).not.toContain('Example')
  expect(wrapper.get('nav').text()).toContain('Example')
  expect(wrapper.emitted('select')).toEqual([['4']])
  await wrapper.get('button[aria-label="OpenAI"]').trigger('click')
  expect(wrapper.get('section').text()).toContain('Example')
  const ids = [10, 20]
  wrapper.vm.openTags(ids)
  ids.push(30)
  await flushPromises()
  const input = wrapper.get('input[type="text"]')
  await input.setValue('batch A')
  await input.trigger('keydown', { key: 'Enter' })
  await wrapper.get('#account-tags-form').trigger('submit')
  await flushPromises()
  expect(api.updateTags).toHaveBeenCalledTimes(1)
  expect(api.updateTags).toHaveBeenCalledWith([10, 20], ['batch A'], 'add')
  expect(wrapper.emitted('select')).toEqual([['4']])
})

it('refreshes the selected descendant path after moving a legacy independent folder', async () => {
  const branch = { ...folders[1], rules: { name: 'prod' } }
  const leaf = { ...folders[1], id: 3, parent_id: 2, name: 'Leaf' }
  const target = { ...folders[0], id: 4, name: 'Destination' }
  api.overview.mockResolvedValueOnce({ folders: [folders[0], branch, leaf, target] })
    .mockResolvedValueOnce({ folders: [folders[0], { ...branch, parent_id: 4 }, leaf, target] })
  const wrapper = create('3')
  await flushPromises()
  expect(wrapper.get('nav').text()).toContain('Main')
  await wrapper.get('button[aria-label="admin.accounts.folders.manage: OpenAI"]').trigger('click')
  const form = wrapper.get('form')
  expect(form.get<HTMLInputElement>('input[maxlength="200"]').element.value).toBe('prod')
  expect(form.get<HTMLInputElement>('[data-testid=inherit]').element.checked).toBe(false)
  await form.get('select').setValue('4')
  await form.trigger('submit')
  await flushPromises()
  expect(api.save).toHaveBeenCalledWith({ id: 2, name: 'OpenAI', parent_id: 4, rules: { name: 'prod' } })
  expect(wrapper.emitted('changed')).toHaveLength(1)
  expect(wrapper.emitted('select')).toBeUndefined()
  expect(wrapper.get('nav').text()).toContain('Destination')
  expect(wrapper.get('nav').text()).not.toContain('Main')
  expect(wrapper.get('section [aria-current=true]').text()).toContain('Leaf')
})

it('preserves path and draft on rejection and retries once after moving a legacy independent folder', async () => {
  const branch = { ...folders[1], rules: { name: 'prod' } }
  const leaf = { ...folders[1], id: 3, parent_id: 2, name: 'Leaf' }
  const target = { ...folders[0], id: 4, name: 'Destination' }
  api.overview.mockResolvedValueOnce({ folders: [folders[0], branch, leaf, target] })
    .mockResolvedValueOnce({ folders: [folders[0], { ...branch, parent_id: 4 }, leaf, target] })
  const wrapper = create('3')
  await flushPromises()
  expect(wrapper.get('nav').text()).toContain('Main')
  await wrapper.get('button[aria-label="admin.accounts.folders.manage: OpenAI"]').trigger('click')
  const form = wrapper.get('form')
  expect(form.get<HTMLInputElement>('input[maxlength="200"]').element.value).toBe('prod')
  expect(form.get<HTMLInputElement>('[data-testid=inherit]').element.checked).toBe(false)
  await form.get('select').setValue('4')
  api.save.mockRejectedValueOnce(new Error('Move rejected'))
  await form.trigger('submit')
  await flushPromises()
  expect(wrapper.text()).toContain('Move rejected')
  expect(wrapper.get('nav').text()).toContain('Main')
  expect(wrapper.get('nav').text()).not.toContain('Destination')
  expect(wrapper.get('section [aria-current=true]').text()).toContain('Leaf')
  expect(wrapper.emitted('changed')).toBeUndefined()
  expect(wrapper.get<HTMLSelectElement>('form select').element.value).toBe('4')
  expect(wrapper.get<HTMLInputElement>('form input[maxlength="200"]').element.value).toBe('prod')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(api.save).toHaveBeenCalledTimes(2)
  expect(api.save).toHaveBeenLastCalledWith({ id: 2, name: 'OpenAI', parent_id: 4, rules: { name: 'prod' } })
  expect(wrapper.emitted('changed')).toHaveLength(1)
  expect(wrapper.emitted('select')).toBeUndefined()
  expect(wrapper.get('nav').text()).toContain('Destination')
  expect(wrapper.get('nav').text()).not.toContain('Main')
  expect(wrapper.get('section [aria-current=true]').text()).toContain('Leaf')
})
