<template>
  <figure v-if="selected" class="lens tide-number" :data-unit="metric" @keydown.esc="baselineIndex = null">
    <figcaption>
      <UsageMetricSwitch v-model="metric" />
      <button v-if="points.length > 1" type="button" class="pin" :aria-pressed="base != null"
        :disabled="!base && !Number.isFinite(selected[metric])" @click="toggleBase">
        <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
          <path d="M5 3h10M7 3v5l-3 4h12l-3-4V3M10 12v6" stroke-linecap="round" stroke-linejoin="round" />
        </svg>{{ t(base ? 'dashboard.lens.clear' : 'dashboard.lens.pin') }}
      </button>
    </figcaption>
    <div class="readout">
      <strong data-testid="lens-value">{{ reading(selected[metric], metric, !!base) }} <small>{{ unit }}</small></strong>
      <div class="scrub">
        <button v-if="points.length > 1" type="button" :aria-label="t('dashboard.lens.previous')" :disabled="index === 0" @click="index--">
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m10 3-5 5 5 5" /></svg>
        </button>
        <time>{{ selected.date }}</time>
        <button v-if="points.length > 1" type="button" :aria-label="t('dashboard.lens.next')" :disabled="index === points.length - 1" @click="index++">
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
        </button>
      </div>
    </div>
    <div class="plot" :style="{ '--cursor': `${cursor.left / 5}%` }"
      @pointermove="inspect" @pointerdown="start" @pointerup="end" @pointercancel="end" @lostpointercapture="end">
      <svg viewBox="0 0 500 160" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient :id="gradient" x1="0" x2="0" y1="0" y2="1">
            <stop stop-color="var(--signal)" stop-opacity=".32" />
            <stop offset="1" stop-color="var(--signal)" stop-opacity=".015" />
          </linearGradient>
        </defs>
        <path d="M0 12H500 M0 46H500 M0 80H500 M0 114H500" stroke="var(--line)" stroke-dasharray="2 5" />
        <path :d="`M0 ${plot.baseline}H500`" stroke="var(--line)" />
        <path v-if="plot.area" :d="plot.area" :fill="`url(#${gradient})`" />
        <path v-if="plot.line" :key="metric" class="curve" :d="plot.line" pathLength="1" stroke-width="2.5" fill="none"
          stroke="var(--signal)" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke" />
        <path v-if="anchor" :d="`M${anchor.left} 5V150`" stroke="var(--muted)" stroke-dasharray="4 4" />
      </svg>
      <span v-for="position in dots" :key="position" aria-hidden="true" class="sample" :style="location(position)" />
      <span v-if="anchor && baselineIndex != null && anchor.top !== null" aria-hidden="true" class="anchor" :style="location(baselineIndex)" />
      <span aria-hidden="true" class="beam" />
      <span v-if="cursor.top !== null" aria-hidden="true" class="marker" :style="location(index)" />
      <input v-if="points.length > 1" ref="slider" v-model.number="index" type="range" min="0" :max="points.length - 1"
        :aria-label="t('dashboard.lens.focus')" :aria-valuetext="spokenValue" />
    </div>
    <div class="extent"><span>{{ points[0].date }}</span><span v-if="points.length > 1">{{ points[points.length - 1].date }}</span></div>
    <div v-if="base" class="comparison">
      <span>{{ t('dashboard.lens.base') }} · {{ base.date }} <b>{{ reading(base[metric], metric, true) }}</b></span>
      <strong data-testid="lens-difference">{{ deltaText }}</strong>
    </div>
    <dl class="details">
      <div v-for="item in breakdown" :key="item.key">
        <dt>{{ t(item.label) }}</dt>
        <dd>{{ reading(selected[item.key], item.format) }}</dd>
      </div>
    </dl>
  </figure>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { TrendDataPoint } from '@/types'
import { buildPlot, difference, reading, type UsageMetric } from './usageLens'
import UsageMetricSwitch from './UsageMetricSwitch.vue'

const props = defineProps<{ points: TrendDataPoint[] }>()
const metric = defineModel<UsageMetric>('metric', { default: 'total_tokens' })
const { t } = useI18n()
const gradient = `usage-lens-${useId()}`
const slider = ref<HTMLInputElement>()
const index = ref(0)
const baselineIndex = ref<number | null>(null)
let pointer: number | null = null

