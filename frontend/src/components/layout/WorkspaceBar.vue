<template>
  <nav id="app-navigation" ref="bar" v-tide-track class="tide-bar" :aria-label="t('nav.primary')"
    @keydown.esc="dismiss(true)" @focusout="leave">
    <router-link :to="home" class="brand" :title="siteName" :aria-label="siteName || t('nav.dashboard')" @click="choose(home)">
      <BrandWordmark v-if="usesWordmark(siteName, logo)" :name="siteName" />
      <template v-else>
        <img v-if="logo" :src="logo" alt="" width="32" height="32" />
        <span class="brand-label">{{ siteName }}</span>
      </template>
    </router-link>
    <router-link v-for="item in shortcuts" :key="item.path" :to="item.path" class="entry"
      :id="tourIds?.[item.path]" :class="{ selected: isActive(item.path) }" :data-tour="item.path === '/keys' ? 'sidebar-my-keys' : undefined"
      @click="choose(item.path)">
      <component :is="item.icon" class="glyph" aria-hidden="true" />{{ item.label }}
    </router-link>
    <div v-for="group in groups" :key="group.id" class="cluster" :class="group.id">
      <button type="button" class="entry" :class="{ selected: group.id !== 'search' && group.links.some(item => isActive(item.path)) }"
        :id="admin && group.id === 'billing' ? tourIds?.['/admin/redeem'] : undefined"
        :aria-label="group.title" :aria-expanded="opened === group.id" :aria-controls="`tide-${group.id}`"
        @click="toggle(group.id, $event)" @keydown.down.prevent="show(group.id, $event)" @keydown.up.prevent="show(group.id, $event, true)">
        <Icon v-if="group.id === 'search'" name="search" size="md" aria-hidden="true" />
        <template v-else>{{ group.title }}<Icon class="caret" name="chevronDown" size="sm" aria-hidden="true" /></template>
      </button>
      <div v-show="opened === group.id" :id="`tide-${group.id}`" class="tray" @keydown="step">
        <div v-if="group.id === 'search'" class="finder">
          <input ref="fields" v-model="query" class="tide-halo" :aria-label="group.title" :placeholder="group.title" autocomplete="off"
            @keydown.enter="openFirst" />
          <button v-if="query" type="button" :aria-label="t('common.clear')" @click="clearSearch">×</button>
          <p v-if="!group.links.length" role="status">{{ t('nav.noEntry') }}</p>
        </div>
        <router-link v-for="item in group.links" :key="item.path" class="choice"
          :data-tour="group.id !== 'search' && item.path === '/keys' ? 'sidebar-my-keys' : undefined"
          :to="item.path === '/model-plaza' ? { path: item.path, query: { embedded: '1' } } : item.path"
          :class="{ 'is-current': isActive(item.path) }" :aria-current="isActive(item.path) ? 'page' : undefined"
          @click="choose(item.path)">
          <span v-if="item.iconSvg" class="glyph" aria-hidden="true" v-html="sanitizeSvg(item.iconSvg)"></span>
          <component v-else-if="item.icon" :is="item.icon" class="glyph" aria-hidden="true" />
          <Icon v-else name="book" aria-hidden="true" />
          {{ item.label }}
        </router-link>
      </div>
    </div>
    <button type="button" class="entry" :title="themeAction" :aria-label="themeAction" @click="dismiss(); emit('theme')">
      <Icon :name="dark ? 'sun' : 'moon'" aria-hidden="true" />
    </button>
  </nav>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { vTideTrack } from '@/components/common/tideTrack'
import { usesWordmark } from '@/utils/branding'
import { sanitizeSvg } from '@/utils/sanitize'

