<template>
  <canvas ref="surface" class="smoke-backdrop" aria-hidden="true" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createSmokeField } from './smokeField'
import { reduceMotion } from './motionPreference'
import { smokeAvailable, smokePaused } from './smokeMotion'

const props = defineProps<{ suspended?: boolean }>()
const surface = ref<HTMLCanvasElement>()
const quiet = 'a,button,input,textarea,select,form,table,dialog,nav,header,aside,summary,[role="dialog"],[role="menu"],[role="slider"],[role="button"],[contenteditable],.plot,.plaza-description,[data-smoke-quiet]'
const surfaces = '.card,.panel,.prism-hit,.prism-plane,.plaza-group'
let context: CanvasRenderingContext2D | null = null
let field: ReturnType<typeof createSmokeField> | undefined
let resize: ResizeObserver | undefined
let intersection: IntersectionObserver | undefined
let theme: MutationObserver | undefined
let reduced: MediaQueryList | undefined
let contrast: MediaQueryList | undefined
let visible = true
let frame: number | undefined
let previous = 0
let interval = 50
let previousPoint: { left: number; top: number; time: number } | undefined
let pending: PointerEvent | undefined

function paint() {
  if (context) field?.draw(context, document.documentElement.classList.contains('dark'))
}

function disturb(event: MouseEvent, burst: boolean) {
  const target = event.target instanceof Element ? event.target : null
  const panel = target?.closest(surfaces)
  if (target?.closest(quiet) || (panel && (burst || !panel.hasAttribute('data-smoke-pane')))) {
    previousPoint = undefined
    return
  }
  const left = event.clientX
  const top = event.clientY
  const last = previousPoint
  previousPoint = { left, top, time: event.timeStamp }
  const linked = !burst && last && event.timeStamp - last.time < 150 && Math.hypot(left - last.left, top - last.top) < 250
  const across = linked ? left - last.left : 0
  const down = linked ? top - last.top : 0
  if (burst || !linked || Math.hypot(across, down) >= 1) field?.stir(left, top, across, down, burst)
}

function move(event: PointerEvent) {
  if (frame !== undefined && event.isPrimary && event.pointerType !== 'touch' && !event.buttons) pending = event
}

function puff(event: MouseEvent) {
  if (frame === undefined || !event.detail || event.defaultPrevented || event.button !== 0) return
  pending = undefined
  disturb(event, true)
}

function tick(now: number) {
  const elapsed = now - previous
  if (elapsed >= interval) {
    previous = now - elapsed % interval
    if (pending) disturb(pending, false)
    pending = undefined
    field?.advance(Math.min(0.1, Math.floor(elapsed / interval) * interval / 1000))
    paint()
  }
  frame = requestAnimationFrame(tick)
}

function sync() {
  if (frame !== undefined) cancelAnimationFrame(frame)
  frame = undefined
  previousPoint = pending = undefined
  if (!field || !visible || document.hidden || smokePaused.value || props.suspended) return
  previous = performance.now()
  frame = requestAnimationFrame(tick)
}

function fit() {
  const canvas = surface.value
  if (!canvas) return
  const { clientWidth: width, clientHeight: height } = canvas
  if (!width || !height || reduceMotion.value || reduced?.matches || contrast?.matches) {
    field = undefined
    canvas.width = 0
  } else {
    context = canvas.getContext('2d')
    if (!context) return
    interval = width < 660 || window.matchMedia?.('(pointer: coarse)')?.matches ? 1000 / 12 : 50
    const density = Math.min(window.devicePixelRatio || 1, 2, Math.sqrt(2800000 / width / height))
    canvas.width = Math.round(width * density)
    canvas.height = Math.round(height * density)
    context.scale(canvas.width / width, canvas.height / height)
    field = createSmokeField(width, height)
    paint()
  }
  smokeAvailable.value = !!field
  sync()
}

watch([smokePaused, () => props.suspended], sync)
watch(reduceMotion, fit)

onMounted(() => {
  const canvas = surface.value
  if (!canvas) return
  reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  contrast = window.matchMedia?.('(forced-colors: active), (prefers-contrast: more)')
  reduced?.addEventListener?.('change', fit)
  contrast?.addEventListener?.('change', fit)
  if (window.ResizeObserver) {
    resize = new ResizeObserver(fit)
    resize.observe(canvas)
  } else {
    fit()
    window.addEventListener('resize', fit)
  }
  if (window.IntersectionObserver) {
    intersection = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting
      sync()
    })
    intersection.observe(canvas)
  }
  theme = new MutationObserver(paint)
  theme.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  window.addEventListener('pointermove', move, { passive: true })
  window.addEventListener('click', puff, { passive: true })
  document.addEventListener('visibilitychange', sync)
})

onBeforeUnmount(() => {
  if (frame !== undefined) cancelAnimationFrame(frame)
  resize?.disconnect()
  intersection?.disconnect()
  theme?.disconnect()
  reduced?.removeEventListener?.('change', fit)
  contrast?.removeEventListener?.('change', fit)
  window.removeEventListener('resize', fit)
  window.removeEventListener('pointermove', move)
  window.removeEventListener('click', puff)
  document.removeEventListener('visibilitychange', sync)
  smokeAvailable.value = false
})
</script>

<style scoped>
.smoke-backdrop {
  position: fixed; inset: 0; width: 100%; height: 100%; pointer-events: none; user-select: none;
  opacity: .26;
}
html.dark .smoke-backdrop { opacity: .32; }
@media print, (prefers-reduced-motion: reduce), (forced-colors: active), (prefers-contrast: more) {
  .smoke-backdrop { display: none; }
}
</style>
