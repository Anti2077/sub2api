import { inject, nextTick, onBeforeUnmount } from 'vue'
import { routerKey } from 'vue-router'

function snapshot(home: HTMLElement) {
  const layer = home.cloneNode(true) as HTMLElement
  layer.inert = true
  layer.setAttribute('aria-hidden', 'true')
  layer.removeAttribute('data-testid')
  const bounds = home.getBoundingClientRect()
  Object.assign(layer.style, {
    position: 'fixed', top: `${bounds.top}px`, left: `${bounds.left}px`, width: `${bounds.width}px`,
    height: `${bounds.height}px`, pointerEvents: 'none', zIndex: '0'
  })
  layer.querySelector('.tide-enter')?.classList.remove('tide-enter')
  const source = home.querySelector('canvas')
  const target = layer.querySelector('canvas')
  if (source?.width && source.height && target) target.getContext('2d')?.drawImage(source, 0, 0)
  return layer
}

async function reveal(layer: HTMLElement, button: DOMRect) {
  await nextTick()
  const page = document.querySelector<HTMLElement>('.access-page')
  if (!page || !page.animate || document.hidden) return
  const bounds = page.getBoundingClientRect()
  const reach = Math.hypot(Math.max(button.left, innerWidth - button.right), Math.max(button.top, innerHeight - button.bottom))
  function mask(spread: number) {
    const inset = [button.top - bounds.top, bounds.right - button.right, bounds.bottom - button.bottom, button.left - bounds.left]
    return `inset(${inset.map(edge => `${edge - spread}px`).join(' ')} round ${button.height / 2 + spread}px)`
  }
  page.before(layer)
  page.classList.add('entry-reveal')
  try {
    const animation = page.animate([
      { clipPath: mask(0) },
      { clipPath: mask(reach + button.height) }
    ], { duration: 720, easing: 'cubic-bezier(.55,.02,.18,1)' })
    await animation.finished.catch(() => undefined)
  } finally {
    layer.remove()
    page.classList.remove('entry-reveal')
  }
}

export function useEntryReveal() {
  const router = inject(routerKey, null)
  let stop: (() => void) | undefined
  onBeforeUnmount(() => stop?.())
  return (event: MouseEvent, destination: string) => {
    if (!router || !['/login', '/register'].includes(destination) || event.defaultPrevented || event.button !== 0 ||
      event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || !Element.prototype.animate ||
      !window.matchMedia?.('(prefers-reduced-motion: no-preference) and (forced-colors: none)').matches) return
    const button = event.currentTarget as HTMLElement
    const home = button.closest<HTMLElement>('.landing')
    if (!home) return
    stop?.()
    stop = router.afterEach((to, _from, failure) => {
      stop?.()
      if (failure || to.path !== destination || !button.isConnected) return
      void reveal(snapshot(home), button.getBoundingClientRect())
    })
  }
}
