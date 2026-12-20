<template>
  <div class="prism-hit" :class="{ 'is-reading': reading, 'is-round': round, 'is-static': reduceMotion }" :role="reading ? 'group' : undefined"
    :aria-label="reading" :tabindex="reading ? 0 : undefined"
    @pointerenter="move" @pointermove="move" @pointerleave="reset" @pointercancel="reset" @focusin="onFocus">
    <div ref="plane" class="prism-plane">
      <slot />
      <div v-if="!round" class="laminate" aria-hidden="true">
        <i class="rim" /><i v-if="!reading" class="comet" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { reduceMotion } from './motionPreference'

defineProps<{ reading?: string; round?: boolean }>()
const plane = ref<HTMLElement>()
let frame = 0
let motion: MediaQueryList | undefined

function move(event: PointerEvent) {
  if (reduceMotion.value || event.pointerType === 'touch' || typeof window.matchMedia !== 'function') return
  if (!motion) {
    motion = window.matchMedia('(hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none)')
    motion.addEventListener?.('change', reset)
  }
  if (!motion.matches) return
  const host = event.currentTarget as HTMLElement
  const { clientX, clientY } = event
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    const card = plane.value
    const box = host.getBoundingClientRect()
    if (!card || !box.width || !box.height) return
    const horizontal = Math.min(1, Math.max(0, (clientX - box.left) / box.width))
    const vertical = Math.min(1, Math.max(0, (clientY - box.top) / box.height))
    const yaw = horizontal * 2 - 1
    const pitch = vertical * 2 - 1
    card.style.setProperty('--prism-x', `${horizontal * 100}%`)
    card.style.setProperty('--prism-y', `${vertical * 100}%`)
    const distance = Math.max(760, Math.max(box.width, box.height) * 2.25)
    card.style.setProperty('--prism-lens', `${Math.round(distance)}px`)
    card.style.setProperty('--yaw', `${-yaw * 6.5}deg`)
    card.style.setProperty('--pitch', `${pitch * 6}deg`)
    card.style.setProperty('--dx', `${yaw * 13}px`)
    card.style.setProperty('--dy', `${pitch * 9}px`)
    card.classList.add('lit')
  })
}

function onFocus(event: FocusEvent) {
  if (event.target instanceof Element && event.target.matches(':focus-visible')) reset()
}

function reset() {
  cancelAnimationFrame(frame)
  plane.value?.classList.remove('lit')
}
watch(reduceMotion, reset, { flush: 'sync' })
onBeforeUnmount(() => {
  motion?.removeEventListener?.('change', reset)
  reset()
})
</script>

<style scoped>
.prism-hit, .prism-plane { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr); border-radius: inherit; }
.prism-hit { position: relative; border-radius: var(--prism-radius, calc(var(--panel-radius) - .25rem)); }
.prism-plane { position: relative; }
.is-reading { --prism-radius: var(--panel-radius); }
.is-round { --prism-radius: 50%; }
.is-reading:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; }
.laminate { display: none; }
@media (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .prism-plane, .prism-plane :deep([data-space]) { transform-style: preserve-3d; }
  .prism-plane { transition: transform .46s var(--ease-tide), box-shadow .46s ease; }
  .prism-plane :deep([data-depth]) { transition: transform .42s var(--ease-tide); }
  .prism-plane :deep([data-depth="base"]) { --depth: 10; }
  .prism-plane :deep([data-depth="label"]) { --depth: 15; }
  .prism-plane :deep([data-depth="middle"]) { --depth: 19; }
  .prism-plane :deep([data-depth="detail"]) { --depth: 22; }
  .prism-plane :deep([data-depth="hint"]) { --depth: 25; }
  .prism-plane :deep([data-depth="meter"]) { --depth: 28; }
  .prism-plane :deep([data-depth="icon"]) { --depth: 33; }
  .prism-plane :deep([data-depth="near"]) { --depth: 40; }
  .prism-plane.lit { --drift-x: var(--dx); --drift-y: var(--dy); }
  .prism-plane.lit :deep([data-depth]),
  .is-reading:not(.is-static):focus-visible .prism-plane :deep([data-depth]) {
    transform: translate3d(calc(var(--drift-x, 0px) * var(--depth) * .013),
      calc((var(--drift-y, 0px) * .006 - .08px) * var(--depth)), calc(var(--depth) * 1px));
    transition-duration: .18s;
  }
  .prism-plane :deep([data-depth="focal"]) {
    white-space: nowrap;
    transition: transform .42s var(--ease-tide), text-shadow .3s ease;
  }
  .prism-plane.lit :deep([data-depth="focal"]) {
    transform: perspective(840px) translateZ(48px);
    text-shadow: 0 2px 4px color-mix(in srgb, var(--ink) 18%, transparent);
  }
  .is-reading:not(.is-static):focus-visible .prism-plane:not(.lit) {
    transform: perspective(1050px) translateY(-3px);
    box-shadow: 0 12px 25px -13px #225ca565;
  }
}
@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .prism-plane.lit {
    transform: perspective(var(--prism-lens)) translateY(var(--rise, -2px)) rotateX(var(--pitch)) rotateY(var(--yaw)) translateZ(5px) scale(1.008);
    box-shadow: calc(-.65 * var(--dx)) calc(12px - var(--dy)) 30px -12px #092f5970;
    transition-duration: .14s;
  }
  .laminate { display: block; transform: translateZ(1px); position: absolute; pointer-events: none; inset: 0; overflow: hidden; border-radius: inherit; opacity: 0; transition: opacity .36s; }
  .lit .laminate { opacity: 1; transition-duration: .15s; }
  .is-reading .prism-plane.lit { --rise: -4px; transition-duration: .14s; }
  .is-round .prism-plane.lit { --rise: 0px; box-shadow: none; }
  .is-reading .laminate { background: radial-gradient(ellipse 72% 95% at var(--prism-x) var(--prism-y), #70bcff20, transparent); }
  .laminate i { position: absolute; }
  @supports (mask-composite: exclude) {
    .laminate .rim {
      inset: 0; border-radius: inherit; padding: 1.5px;
      background: radial-gradient(ellipse 42% 65% at var(--prism-x) var(--prism-y), #fff, var(--solar-light) 19%, #7fd5ff 53%, transparent 92%);
      mask: linear-gradient(black 0 0) content-box, linear-gradient(black 0 0);
      mask-composite: exclude;
    }
  }
  .laminate .comet { display: none; }
  @supports (offset-path: inset(1px round 12px)) {
    .lit .laminate .comet {
      display: block; inset: 0 auto auto 0; width: min(28%, 7.5rem); height: 2px;
      offset-path: inset(1px round var(--prism-radius, calc(var(--panel-radius) - .25rem)));
      background: linear-gradient(90deg, transparent, #6bc4ff 45%, #fff4ce 78%, var(--solar) 86%, transparent);
      filter: drop-shadow(0 0 3px #7fcaff); opacity: 0;
      animation: prism-orbit 1.65s cubic-bezier(.22,.6,.42,1) both;
    }
    @keyframes prism-orbit {
      from { offset-distance: 0%; opacity: 0; }
      8%, 75% { opacity: 1; }
      to { offset-distance: 100%; opacity: 0; }
    }
  }
}
</style>
