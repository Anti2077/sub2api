import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import CodeBatchEstimate from '../CodeBatchEstimate.vue'

function render(locale = 'zh') {
  return mount(CodeBatchEstimate, {
    global: { plugins: [createI18n({ legacy: false, locale })] },
    props: { count: 3, face: '30', received: '12', cost: '12.00001', margin: '-0.00001', basis: '测试口径' }
  })
}
it('displays all four totals and flags even sub-cent losses', async () => {
  const view = render()
  expect(view.findAll('dd').map(node => node.text())).toEqual(['¥30.00','¥12.00','¥12.00001','−¥0.00001'])
  expect(view.get('[role=alert]').text()).toContain('亏本')
  await view.setProps({ cost: '12', margin: '-0.0000' })
  expect(view.find('[role=alert]').exists()).toBe(false)
  expect(view.findAll('dd')[3].text()).toBe('¥0.00')
})
it.each([null, '', 'NaN', '-1', '1e2'])('unknown cost %s cannot imply a profit or a loss', async cost => {
  const view = render()
  await view.setProps({ cost })
  expect(view.findAll('dd').slice(2).map(node => node.text())).toEqual(['待核','待核'])
  expect(view.find('[role=alert]').exists()).toBe(false)
})
it('keeps zero costs, exact decimals and translated captions', async () => {
  const view = render('en')
  await view.setProps({ cost: '0', margin: '12.0' })
  expect(view.text()).toContain('Estimated gross profit')
  expect(view.findAll('dd')[2].text()).toBe('¥0.00')
  expect(view.findAll('dd')[3].text()).toBe('¥12.00')
})
