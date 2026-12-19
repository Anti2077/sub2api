import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import RewardsView from '../RewardsView.vue'

const api = vi.hoisted(() => ({
  cards: vi.fn().mockResolvedValue([]), templates: vi.fn().mockResolvedValue([]),
  config: vi.fn(), saveConfig: vi.fn(), audit: vi.fn().mockResolvedValue([]),
  ledger: vi.fn(), shop: vi.fn(),
}))

vi.mock('@/api/rewards', () => ({ rewardsAPI: api, rewardError: String }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getAll: async () => [] } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-router', () => ({ onBeforeRouteLeave: vi.fn(), onBeforeRouteUpdate: vi.fn() }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<slot />' } }))

it('saves only the card switch change without rewriting hidden farm settings or loading its data', async () => {
  const original = {
    enabled: true, activation_enabled: false, farm_enabled: false, planting_enabled: true,
    version: 5, plots: 4, allowed_user_ids: [11], starts_at: '2026-01-02T00:00:00Z',
    crops: [{ id: 'sample', yield: 2 }],
  }
  api.config.mockImplementation(async () => structuredClone(original))
  api.saveConfig.mockResolvedValue({ ...original, activation_enabled: true, version: 6 })
  const page = mount(RewardsView, { global: { stubs: { TemplateManager: true } } })
  await flushPromises()
  expect(api.shop).not.toHaveBeenCalled()
  expect(api.ledger).not.toHaveBeenCalled()
  await page.findAll('nav button').find(button => button.text() === 'rewards.config')!.trigger('click')
  const switches = page.findAll('input[type="checkbox"]')
  expect(switches).toHaveLength(2)
  expect(page.text()).not.toContain('rewards.farm')
  await switches[1].setValue(true)
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(api.saveConfig).toHaveBeenCalledWith({ ...original, activation_enabled: true })
  page.unmount()
})
