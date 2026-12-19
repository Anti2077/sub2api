import { afterEach, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { h, nextTick, ref } from 'vue'
import RowActions from '../RowActions.vue'

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

function press(key: string, shiftKey = false) {
  const event = new KeyboardEvent('keydown', { key, shiftKey, bubbles: true, cancelable: true })
  document.activeElement!.dispatchEvent(event)
  return event
}

it('opens outside the scrolling table, skips disabled items and returns focus without firing on Escape', async () => {
  const action = vi.fn()
  const wrapper = mount(RowActions, { attachTo: document.body, props: { label: 'Demo' }, slots: {
    default: () => [
      h('button', 'First'),
      h('button', { disabled: true }, 'Second'),
      h('button', { 'data-danger': '', onClick: action }, 'Last')
    ]
  } })
  const trigger = wrapper.get('button[aria-controls]')
  await trigger.trigger('keydown', { key: 'ArrowDown' })
  await nextTick()
  expect(document.activeElement?.textContent).toBe('First')
  press('ArrowDown')
  expect(document.activeElement?.textContent).toBe('Last')
  press('Escape')
  await nextTick()
  expect(document.activeElement).toBe(trigger.element)
  expect(action).not.toHaveBeenCalled()
  await trigger.trigger('click')
  await nextTick()
  document.querySelectorAll<HTMLButtonElement>('body > .row-actions button')[2].click()
  await nextTick()
  expect(action).toHaveBeenCalledOnce()
  expect(trigger.attributes('aria-expanded')).toBe('false')
})

it.each(['Escape', 'Tab', 'Shift+Tab'])('exits an all-disabled group with %s', async (key) => {
  const action = vi.fn()
  const wrapper = mount(RowActions, { attachTo: document.body, props: { label: 'Locked' }, slots: {
    default: () => [
      h('button', { disabled: true }, 'Edit'),
      h('button', { disabled: true, 'data-danger': '', onClick: action }, 'Delete')
    ]
  } })
  const trigger = wrapper.get<HTMLButtonElement>('button[aria-controls]')
  trigger.element.focus()
  await trigger.trigger('keydown', { key: 'ArrowDown' })
  await nextTick()
  expect(press('ArrowUp').defaultPrevented).toBe(true)
  expect(press('ArrowDown').defaultPrevented).toBe(true)
  expect(document.activeElement).toBe(document.getElementById(trigger.element.getAttribute('aria-controls')!))
  const exit = press(key === 'Escape' ? 'Escape' : 'Tab', key === 'Shift+Tab')
  await nextTick()
  expect(trigger.attributes('aria-expanded')).toBe('false')
  expect(exit.defaultPrevented).toBe(key === 'Escape')
  expect(document.activeElement).toBe(trigger.element)
  expect(action).not.toHaveBeenCalled()
})

it('does not preselect a destructive action on click and keeps focus if it becomes disabled', async () => {
  const locked = ref(false)
  const action = vi.fn()
  const wrapper = mount(RowActions, { attachTo: document.body, props: { label: 'Review' }, slots: {
    default: () => [
      h('button', { disabled: true }, 'Edit'),
      h('button', { disabled: locked.value, 'data-danger': '', onClick: action }, 'Delete')
    ]
  } })
  const trigger = wrapper.get('button[aria-controls]')
  const menu = wrapper.get('.row-actions').element
  await trigger.trigger('click')
  await nextTick()
  expect(document.activeElement).toBe(menu)
  press('ArrowDown')
  expect(document.activeElement).toBe(menu.querySelector('[data-danger]'))
  locked.value = true
  await nextTick()
  expect(document.activeElement).toBe(menu)
  press('Escape')
  await nextTick()
  expect(document.activeElement).toBe(trigger.element)
  expect(action).not.toHaveBeenCalled()
})

it('keeps the trigger clear and the focused action in view in a short viewport', async () => {
  vi.stubGlobal('innerWidth', 320)
  vi.stubGlobal('innerHeight', 240)
  const action = vi.fn()
  const wrapper = mount(RowActions, { attachTo: document.body, props: { label: 'Long' }, slots: {
    default: () => [
      ...Array.from({ length: 5 }, (_, index) => h('button', `Action ${index}`)),
      h('button', { 'data-danger': '', onClick: action }, 'Delete')
    ]
  } })
  const trigger = wrapper.get<HTMLButtonElement>('button[aria-controls]')
  const rect = new DOMRect(232, 88, 80, 32)
  vi.spyOn(trigger.element, 'getBoundingClientRect').mockReturnValue(rect)
  const menu = wrapper.get<HTMLElement>('.row-actions').element
  Object.defineProperties(menu, {
    offsetWidth: { value: 240 },
    offsetHeight: { get: () => Math.min(window.innerHeight - 16, parseFloat(menu.style.getPropertyValue('--row-space')) || Infinity) },
    clientHeight: { get: () => menu.offsetHeight - 2 }
  })
  const items = menu.querySelectorAll('button')
  items.forEach((item, index) => Object.defineProperties(item, {
    offsetTop: { value: 40 + 40 * index }, offsetHeight: { value: 40 }
  }))
  const last = items[items.length - 1]
  function expectVisible(item: HTMLButtonElement) {
    expect(document.activeElement).toBe(item)
    expect(menu.scrollTop).toBeLessThanOrEqual(item.offsetTop)
    expect(menu.scrollTop + menu.clientHeight).toBeGreaterThanOrEqual(item.offsetTop + item.offsetHeight)
  }
  await trigger.trigger('keydown', { key: 'ArrowUp' })
  await nextTick()
  expectVisible(last)
  expect(parseFloat(menu.style.left) + menu.offsetWidth).toBeLessThanOrEqual(window.innerWidth - 8)
  expect(parseFloat(menu.style.top)).toBeGreaterThanOrEqual(rect.bottom)
  expect(menu.dataset.side).toBe('bottom')
  expect(parseFloat(menu.style.top) + menu.offsetHeight).toBeLessThanOrEqual(window.innerHeight - 8)
  vi.stubGlobal('innerHeight', 200)
  window.dispatchEvent(new Event('resize'))
  expect(parseFloat(menu.style.top) + menu.offsetHeight).toBeLessThanOrEqual(rect.top)
  expect(menu.dataset.side).toBe('top')
  expectVisible(last)
  menu.dispatchEvent(new Event('scroll'))
  await nextTick()
  expect(trigger.attributes('aria-expanded')).toBe('true')
  press('ArrowDown')
  expectVisible(items[0])
  press('ArrowUp')
  expectVisible(last)
  press('Tab')
  await nextTick()
  expect(document.activeElement).toBe(trigger.element)
  await trigger.trigger('click')
  await nextTick()
  expectVisible(items[0])
  expect(menu.scrollTop).toBe(Math.max(0, items[0].offsetTop + items[0].offsetHeight - menu.clientHeight))
  expect(action).not.toHaveBeenCalled()
})

it('tracks safe actions, skips unavailable ones and retires a menu when its target changes', async () => {
  const blocked = vi.fn()
  const wrapper = mount(RowActions, { attachTo: document.body, props: { label: '#42 · Orbit' }, slots: {
    default: () => [
      h('button', { 'data-danger': '' }, 'Remove'),
      h('button', { 'aria-disabled': 'true', onClick: blocked }, 'Locked'),
      h('button', 'Edit'),
      h('button', { hidden: true }, 'Hidden'),
      h('button', 'Inspect'),
    ],
  } })
  const trigger = wrapper.get('button[aria-controls]')
  const menu = wrapper.get<HTMLElement>('.row-actions').element
  await trigger.trigger('click')
  await nextTick()
  expect(menu.getAttribute('aria-label')).toBe('#42 · Orbit')
  expect(document.activeElement?.textContent).toBe('Edit')
  menu.querySelector<HTMLButtonElement>('[aria-disabled]')!.click()
  expect(blocked).not.toHaveBeenCalled()
  press('ArrowDown')
  expect(document.activeElement?.textContent).toBe('Inspect')
  press('Home')
  expect(document.activeElement?.textContent).toBe('Remove')
  expect(menu.hasAttribute('data-tracking')).toBe(false)
  press('End')
  expect(document.activeElement?.textContent).toBe('Inspect')
  expect(menu.hasAttribute('data-tracking')).toBe(true)
  await wrapper.setProps({ label: '#73 · Other' })
  expect(trigger.attributes('aria-expanded')).toBe('false')
  expect(document.activeElement).toBe(trigger.element)
})
