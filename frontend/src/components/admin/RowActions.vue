<template>
  <button ref="anchor" type="button" class="action-trigger btn btn-secondary btn-sm gap-1" :aria-label="`${t('common.actions')} · ${label}`"
    :aria-expanded="opened" :aria-controls="panelId" @click.stop="opened ? close(true) : open()"
    @keydown.down.prevent="open(1)" @keydown.up.prevent="open(-1)">
    {{ t('common.actions') }}<Icon name="chevronDown" size="xs" aria-hidden="true" />
  </button>
  <Teleport to="body" :disabled="!opened">
    <div v-show="opened" :id="panelId" ref="panel" class="row-actions" role="group" tabindex="-1" :aria-label="label"
      @keydown.esc.stop.prevent="close(true)" @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)"
      @keydown.home.prevent="focusItem(buttons()[0])" @keydown.end.prevent="focusItem(buttons().at(-1))"
      @keydown.tab="close(true)" @click.capture="choose" @focusin="track($event.target)"
      @pointerover="track($event.target)" @pointerleave="restoreTrack">
      <div class="target"><span :title="label">{{ label }}</span></div>
      <slot />
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onUpdated, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ label: string }>()
const { t } = useI18n()
const anchor = ref<HTMLButtonElement>()
const panel = ref<HTMLElement>()
const panelId = useId()
const opened = ref(false)
const enabled = 'button:not(:disabled):not([aria-disabled=true]):not([hidden])'
const buttons = () => Array.from(panel.value?.querySelectorAll<HTMLButtonElement>(enabled) ?? [])
function restoreTrack() { track(document.activeElement) }

watch(() => props.label, () => { if (opened.value) close(true) })

function track(target: EventTarget | null) {
  const menu = panel.value
  if (!menu) return
  const item = target instanceof Element ? target.closest<HTMLButtonElement>(enabled) : null
  if (!item || !menu.contains(item) || item.hasAttribute('data-danger')) {
    menu.removeAttribute('data-tracking')
    return
  }
  menu.style.setProperty('--action-top', `${item.offsetTop}px`)
  menu.style.setProperty('--action-height', `${item.offsetHeight}px`)
  menu.dataset.tracking = ''
}

function position() {
  if (!anchor.value || !panel.value) return
  const rect = anchor.value.getBoundingClientRect()
  const menu = panel.value
  const gap = 5
  const above = rect.top - 8 - gap
  const below = window.innerHeight - rect.bottom - 8 - gap
  menu.style.setProperty('--row-space', `${Math.max(above, below)}px`)
  const down = below >= menu.offsetHeight || below >= above
  const top = down ? rect.bottom + gap : rect.top - menu.offsetHeight - gap
  const left = Math.max(8, Math.min(rect.right - menu.offsetWidth, window.innerWidth - menu.offsetWidth - 8))
  menu.dataset.side = down ? 'bottom' : 'top'
  menu.style.setProperty('--pivot', `${Math.min(menu.offsetWidth, Math.max(0, rect.left + rect.width / 2 - left))}px`)
  menu.style.left = `${left}px`
  menu.style.top = `${Math.max(8, Math.min(top, window.innerHeight - menu.offsetHeight - 8))}px`
  revealFocus()
  track(document.activeElement)
}
function revealFocus() {
  const menu = panel.value
  const item = document.activeElement
  if (!(item instanceof HTMLButtonElement) || !menu?.contains(item)) return
  const bottom = item.offsetTop + item.offsetHeight
  if (item.offsetTop < menu.scrollTop) menu.scrollTop = item.offsetTop
  else if (bottom > menu.scrollTop + menu.clientHeight) menu.scrollTop = bottom - menu.clientHeight
}
function move(delta: number) {
  const items = buttons()
  if (!delta) return focusItem(items.find(item => !item.hasAttribute('data-danger')))
  const current = items.indexOf(document.activeElement as HTMLButtonElement)
  const item = current < 0
    ? items[delta < 0 ? items.length - 1 : 0]
    : items[(current + delta + items.length) % items.length]
  focusItem(item)
}
function focusItem(item?: HTMLButtonElement) {
  const target = item ?? panel.value
  target?.focus({ preventScroll: true })
  revealFocus()
}
function outside(event: Event) {
  if (!panel.value?.contains(event.target as Node) && !anchor.value?.contains(event.target as Node)) close()
}
function choose(event: MouseEvent) {
  const item = (event.target as Element).closest('button')
  if (!item) return
  if (item.matches(enabled)) close(true)
  else {
    event.preventDefault()
    event.stopPropagation()
  }
}
function close(restore = false) {
  opened.value = false
  panel.value?.removeAttribute('data-tracking')
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('scroll', outside, true)
  window.removeEventListener('resize', position)
  if (restore) anchor.value?.focus({ preventScroll: true })
}
async function open(direction = 0) {
  opened.value = true
  await nextTick()
  if (!opened.value || !panel.value) return
  position()
  panel.value.scrollTop = 0
  move(direction)
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('scroll', outside, true)
  window.addEventListener('resize', position)
}
onUpdated(() => {
  if (!opened.value || !panel.value) return
  const active = document.activeElement
  if (active === document.body || (active instanceof HTMLButtonElement && panel.value.contains(active) && !active.matches(enabled))) {
    focusItem()
  }
  position()
})
onBeforeUnmount(() => close())
</script>

