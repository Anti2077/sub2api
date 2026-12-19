<template>
  <div class="orbital-scene" :class="variant">
    <canvas ref="surface" aria-hidden="true" />
    <button v-if="canAnimate" type="button" class="motion-toggle" :aria-label="label" :title="label" @click="toggle">
      <svg viewBox="0 0 20 20" width="16" height="16" fill="currentColor" aria-hidden="true">
        <path :d="paused ? 'M5 3 17 10 5 17Z' : 'M5 4h3v12H5zm7 0h3v12h-3z'" />
      </svg>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { saturn, tunnel } from './orbitalArt'

const props = defineProps<{ variant: 'saturn' | 'tunnel' }>()
const { t } = useI18n()
const surface = ref<HTMLCanvasElement>()
const paused = ref(false)
const canAnimate = ref(false)
const label = computed(() => t(paused.value ? 'accessPanel.playArt' : 'accessPanel.pauseArt'))
let visible = true
let elapsed = 0
let previous = 0
let lastPaint = 0
let clock: number | undefined
let observer: IntersectionObserver | undefined
let resize: ResizeObserver | undefined
let motion: MediaQueryList | undefined
let paint: ((seconds: number) => void) | undefined

function frame(now: number) {
  const interval = 1000 / (props.variant === 'saturn' ? 24 : 16)
  const delta = now - lastPaint
  if (delta >= interval) {
    elapsed += Math.min(200, now - previous) / 1000
    previous = now
    lastPaint = now - delta % interval
    paint?.(elapsed)
  }
  clock = requestAnimationFrame(frame)
}

function sync() {
  if (clock !== undefined) cancelAnimationFrame(clock)
  clock = undefined
  canAnimate.value = !!paint
  if (!canAnimate.value || paused.value || !visible || document.hidden) return
  previous = lastPaint = performance.now()
  clock = requestAnimationFrame(frame)
}

function toggle() {
  paused.value = !paused.value
  sync()
}

function fit() {
  const canvas = surface.value
  if (!canvas) return
  const { clientWidth: width, clientHeight: height } = canvas
  if (!width || !height) {
    paint = undefined
    sync()
    return
  }
  const context = canvas.getContext('2d')
  if (!context) return
  const density = Math.min(window.devicePixelRatio || 1, 2, 1500 / width, 1400 / height)
  canvas.width = Math.round(width * density)
  canvas.height = Math.round(height * density)
  context.scale(density, density)
  paint = (props.variant === 'saturn' ? saturn : tunnel)(context, width, height)
  paint(elapsed)
  sync()
}

function preferenceChanged() {
  paused.value = motion?.matches ?? false
  sync()
}

onMounted(() => {
  if (!surface.value) return
  motion = window.matchMedia?.('(prefers-reduced-motion: reduce)')
  paused.value = motion?.matches ?? false
  motion?.addEventListener?.('change', preferenceChanged)
  document.addEventListener('visibilitychange', sync)
  if (window.IntersectionObserver) {
    observer = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting
      sync()
    })
    observer.observe(surface.value)
  }
  if (window.ResizeObserver) {
    resize = new ResizeObserver(fit)
    resize.observe(surface.value)
  } else {
    fit()
    window.addEventListener('resize', fit)
  }
})

onBeforeUnmount(() => {
  resize?.disconnect()
  observer?.disconnect()
  motion?.removeEventListener?.('change', preferenceChanged)
  window.removeEventListener('resize', fit)
  document.removeEventListener('visibilitychange', sync)
  if (clock !== undefined) cancelAnimationFrame(clock)
  paint = undefined
})
</script>

<style scoped>
.orbital-scene { position: absolute; pointer-events: none; }
.saturn { inset: 0; }
.saturn canvas {
  background-image: radial-gradient(circle, #497bea69 .65px, transparent .95px);
  background-size: clamp(4px, .53vw, 9px) clamp(4px, .53vw, 9px);
  mask-image: linear-gradient(90deg, #0003, #0003 40%, #000 52%);
}
.saturn .motion-toggle { bottom: 1.25rem; right: clamp(1.25rem, 5vw, 6rem); z-index: 2; }
.tunnel { inset: 22% 0 0; }
canvas { display: block; width: 100%; height: 100%; }
.tunnel canvas { mask-image: linear-gradient(transparent, black 23%, black 82%, #0004); }
.motion-toggle {
  display: grid; place-items: center; width: 44px; height: 44px; position: absolute; right: 1rem; bottom: 1rem;
  pointer-events: auto; color: #e1eeff; border-radius: 50%; background: #081932db; border: 1px solid #809ec9;
  transition: background-color .24s ease, color .24s ease;
}
.motion-toggle:hover { background: #15345c; color: var(--solar-light); }
.orbital-scene .motion-toggle:focus-visible { outline: 2px solid white; outline-offset: 3px; }
@media (max-width: 44rem) {
  .saturn { inset: auto 0 3.75rem; height: min(82vw, 43svh); }
  .saturn canvas { mask-image: linear-gradient(transparent, black 16%, black 84%, transparent); }
  .saturn .motion-toggle { bottom: -3rem; right: 1rem; }
  .motion-toggle { bottom: .5rem; right: .5rem; }
}
@media (max-width: 800px) {
  .tunnel { inset: 0 0 0 68%; }
  .tunnel canvas { mask-image: linear-gradient(90deg, transparent, black 47%); }
  .tunnel .motion-toggle { right: .65rem; top: 50%; transform: translateY(-50%); }
}
@media (forced-colors: active) { .orbital-scene { display: none; } }
</style>
