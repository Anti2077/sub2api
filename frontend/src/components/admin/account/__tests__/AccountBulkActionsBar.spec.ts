import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import AccountBulkActionsBar from '../AccountBulkActionsBar.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key
  })
}))

describe('AccountBulkActionsBar', () => {
  it('separates the edit scopes and restores focus on Escape without executing an action', async () => {
    const wrapper = mount(AccountBulkActionsBar, {
      attachTo: document.body,
      props: { selectedIds: [4], totalResults: 17, selectingAll: false, allResultsSelected: false }
    })
    try {
      for (const [label, event] of [['editSelected', 'edit-selected'], ['editMatching', 'edit-filtered']]) {
        await wrapper.findAll('button').find(button => button.text().includes(label))!.trigger('click')
        expect(wrapper.emitted(event)).toHaveLength(1)
      }
      const trigger = wrapper.get('button[aria-expanded]')
      await trigger.trigger('keydown', { key: 'ArrowDown' })
      const first = wrapper.get('.batch-menu button')
      expect(document.activeElement).toBe(first.element)
      await first.trigger('keydown', { key: 'Escape' })
      expect(trigger.attributes('aria-expanded')).toBe('false')
      expect(document.activeElement).toBe(trigger.element)
      const onEscape = vi.fn()
      document.addEventListener('keydown', onEscape, { once: true })
      await trigger.trigger('keydown', { key: 'Escape' })
      expect(onEscape).toHaveBeenCalledOnce()
      expect(wrapper.emitted('delete')).toBeUndefined()
    } finally {
      wrapper.unmount()
    }
  })

  it('allows selecting all results before any row is selected', async () => {
    const wrapper = mount(AccountBulkActionsBar, {
      props: {
        selectedIds: [],
        totalResults: 45,
        selectingAll: false,
        allResultsSelected: false
      }
    })

    const button = wrapper.findAll('button').find(item =>
      item.text().includes('admin.accounts.bulkActions.selectAllResults')
    )

    expect(button).toBeDefined()
    await button!.trigger('click')
    expect(wrapper.emitted('select-all-results')).toHaveLength(1)
  })

  it('preserves the upstream billing probe action from v0.1.166', async () => {
    const wrapper = mount(AccountBulkActionsBar, {
      props: {
        selectedIds: [1],
        totalResults: 45,
        selectingAll: false,
        allResultsSelected: false
      }
    })

    const button = wrapper.findAll('button').find(item =>
      item.text().includes('admin.accounts.bulkActions.probeUpstreamBilling')
    )

    expect(button).toBeDefined()
    await button!.trigger('click')
    expect(wrapper.emitted('probe-upstream-billing')).toHaveLength(1)
  })
})