watch([() => props.points, () => props.points.length], () => {
  index.value = Math.max(0, props.points.length - 1)
  baselineIndex.value = null
  pointer = null
}, { immediate: true })

const fields = [
  { key: 'total_tokens', format: 'total_tokens', label: 'dashboard.tokens' },
  { key: 'requests', format: 'requests', label: 'dashboard.requests' },
  { key: 'actual_cost', format: 'actual_cost', label: 'dashboard.actual' },
  { key: 'cost', format: 'actual_cost', label: 'dashboard.standard' },
] as const
const breakdown = computed(() => fields.filter(item => item.key !== metric.value))
const unit = computed(() => t(fields.find(item => item.key === metric.value)!.label))
const selected = computed(() => props.points[index.value])
const base = computed(() => baselineIndex.value == null ? null : props.points[baselineIndex.value])
const plot = computed(() => buildPlot(props.points, metric.value))
const cursor = computed(() => plot.value.coordinates[index.value])
const anchor = computed(() => baselineIndex.value == null ? null : plot.value.coordinates[baselineIndex.value])
const dots = computed(() => props.points.length > 32 ? plot.value.isolated : plot.value.coordinates.flatMap((point, position) => point.top == null ? [] : [position]))
const deltaText = computed(() => {
  if (!base.value) return ''
  if (baselineIndex.value === index.value) return t('dashboard.lens.choose')
  const delta = difference(selected.value[metric.value], base.value[metric.value], metric.value)
  return `${t('dashboard.lens.difference')} ${delta}`
})
const spokenValue = computed(() => [selected.value.date, unit.value, reading(selected.value[metric.value], metric.value, !!base.value),
  base.value && `${t('dashboard.lens.base')} ${base.value.date}`, deltaText.value].filter(Boolean).join(', '))

function location(position: number) {
  const point = plot.value.coordinates[position]
  return { left: `${point.left / 5}%`, top: `${(point.top ?? 0) / 1.6}%` }
}
function toggleBase() {
  baselineIndex.value = baselineIndex.value == null ? index.value : null
  if (baselineIndex.value != null) slider.value?.focus({ preventScroll: true })
}
function start(event: PointerEvent) {
  if (event.button !== 0 || !event.isPrimary || !slider.value) return
  pointer = event.pointerId
  const host = event.currentTarget as HTMLElement
  host.setPointerCapture?.(event.pointerId)
  slider.value.focus({ preventScroll: true })
  inspect(event)
}
function inspect(event: PointerEvent) {
  if (props.points.length < 2 || (pointer !== event.pointerId && (event.pointerType === 'touch' || pointer != null))) return
  const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect()
  if (!bounds.width) return
  const fraction = Math.min(1, Math.max(0, (event.clientX - bounds.left) / bounds.width))
  index.value = Math.round(fraction * (props.points.length - 1))
}
function end(event: PointerEvent) {
  if (pointer === event.pointerId) pointer = null
}
</script>