<style scoped>
.action-trigger[aria-expanded=true] { color:var(--link); background:var(--well); box-shadow:inset 0 0 0 1px var(--link); }
.action-trigger[aria-expanded=true] :deep(svg) { rotate:180deg; }
.row-actions {
  position:fixed; z-index:45; isolation:isolate; padding:.375rem; width:min(15rem, calc(100vw - 1rem));
  max-height:min(calc(100dvh - 1rem), max(4rem, var(--row-space, 100dvh))); overflow:auto; overscroll-behavior:contain;
  color:var(--ink); background:var(--panel); border:1px solid var(--line); border-radius:14px;
  box-shadow:0 2px 5px #071a3412, 0 18px 50px -12px #03152c55; transform-origin:var(--pivot, 85%) 0;
}
.row-actions[data-side=top] { transform-origin:var(--pivot, 85%) 100%; }
.target { display:flex; gap:.5rem; align-items:center; padding:.48rem .75rem .65rem; color:var(--muted); font-size:.78rem; font-weight:550; }
.target::before { content:''; flex:0 0 .45rem; height:.45rem; background:var(--link); border-radius:50%; box-shadow:0 0 0 3px var(--well); }
.target span { overflow-wrap:anywhere; display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden; }
.row-actions::before {
  content:''; position:absolute; z-index:-1; pointer-events:none; top:0; inset-inline:.375rem; height:var(--action-height, 0px);
  transform:translateY(var(--action-top, 0px)); border-radius:.55rem; background:var(--well); box-shadow:inset 3px 0 var(--link); opacity:0;
}
.row-actions[data-tracking]::before { opacity:1; }
.row-actions :slotted(button) {
  display:flex; align-items:center; flex-direction:row; justify-content:flex-start; gap:.6rem; padding:.6rem .75rem;
  width:100%; min-height:2.5rem; text-align:start; white-space:normal; overflow-wrap:anywhere; border-radius:.55rem;
}
.row-actions :slotted(button:enabled:not([data-danger]):hover) { color:var(--link); background:transparent; }
.row-actions :slotted(button:focus-visible) { outline:2px solid var(--focus); outline-offset:-2px; }
.row-actions :slotted(button[data-danger]) { margin-top:.28rem; border-top:1px solid var(--line); color:#b42332; }
.row-actions :slotted(button[data-danger]:enabled:is(:focus-visible,:hover)) { background:color-mix(in srgb, currentColor 9%, var(--panel)); }
.row-actions :slotted(button:is(:disabled,[aria-disabled=true])) { cursor:not-allowed; opacity:.55; }
:global(.dark .row-actions button[data-danger]) { color:#fda4af; }
@media (pointer:coarse) { .action-trigger, .row-actions :slotted(button) { min-height:2.75rem; } }
@media (prefers-reduced-motion:no-preference) {
  .action-trigger :deep(svg) { transition:rotate .23s var(--ease-tide); }
  .row-actions { animation:reveal .18s var(--ease-tide); }
  .row-actions[data-tracking]::before { transition:transform .17s var(--ease-tide), height .17s var(--ease-tide), opacity .12s; }
  @keyframes reveal { from { opacity:.15; transform:scale(.94); } }
}
@media (forced-colors:active) { .row-actions :slotted(button:focus-visible) { outline-color:Highlight; } }
</style>
