import { describe, expect, it, onTestFinished, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import PlazaFilterBar from '../PlazaFilterBar.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const clearButton = 'button[aria-label="common.clear"]'

function mountFilters(search: string) {
  const parent = document.body.appendChild(document.createElement('div'))
  const parentKeydown = vi.fn()
  parent.addEventListener('keydown', parentKeydown)
  const wrapper = mount(PlazaFilterBar, {
    attachTo: parent,
    props: {
      platforms: ['openai'],
      groups: [{ id: 1, name: 'Demo', platform: 'openai', rates: [1] }],
      rates: [1],
      platform: 'openai',
      groupId: 1,
      rate: 1,
      search,
      'onUpdate:search': (value: string): void => { void wrapper.setProps({ search: value }) }
    },
    global: { stubs: { PlatformIcon: true } }
  })
  onTestFinished(() => {
    wrapper.unmount()
    parent.remove()
  })
  return { wrapper, input: wrapper.get('input'), parentKeydown }
}

function pressEscape(target: HTMLElement, options: KeyboardEventInit = {}) {
  const event = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true, ...options })
  target.dispatchEvent(event)
  return event
}

describe('PlazaFilterBar search', () => {
  it('clears only the search and restores input focus when the native button disappears', async () => {
    const { wrapper, input } = mountFilters('')
    expect(wrapper.find(clearButton).exists()).toBe(false)
    await input.setValue('demo')
    const button = wrapper.get<HTMLButtonElement>(clearButton)
    expect(button.attributes('type')).toBe('button')
    expect(button.get('svg').attributes('aria-hidden')).toBe('true')
    button.element.focus()
    expect(document.activeElement).toBe(button.element)
    await button.trigger('click')

    expect(wrapper.emitted('update:search')).toEqual([['demo'], ['']])
    expect(input.element.value).toBe('')
    expect(wrapper.find(clearButton).exists()).toBe(false)
    expect(document.activeElement).toBe(input.element)
    for (const filter of ['platform', 'groupId', 'rate']) {
      expect(wrapper.emitted(`update:${filter}`)).toBeUndefined()
    }
  })

  it.each(['input', clearButton])('consumes Escape from %s only while there is text', async (selector) => {
    const { wrapper, input, parentKeydown } = mountFilters('demo')
    const target = wrapper.get<HTMLElement>(selector).element
    target.focus()
    const event = pressEscape(target)
    await nextTick()
    expect(event.defaultPrevented).toBe(true)
    expect(parentKeydown).not.toHaveBeenCalled()
    expect(input.element.value).toBe('')
    expect(document.activeElement).toBe(input.element)

    expect(pressEscape(input.element).defaultPrevented).toBe(false)
    expect(parentKeydown).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('update:search')).toEqual([['']])
  })

  it.each([{ isComposing: true }, { keyCode: 229 }])('leaves Escape to the IME for %o', (options) => {
    const { wrapper, input } = mountFilters('模型')
    input.element.focus()
    expect(pressEscape(input.element, options).defaultPrevented).toBe(false)
    expect(wrapper.emitted('update:search')).toBeUndefined()
    expect(input.element.value).toBe('模型')
    expect(document.activeElement).toBe(input.element)
  })
})
