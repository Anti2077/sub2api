import type { ObjectDirective } from 'vue'

function align(host: HTMLElement) {
  const active = host.querySelector<HTMLElement>('.entry[aria-expanded="true"]')
    ?? host.querySelector<HTMLElement>('.entry.selected, .tab-active, :scope > button[aria-pressed="true"]')
  const rect = active?.getBoundingClientRect()
  if (!rect?.width) {
    host.removeAttribute('data-tracked')
    return
  }
  const bounds = host.getBoundingClientRect()
  host.style.setProperty('--track-x', `${rect.left - bounds.left - host.clientLeft}px`)
  host.style.setProperty('--track-y', `${rect.top - bounds.top - host.clientTop}px`)
  host.style.setProperty('--track-width', `${rect.width}px`)
  host.style.setProperty('--track-height', `${rect.height}px`)
  host.setAttribute('data-tracked', '')
}

const observers = new WeakMap<HTMLElement, ResizeObserver>()

export const vTideTrack: ObjectDirective<HTMLElement> = {
  mounted(host) {
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => align(host))
    observers.set(host, observer)
    observer.observe(host)
    for (const child of host.children) observer.observe(child)
    align(host)
  },
  updated(host) {
    const observer = observers.get(host)
    if (!observer) return
    for (const child of host.children) observer.observe(child)
    align(host)
  },
  unmounted(host) {
    observers.get(host)?.disconnect()
    observers.delete(host)
  },
}
