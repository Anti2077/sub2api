<template>
  <section class="token-sea" data-space :aria-label="heading" @keydown.esc="pinned = null; preview = null">
    <svg class="halo" viewBox="0 0 270 170" fill="none" aria-hidden="true">
      <defs>
        <radialGradient :id="`${crestId}-rim`" cx=".28" cy=".3" r=".72">
          <stop stop-color="#83d8ff" stop-opacity=".24" /><stop offset="1" stop-color="#79beff" stop-opacity="0" />
        </radialGradient>
        <pattern :id="`${crestId}-pixels`" width="5" height="5" patternUnits="userSpaceOnUse"><circle cx="2" cy="2" r=".89" fill="#bdeaff" /></pattern>
      </defs>
      <circle cx="170" cy="80" r="63" :fill="`url(#${crestId}-rim)`" />
      <circle cx="170" cy="80" r="62" :fill="`url(#${crestId}-pixels)`" opacity=".28" />
      <ellipse cx="170" cy="80" rx="118" ry="29" transform="rotate(-16 170 80)" stroke="#a7dcff" stroke-opacity=".35" />
      <circle cx="91" cy="78" r="2.5" fill="#ffdc8f" />
      <path d="M57 42h9m-4.5 4.5v-9 M229 125h6m-3 3v-6" stroke="#d9f6ff" />
    </svg>
    <header data-space>
      <h2 data-space>
        <Icon data-depth="icon" name="cube" size="sm" aria-hidden="true" />
        <span data-depth="label">{{ heading }}</span>
      </h2>
      <div class="scope" data-space role="group" :aria-label="t('dashboard.timeRange')">
        <button v-for="option in periods" :key="option" type="button" :aria-pressed="period === option"
          :data-depth="period === option ? 'detail' : 'base'"
          @click="period = option; pinned = null; preview = null">{{ t(option === 'today' ? 'dashboard.waveToday' : 'dashboard.waveTotal') }}</button>
      </div>
    </header>
    <p class="volume" data-depth="near" data-testid="token-volume"><span :key="total" class="tide-reading">{{ total != null && Number.isFinite(total) ? total.toLocaleString() : '—' }}</span></p>
    <div v-if="complete" class="legend" role="group" :aria-label="heading" data-space>
      <button v-for="layer in layers" :key="layer.key" type="button" :style="{ '--swatch': layer.color }" :disabled="!layer.value" data-space
        :aria-pressed="layer.key === pinned" :class="{ lit: highlight === layer.key }"
        @mouseenter="preview = layer.value ? layer.key : null" @mouseleave="preview = null"
        @focus="preview = layer.key" @blur="preview = null"
        @click="pinned = pinned === layer.key ? null : layer.key; preview = null">
        <span class="label" data-space data-depth="label">{{ t(`dashboard.${layer.key}`) }} <span data-depth="base">{{ percentage(layer.value) }}</span></span>
        <strong data-depth="meter">{{ layer.value.toLocaleString() }}</strong>
      </button>
    </div>
    <p v-else-if="stats" class="notice" data-depth="middle">{{ t('dashboard.waveUnavailable') }}</p>
    <svg v-if="complete && total" class="waves" data-depth="base" viewBox="0 0 600 100" preserveAspectRatio="none" aria-hidden="true">
      <g class="current">
        <defs>
          <path :id="crestId" :d="crest" />
          <linearGradient v-for="layer in visibleLayers" :id="`${crestId}-${layer.key}`" :key="layer.key">
            <stop :stop-color="layer.shade" /><stop offset=".55" :stop-color="layer.color" /><stop offset="1" :stop-color="layer.shade" />
          </linearGradient>
        </defs>
        <path v-for="layer in visibleLayers" :key="layer.key" :data-layer="layer.key"
          :d="`${crest} V100 H-100 Z`" :fill="`url(#${crestId}-${layer.key})`" :class="{ dim: highlight && highlight !== layer.key }"
          :style="{ transform: `scaleY(${layer.height})` }"
          @mouseenter="preview = layer.key" @mouseleave="preview = null" />
        <text class="signal" dy="-7" :key="period" pointer-events="none">
          <textPath :href="`#${crestId}`">{{ ' +: · · = % # :: * &gt; &gt; . '.repeat(7) }}</textPath>
        </text>
      </g>
    </svg>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UserDashboardStats } from '@/api/usage'

const props = defineProps<{ stats: UserDashboardStats | null }>()
const { t } = useI18n()
const periods = ['today', 'total'] as const
const period = ref<typeof periods[number]>('today')
const pinned = ref<string | null>(null)
const preview = ref<string | null>(null)
const highlight = computed(() => preview.value ?? pinned.value)
watch(() => props.stats, () => { pinned.value = null; preview.value = null })
const crestId = `token-crest-${useId()}`
const crest = 'M-100 69 C60 7 138 108 296 56 S463 8 551 33 S660 67 700 48'
const heading = computed(() => t(period.value === 'today' ? 'dashboard.todayTokens' : 'dashboard.totalTokens'))
const total = computed(() => props.stats?.[`${period.value}_tokens`])
const layers = computed(() => {
  const stats = props.stats
  const scope = period.value
  if (!stats) return []
  return [
    { key: 'input', color: '#84caff', shade: '#347cd6', value: stats[`${scope}_input_tokens`] },
    { key: 'output', color: '#92e9df', shade: '#23acb0', value: stats[`${scope}_output_tokens`] },
    { key: 'cache', color: '#ffe3ac', shade: '#f2a352', value: stats[`${scope}_cache_creation_tokens`] + stats[`${scope}_cache_read_tokens`] },
  ]
})
const complete = computed(() => layers.value.length > 0 &&
  layers.value.every(layer => Number.isFinite(layer.value) && layer.value >= 0) &&
  layers.value.reduce((sum, layer) => sum + layer.value, 0) === total.value)