<style scoped>
.lens { --signal: #236cc8; margin: .85rem 0 0; min-width: 0; container-type: inline-size; font-variant-numeric: tabular-nums; }
.lens[data-unit=actual_cost] { --signal: #bb5b0d; }
.lens[data-unit=requests] { --signal: #087b68; }
html.dark .lens { --signal: #68aeff; }
html.dark .lens[data-unit=actual_cost] { --signal: #ffbd69; }
html.dark .lens[data-unit=requests] { --signal: #53ddc1; }
figcaption, .readout, .extent, .comparison { display: flex; align-items: center; justify-content: space-between; gap: .5rem; flex-wrap: wrap; }
.pin, .scrub, .scrub button { display: inline-flex; align-items: center; justify-content: center; }
.pin, .scrub button { min-height: 2.5rem; border-radius: .7rem; color: var(--link); }
.pin { padding-inline: .65rem; gap: .32rem; font-size: .8rem; font-weight: 600; box-shadow: inset 0 0 0 1px var(--line); }
.pin svg { width: 1rem; height: 1rem; }
.pin:enabled:hover, .scrub button:enabled:hover { background: var(--well); }
.pin:disabled { color: var(--muted); cursor: not-allowed; box-shadow: inset 0 0 0 1px var(--line); }
.pin[aria-pressed=true] { background: var(--solar-wash); color: var(--solar-ink); box-shadow: none; }
.readout { margin-top: .85rem; gap: .2rem .75rem; }
.readout strong { color: var(--ink); font-size: clamp(1.55rem, 5.6cqi, 2.25rem); line-height: 1.23; letter-spacing: -.035em; font-weight: 650; overflow-wrap: anywhere; }
.readout small { font-size: .8rem; color: var(--muted); letter-spacing: 0; font-weight: 500; }
.scrub { color: var(--muted); font-size: .8rem; margin-left: auto; }
.scrub button { min-width: 2.2rem; }
.scrub button:disabled { opacity: .35; cursor: default; }
.scrub svg { width: 1rem; height: 1rem; fill: none; stroke: currentColor; stroke-width: 1.6; }
.plot { position: relative; height: clamp(9rem, 31cqi, 13rem); margin: .65rem .55rem .875rem; touch-action: pan-y pinch-zoom; cursor: crosshair; user-select: none; }
.plot > * { position: absolute; pointer-events: none; }
.plot svg, .plot input { inset: 0; width: 100%; height: 100%; margin: 0; overflow: visible; }
.plot input { opacity: 0; }
.plot:has(:focus-visible) { outline: 2px solid var(--focus); outline-offset: 6px; border-radius: .4rem; }
.beam { inset: 0; background: linear-gradient(90deg, transparent calc(var(--cursor) - 8%), color-mix(in srgb, var(--signal) 12%, transparent) var(--cursor), transparent calc(var(--cursor) + 8%)); }
.beam::after { content: ''; position: absolute; inset-block: 0 .7rem; left: var(--cursor); border-left: 1px solid var(--signal); opacity: .58; }
.sample, .marker, .anchor { translate: -50% -50%; border-radius: 50%; background: var(--panel); border: 1.5px solid var(--signal); width: .38rem; height: .38rem; }
.marker { width: .87rem; height: .87rem; border: 2.5px solid var(--panel); background: var(--signal); box-shadow: 0 0 0 5px color-mix(in srgb, var(--signal) 18%, transparent), 0 0 17px color-mix(in srgb, var(--signal) 45%, transparent); }
.anchor { rotate: 45deg; background: var(--solar); width: .72rem; height: .72rem; border-radius: 2px; border: 2px solid var(--panel); box-shadow: 0 0 0 1px var(--solar-ink); }
.extent { color: var(--muted); font-size: .74rem; }
.comparison { margin-top: .8rem; background: var(--well); padding: .6rem .75rem; border-radius: .7rem; color: var(--muted); font-size: .79rem; overflow-wrap: anywhere; }
.comparison b { color: var(--ink); margin-inline-start: .4rem; }
.comparison strong { color: var(--ink); font-weight: 580; }
.details { display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); margin-top: 1rem; padding-top: .82rem; border-top: 1px solid var(--line); gap: .35rem; }
.details div + div { border-inline-start: 1px solid var(--line); padding-inline-start: clamp(.45rem, 3cqi, 1.2rem); }
dt { color: var(--muted); font-size: .78rem; }
dd { color: var(--ink); font-weight: 620; font-size: clamp(.82rem, 3.1cqi, 1.06rem); margin-top: .2rem; overflow-wrap: anywhere; }
@container (max-width: 26rem) { .pin { min-height: 2.5rem; } .readout { align-items: baseline; } .scrub button { min-width: 2.55rem; } }
@media (pointer: coarse) { .pin, .scrub button { min-height: 2.75rem; } .scrub button { min-width: 2.75rem; } }
@media (prefers-reduced-motion: no-preference) {
  .curve { stroke-dasharray: 1; animation: trace .5s var(--ease-tide) both; }
  .marker, .pin svg { transition: scale .23s var(--ease-tide); }
  .pin:hover svg, .plot:is(:hover,:focus-within) .marker { scale: 1.16; }
  .comparison { animation: arrival .24s var(--ease-tide) both; }
  @keyframes trace { from { stroke-dashoffset: 1; } }
  @keyframes arrival { from { opacity: .3; transform: translateY(-4px); } }
}
@media (forced-colors: active) { .lens { --signal: CanvasText !important; } .marker { background: Highlight; } .pin { border: 1px solid ButtonText; } }
</style>
