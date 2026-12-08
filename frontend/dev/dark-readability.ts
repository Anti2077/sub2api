// Development-only visual fixture. All data below is synthetic; no API calls.
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../src/i18n/locales/zh'
import en from '../src/i18n/locales/en'
import DarkReadability from './dark-readability.vue'
import { auditRenderedContrast } from './audit-rendered-contrast'
import { apiClient } from '../src/api/client'
import '../src/style.css'

// Fail closed: a fixture must never reach a production endpoint.
apiClient.defaults.adapter = async () => {
  throw new Error('Network requests are disabled in the visual fixture')
}
document.documentElement.classList.add('dark')
if (new URLSearchParams(location.search).has('frame')) {
  createApp(DarkReadability).use(createPinia()).use(createI18n({
    legacy: false, locale: 'zh', fallbackLocale: 'en', messages: { zh, en }
  })).mount('#app')
  document.addEventListener('keyup', async event => {
    if (event.key !== 'Tab') return
    // Wait for the existing 200ms component color/outline transition.
    await new Promise(resolve => setTimeout(resolve, 250))
    const result = auditRenderedContrast(document)
    await fetch('/__visual-audit', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(result) })
  })
} else {
  document.body.style.margin = '0'
  const toolbar = document.createElement('div')
  toolbar.className = 'flex flex-wrap items-center gap-3 border-b border-dark-700 bg-dark-900 p-3 text-sm text-dark-100'
  const frame = document.createElement('iframe')
  frame.id = 'preview'
  frame.title = '真实公共组件，全部为示例数据'
  frame.src = '/dev/dark-readability.html?frame=1'
  frame.style.cssText = 'display:block;width:100%;height:calc(100vh - 58px);border:0;margin:auto;'
  let dark = true
  let narrow = false
  for (const [label, action] of [
    ['切换明暗', () => { dark = !dark; frame.contentDocument?.documentElement.classList.toggle('dark', dark) }],
    ['切换390px窄屏', () => { narrow = !narrow; frame.style.width = narrow ? '390px' : '100%' }],
    ['检查实际颜色', async () => {
      if (!frame.contentDocument) return
      const result = auditRenderedContrast(frame.contentDocument)
      await fetch('/__visual-audit', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(result) })
      label.textContent = `${result.mode} · ${result.checked} 项 · ${result.failures.length} 项未达标 · ${result.unsupported.length} 项需人工检查`
    }]
  ] as const) {
    const button = document.createElement('button')
    button.className = 'btn btn-secondary btn-sm'
    button.textContent = label
    button.onclick = action
    toolbar.append(button)
  }
  const label = document.createElement('span')
  label.textContent = '本地视觉验收 · 示例数据 · 不连接生产'
  toolbar.append(label)
  document.querySelector('#app')?.append(toolbar, frame)
}
