import type { ObjectDirective } from 'vue'
import { reduceMotion } from './motionPreference'

export const vTideResults: ObjectDirective<HTMLElement, readonly unknown[] | null> = {
  updated(host, { value, oldValue }) {
    if (reduceMotion.value || !value?.length || value === oldValue || !host.animate ||
      !window.matchMedia?.('(prefers-reduced-motion: no-preference) and (forced-colors: none)').matches) return
    const rows = host.querySelectorAll<HTMLElement>('tbody > tr:nth-child(-n+6), .record-stack > :nth-child(-n+6)')
    for (const [index, row] of Array.from(rows).slice(0, 6).entries()) {
      row.getAnimations().find(effect => effect.id === 'tide-result')?.cancel()
      row.animate([
        { opacity: .8, boxShadow: 'inset 3px 0 var(--solar)' },
        { opacity: 1, boxShadow: 'inset 0 0 transparent' }
      ], { id: 'tide-result', duration: 330, delay: index * 28, easing: 'ease-out', fill: 'backwards' })
    }
  }
}