interface Entry { path: string; label: string; icon: unknown; iconSvg?: string }
const props = defineProps<{
  items: Entry[]
  admin?: boolean
  tourIds?: Record<string, string>
  siteName: string
  logo: string
  isActive: (path: string) => boolean
  themeAction: string
  dark: boolean
}>()
const emit = defineEmits<{ navigate: [path: string]; theme: [] }>()
const { t } = useI18n()
const route = useRoute()
const bar = ref<HTMLElement>()
const opened = ref('')
const query = ref('')
const fields = ref<HTMLInputElement[]>([])
let trigger: HTMLElement | null = null
const direct = ['/dashboard', '/keys', '/usage']
const services = ['/model-plaza', '/available-channels', '/monitor', '/batch-image', '/settings/mcp']
const billing = ['/purchase', '/orders', '/subscriptions', '/cards', '/affiliate']
const known = new Set([...direct, ...services, ...billing])
function ordered(paths: string[]) {
  return paths.flatMap(path => props.items.filter(item => item.path === path))
}
const home = computed(() => props.admin ? '/admin/dashboard' : '/dashboard')
const adminDirect = ['/admin/dashboard', '/admin/accounts', '/admin/users', '/admin/groups']
const finance = /^\/admin\/(orders|subscriptions|operating-ledger|redeem|promo-codes|affiliates|incentives|reward-cards)(\/|$)/
const shortcuts = computed(() => ordered(props.admin ? adminDirect : direct))
const groups = computed(() => {
  const term = query.value.trim().toLowerCase()
  const remaining = props.items.filter(item => !adminDirect.includes(item.path))
  const clusters = props.admin ? [
    { id: 'models', title: t('admin.workbench.operations'), links: remaining.filter(item => (item.path.startsWith('/admin/') || item.path.startsWith('/custom/')) && !finance.test(item.path)) },
    { id: 'billing', title: t('admin.workbench.business'), links: remaining.filter(item => finance.test(item.path)) },
    { id: 'more', title: t('nav.myAccount'), links: remaining.filter(item => !item.path.startsWith('/admin/') && !item.path.startsWith('/custom/')) },
  ] : [
    { id: 'models', title: t('nav.modelTools'), links: ordered(services) },
    { id: 'billing', title: t('nav.billingTools'), links: ordered(billing) },
    { id: 'more', title: t('common.more'), links: props.items.filter(item => !known.has(item.path)) },
  ]
  return [
    ...clusters,
    { id: 'search', title: t('nav.findEntry'), links: opened.value === 'search'
      ? props.items.filter(item => `${item.label} ${item.path}`.toLowerCase().includes(term)) : [] }
  ].filter(group => group.links.length || group.id === 'search')
})

function dismiss(restore = false) {
  if (!opened.value) return
  opened.value = ''
  query.value = ''
  if (restore) trigger?.focus()
  trigger = null
}
function choose(path: string) {
  dismiss()
  emit('navigate', path)
}
function clearSearch() {
  query.value = ''
  fields.value[0]?.focus()
}
function links() {
  return Array.from(bar.value?.querySelectorAll<HTMLAnchorElement>(`#tide-${opened.value} a`) ?? [])
}
async function show(id: string, event: Event, last = false) {
  trigger = event.currentTarget as HTMLElement
  query.value = ''
  opened.value = id
  await nextTick()
  if (opened.value !== id) return
  if (id === 'search') fields.value[0]?.focus()
  else {
    const choices = links()
    choices[last ? choices.length - 1 : 0]?.focus()
  }
}
function toggle(id: string, event: Event) {
  if (opened.value === id) dismiss(true)
  else void show(id, event)
}
function step(event: KeyboardEvent) {
  if (event.isComposing || !['ArrowDown', 'ArrowUp'].includes(event.key)) return
  const choices = links()
  if (!choices.length) return
  event.preventDefault()
  const current = choices.indexOf(document.activeElement as HTMLAnchorElement)
  const direction = event.key === 'ArrowDown' ? 1 : -1
  if (opened.value === 'search' && current === 0 && direction < 0) fields.value[0]?.focus()
  else choices[(Math.max(current, direction > 0 ? -1 : 0) + direction + choices.length) % choices.length]?.focus()
}
function openFirst(event: KeyboardEvent) {
  if (!event.isComposing) links()[0]?.click()
}
function leave(event: FocusEvent) {
  if (event.relatedTarget && !bar.value?.querySelector('.entry[aria-expanded="true"]')?.parentElement?.contains(event.relatedTarget as Node)) dismiss()
}
function outside(event: PointerEvent) {
  if (!bar.value?.contains(event.target as Node)) dismiss()
}
watch(() => route.fullPath, () => dismiss())
watch(groups, current => { if (!current.some(group => group.id === opened.value)) dismiss() })
onMounted(() => document.addEventListener('pointerdown', outside))
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))
</script>

