import { afterEach, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { h } from 'vue'
import AdminListLayout from '../AdminListLayout.vue'

enableAutoUnmount(afterEach)
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const props = { title: 'Nodes', total: 17, loading: false, fields: [null, undefined, '  ', [], false, 0, 'active'] }

it('counts meaningful filters, keeps selection visible while collapsed and restores focus on reset', async () => {
  const view = mount(AdminListLayout, {
    attachTo: document.body,
    props: { ...props, startCollapsed: true },
    slots: { filters: () => h('input'), selection: () => h('span', 'Selected: 2') },
  })
  expect(view.get('.counter').text()).toBe('3')
  expect(view.get('.filter-row').isVisible()).toBe(false)
  expect(view.text()).toContain('Selected: 2')
  await view.get('.reset').trigger('click')
  expect(view.emitted('reset')).toHaveLength(1)
  expect(view.get('.filter-toggle').attributes('aria-expanded')).toBe('true')
  expect(document.activeElement).toBe(view.get('.filter-toggle').element)
  await view.setProps({ fields: [null, [], ' '] })
  expect(view.find('.counter, .reset').exists()).toBe(false)
})

it('blocks reset and retries while busy and offers recovery without resetting filters', async () => {
  const view = mount(AdminListLayout, { attachTo: document.body, props: { ...props, busy: true, failed: true } })
  expect(view.get('.filter-row').attributes('inert')).toBeDefined()
  await view.get('.reset').trigger('click')
  await view.get('[role=alert] button').trigger('click')
  expect(view.emitted('retry')).toBeUndefined()
  await view.setProps({ busy: false })
  await view.get('[role=alert] button').trigger('click')
  expect(view.emitted('retry')).toHaveLength(1)
  expect(view.emitted('reset')).toBeUndefined()
  expect(document.activeElement).toBe(view.get('.filter-toggle').element)
  await view.setProps({ failed: false })
  expect(view.find('[role=alert]').exists()).toBe(false)
  expect(view.get('.counter').text()).toBe('3')
})