const visibleLayers = computed(() => {
  const count = total.value
  if (!count || !complete.value) return []
  let remaining = count
  return layers.value.filter(layer => layer.value > 0).map(layer => {
    const height = remaining / count
    remaining -= layer.value
    return { ...layer, height }
  })
})
function percentage(value: number) {
  if (!total.value) return '—'
  const share = value / total.value * 100
  return share > 0 && share < .1 ? '<0.1%' : `${Number(share.toFixed(1))}%`
}
</script>

<style scoped>
.token-sea {
  position: relative; min-width: 0; overflow: clip; color: #fff;
  border-radius: calc(var(--panel-radius) - .25rem);
  padding: 1rem clamp(1rem, 2cqi, 1.6rem) 5.2rem;
  background: radial-gradient(ellipse at 87% 0%, #226cb9, transparent 61%), linear-gradient(110deg, #102949, #164c80);
}
:global(html.dark .token-sea) { background: radial-gradient(ellipse at 88% 3%, #194b85, transparent 62%), linear-gradient(115deg, #0d1e38, #123258); }
.halo { position: absolute; right: -6%; width: min(63%, 18rem); top: -.5rem; opacity: .8; pointer-events: none; mask-image: linear-gradient(black 45%, transparent 84%); }
header, h2, .scope { display: flex; align-items: center; }
header { position: relative; z-index: 2; justify-content: space-between; gap: .375rem; flex-wrap: wrap; }
h2 { gap: .45rem; font-size: .9rem; font-weight: 570; }
.scope { background: #091f3a5e; padding: 3px; border-radius: 2rem; }
.scope button { min-height: 2rem; padding-inline: .75rem; border-radius: 2rem; color: #e2f1fc; font-size: .8rem; }
.scope button[aria-pressed=true] { background: #e1f2f2; color: #173755; font-weight: 650; }
.scope button:hover { box-shadow: inset 0 0 0 1px #bce3e7; }
.scope button:focus-visible { outline: 2px solid #fff !important; outline-offset: 1px !important; }
.volume { position: relative; font-size: clamp(1.9rem, 4.1cqi, 3.35rem); font-weight: 630; line-height: 1.13; letter-spacing: -.035em; overflow-wrap: anywhere; margin: .3rem 0 .875rem; }
.legend { position: relative; display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); gap: .5rem; }
.legend button { border-radius: .55rem; min-height: 2.75rem; text-align: left; position: relative; }
.legend button:focus-visible { outline: 2px solid white !important; outline-offset: 3px !important; }
.legend button.lit, .legend button[aria-pressed=true] { box-shadow: 0 0 0 5px #051e3c55; background: #051e3c55; }
.legend .label, .notice { display: block; font-size: .78rem; color: #e6f1fa; }
.legend .label::before { content: ''; display: inline-block; width: .49rem; height: .49rem; margin-right: .3rem; border-radius: 50%; background: var(--swatch); }
.legend .label span { display: inline-block; margin-left: .18rem; }
.legend strong { display: block; margin-top: .15rem; font-size: clamp(.86rem, 1.4cqi, 1.08rem); font-weight: 610; overflow-wrap: anywhere; }
.legend .lit strong { color: var(--swatch); }
.waves { position: absolute; bottom: 0; left: 0; width: 100%; height: 5.1rem; }
.signal { font: 600 10px/1 monospace; fill: #c5e7ff; opacity: .64; letter-spacing: 1px; user-select: none; }
.legend .lit .label::before { box-shadow: 0 0 0 3px #ffffff28, 0 0 10px var(--swatch); }
[data-layer] { transform-origin: 0 100%; }
.dim { filter: brightness(.73); }
@media (pointer: coarse) { .scope button { min-height: 2.75rem; } }
@media (prefers-reduced-motion: no-preference) {
  [data-layer] { transition: transform .7s var(--ease-tide), filter .25s; }
  .current { animation: tidal-flow 4.5s var(--ease-tide) both; }
  .legend button { transition: background-color .22s, box-shadow .22s; }
  .halo { transition: translate .52s var(--ease-tide); }
  .token-sea:hover .halo { translate: calc(var(--drift-x, 0px) * -.65) calc(var(--drift-y, 0px) * -.65); }
  .signal { animation: signal-drift 2.4s var(--ease-tide) both; }
  .token-sea:focus-within .signal, .token-sea:hover .signal { fill: var(--solar-light); opacity: .95; }
  @keyframes tidal-flow { from { transform: translateX(-7%); } to { transform: translateX(0); } }
  @keyframes signal-drift { from { transform: translateX(-30px); opacity: 0; } to { transform: translateX(0); } }
  @media (hover: hover) and (pointer: fine) and (forced-colors: none) {
    .token-sea .waves[data-depth] {
      bottom: -3px; width: calc(100% + 48px); left: -24px;
      transition: translate .55s var(--ease-tide), transform .42s var(--ease-tide);
      translate: calc(var(--drift-x, 0px) * -1.5) 0;
    }
  }
}
</style>