<style scoped>
.tide-bar {
  position: sticky; top: 0; z-index: 36; display: flex; align-items: center; gap: clamp(.25rem, .7vw, .875rem);
  padding: .6rem clamp(1rem, 2.35vw, 3rem); min-height: 4rem; background: var(--panel); color: var(--ink);
  border-bottom: 1px solid var(--line); box-shadow: 0 4px 18px #163a6009; font-size: .9rem;
}
.brand, .entry, .choice { display: flex; align-items: center; gap: .5rem; min-height: 2.65rem; border-radius: var(--control-radius); }
.brand { min-width: 2rem; margin-right: clamp(.25rem, 2vw, 2.25rem); font-weight: 720; font-size: 1rem; }
.brand-label { max-width: 14vw; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.brand img, .glyph { flex: none; }
.entry { position: relative; padding: 0 clamp(.45rem, .9vw, .9rem); font-weight: 570; white-space: nowrap; transition: background .18s, color .18s; }
.tide-bar:not([data-tracked]) .entry.selected::after { content: ''; position: absolute; bottom: -.65rem; inset-inline: .6rem; height: 3px; border-radius: 3px; background: var(--ocean); }
.tide-bar[data-tracked]::before {
  content: ''; pointer-events: none; position: absolute; bottom: -1px; left: 0; height: 3px;
  width: calc(var(--track-width) - 1.2rem); transform: translateX(calc(var(--track-x) + .6rem));
  background: linear-gradient(90deg, var(--ocean), var(--swell) 68%, var(--solar));
  border-radius: 3px; box-shadow: 0 -3px 10px #398aff42;
}
.cluster { position: relative; }
.search { margin-left: auto; }
.caret { transition: transform .24s var(--ease-tide); }
[aria-expanded=true] .caret { transform: rotate(180deg); }
.tray { position: absolute; top: calc(100% + .65rem); right: 0; min-width: 15rem; width: max-content; max-width: 22rem;
  max-height: min(64vh, 31rem); overflow: auto; overscroll-behavior: contain; padding: .45rem; border-radius: var(--panel-radius);
  border: 1px solid var(--line); background: var(--panel); box-shadow: 0 18px 48px #122f5029; transform-origin: top right; }
.models .tray { left: 0; right: auto; transform-origin: top left; }
.choice { padding: .55rem .8rem; gap: .8rem; overflow-wrap: anywhere; }
.glyph, .glyph :deep(svg) { width: 1.2rem; height: 1.2rem; }
.choice .glyph { color: var(--link); }
.entry:hover, .entry[aria-expanded=true], .entry.selected, .choice:hover, .choice.is-current { background: var(--well); color: var(--link); }
.choice.is-current { font-weight: 650; }
.tide-bar :focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
.finder { position: sticky; top: -.45rem; z-index: 1; background: var(--panel); padding: .3rem .15rem .5rem; }
.finder input { width: 19rem; padding: .6rem 2rem .6rem .8rem; border: 1px solid var(--field-line); border-radius: var(--control-radius); background: var(--well); }
.finder button { position: absolute; right: .35rem; width: 2rem; height: 2.6rem; font-size: 1.25rem; }
.finder p { padding: .8rem; color: var(--muted); }
@media (max-width: 1199px) { .brand-label { display: none; } .brand { --brand-width: 8.5rem; } .entry { padding-inline: .52rem; } }
@media (prefers-reduced-motion: no-preference) {
  .tide-bar::before { transition: transform .34s var(--ease-tide), width .3s var(--ease-tide); }
  .tray { animation: roll-in .26s var(--ease-tide); }
  .cluster:not(.search) .choice:nth-child(-n+6) { animation: unfurl .26s var(--ease-tide) backwards; }
  .choice:nth-child(2) { --delay: 25ms; }
  .choice:nth-child(3) { --delay: 50ms; }
  .choice:nth-child(n+4) { --delay: 75ms; }
  .cluster:not(.search) .tray .choice:nth-child(-n+6) { animation-delay: var(--delay, 0ms); }
  .choice .glyph { transition: transform .24s var(--ease-tide); }
  .choice:is(:hover,:focus-visible) .glyph { transform: translateX(2px) scale(1.13); }
  @keyframes roll-in { from { opacity: .45; transform: perspective(650px) translateY(-8px) rotateX(-10deg) scale(.97); } }
  @keyframes unfurl { from { opacity: .45; transform: translateY(-5px); } }
}
@media (prefers-reduced-motion: reduce) {
  .entry, .caret { transition: none; }
}
</style>
