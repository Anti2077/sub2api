<template>
  <div ref="orbit" class="orbit" :class="{ revealed }">
    <div class="scope">
      <UsageMetricSwitch v-model="metric" />
      <span>{{ t('dashboard.lens.scope') }}</span>
    </div>
    <p v-if="!complete" class="incomplete" role="status">{{ t('dashboard.lens.incomplete') }}</p>
    <PrismCard v-if="active">
      <div data-space class="spotlight" :style="{ '--tone': active.color }">
        <div class="orbit-ring" data-depth="base">
          <RingRelief :parts="complete ? rows : []" :active="rows.indexOf(active)" :linked="preview !== null">
            <svg viewBox="0 0 120 120" aria-hidden="true" @pointerleave="preview = null" @pointercancel="preview = null">
              <circle cx="60" cy="60" r="46" stroke="var(--line)" />
              <defs>
                <mask :id="maskId" maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="120">
                  <circle :key="metric" class="reveal" cx="60" cy="60" r="46" pathLength="100" stroke="white"
                    transform="rotate(-90 60 60)" stroke-dasharray="100 100" />
                </mask>
              </defs>
              <g :mask="`url(#${maskId})`">
                <circle v-for="row in segments" :key="row.model" cx="60" cy="60" r="46" pathLength="100"
                  :stroke="row.color" :stroke-dasharray="`${row.arc} ${100 - row.arc}`"
                  :transform="`rotate(${row.offset * 3.6 - 90} 60 60)`" :class="{ chosen: active.model === row.model }"
                  :data-model="row.model" @pointerenter="inspect($event, row.model)" @click="choose(row.model)" />
              </g>
            </svg>
          </RingRelief>
          <strong data-depth="focal" data-testid="share-percent">{{ percentage(active.share) }}</strong>
        </div>
        <div class="focus-model" data-space>
          <strong data-depth="label">{{ active.model }}</strong>
          <b data-depth="icon"><span :key="valueLabel(active)" class="tide-reading">{{ valueLabel(active) }}</span></b>
          <span data-depth="middle">
            <template v-if="metric !== 'requests'">{{ t('dashboard.requests') }} {{ reading(active.requests, 'requests') }}</template>
            <template v-if="metric === 'actual_cost'"> · </template>
            <template v-if="metric !== 'total_tokens'">{{ tokenLabel(active.total_tokens) }}</template>
          </span>
          <span data-depth="hint"><template v-if="metric !== 'actual_cost'">{{ t('dashboard.actual') }} {{ reading(active.actual_cost, 'actual_cost') }} · </template>{{ t('dashboard.standard') }} {{ reading(active.cost, 'actual_cost') }}</span>
        </div>
      </div>
    </PrismCard>
    <div class="items" @pointerleave="preview = null" @focusout="preview = null">
      <button v-for="row in rows" :key="row.model" type="button" :style="{ '--tone': row.color }"
        :aria-pressed="selected === row.model" :class="{ current: active?.model === row.model }"
        @pointerenter="inspect($event, row.model)" @focus="preview = row.model" @click="choose(row.model)">
        <span class="name">{{ row.model }}</span><span>{{ valueLabel(row) }}</span><b>{{ percentage(row.share) }}</b>
        <span class="share-line" aria-hidden="true"><i :style="{ width: `${row.share}%` }" /></span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import PrismCard from '@/components/common/PrismCard.vue'
import RingRelief from '@/components/charts/RingRelief.vue'
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ModelStat } from '@/types'
import { formatTokensK } from '@/utils/format'
import UsageMetricSwitch from './UsageMetricSwitch.vue'
import { reading, type UsageMetric } from './usageLens'

const props = defineProps<{ models: ModelStat[] }>()
const maskId = `model-share-${useId()}`
const orbit = ref<HTMLElement>()
const revealed = ref(false)
let visibility: IntersectionObserver | undefined
onMounted(() => {
  if (!window.IntersectionObserver || !orbit.value) {
    revealed.value = true
    return
  }
  visibility = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) return
    revealed.value = true
    visibility?.disconnect()
  })
  visibility.observe(orbit.value)
})
onBeforeUnmount(() => visibility?.disconnect())
const { t } = useI18n()
const tones = ['#438ede', '#29b6a2', '#ed9654', '#ab8ae7', '#dc6b8e', '#74a645']
const metric = defineModel<UsageMetric>('metric', { default: 'actual_cost' })
const selected = ref<string | null>(null)
const preview = ref<string | null>(null)
watch(metric, () => { preview.value = null })
watch(() => props.models, models => {
  preview.value = null
  if (!models.some(row => row.model === selected.value)) selected.value = null
})
const complete = computed(() => props.models.every(row => Number.isFinite(row[metric.value]) && row[metric.value] >= 0))
const rows = computed(() => {
  const amounts = props.models.map((row, index) => ({ ...row, color: tones[index % tones.length],
    amount: Number.isFinite(row[metric.value]) ? Math.max(0, row[metric.value]) : 0 }))
  const total = complete.value ? amounts.reduce((sum, row) => sum + row.amount, 0) : 0
  let offset = 0
  return amounts.sort((left, right) => right.amount - left.amount).map(row => {
    const share = total ? row.amount / total * 100 : 0
    const start = offset
    offset += share
    return { ...row, share, offset: start, arc: share === 100 ? 100 : share - Math.min(.55, share * .1) }
  })
})
const segments = computed(() => rows.value.filter(row => row.share > 0))
const active = computed(() => rows.value.find(row => row.model === (preview.value ?? selected.value)) ?? rows.value[0])
function inspect(event: PointerEvent, model: string) {
  if (event.pointerType !== 'touch') preview.value = model
}
function choose(model: string) {
  selected.value = selected.value === model ? null : model
  preview.value = null
}
function percentage(value: number) {
  if (!segments.value.length) return '—'
  return value > 0 && value < .1 ? '<0.1%' : `${Number(value.toFixed(1))}%`
}
function tokenLabel(value: number) {
  return Number.isFinite(value) ? `${formatTokensK(value)} Token` : '—'
}
function valueLabel(row: ModelStat) {
  return metric.value === 'total_tokens' ? tokenLabel(row.total_tokens) : reading(row[metric.value], metric.value)
}
</script>

<style scoped>
.orbit { margin-top: .625rem; font-size: .8125rem; container-type: inline-size; }
.scope { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: .5rem; margin-bottom: .8rem; color: var(--muted); }
.scope > span { font-size: .76rem; }
.incomplete { margin-block: .65rem; color: var(--solar-ink); }
.spotlight { background: var(--well); border-radius: calc(var(--panel-radius) - .25rem); padding: .625rem .875rem; display: grid; grid-template-columns: clamp(7rem, 32%, 11rem) minmax(0,1fr); gap: 1rem; align-items: center; margin-block: 0; }
.orbit-ring { position: relative; display: grid; place-items: center; aspect-ratio: 1; }
svg { width: 100%; overflow: visible; }
circle { fill: none; stroke-width: 13; }
circle.reveal { stroke-width: 24; }
circle[data-model] { cursor: pointer; pointer-events: visibleStroke; opacity: .7; }
circle.chosen { stroke-width: 18; opacity: 1; }
.orbit-ring strong { position: absolute; inset: 0; display: grid; place-items: center; pointer-events: none; font-size: clamp(1rem, 5cqi, 1.5rem); letter-spacing: -.045em; }
.focus-model { display: grid; gap: .18rem; color: var(--muted); min-width: 0; overflow-wrap: anywhere; }
.focus-model strong, .focus-model b { color: var(--ink); }
.focus-model b { font-size: clamp(1.3rem, 5.5cqi, 1.875rem); letter-spacing: -.03em; }
.focus-model strong::before, .name::before { content: ''; display: inline-block; width: .6rem; height: .6rem; border-radius: 50%; background: var(--tone); margin-right: .5rem; }
.items { max-height: 18rem; overflow: auto; padding: .4rem; }
.items button { display: grid; align-items: center; grid-template-columns: minmax(0,1fr) auto 4rem; gap: .38rem .55rem; text-align: left; width: 100%; padding: .625rem; border-radius: .65rem; }
.items button > span { min-width: 0; overflow-wrap: anywhere; }
.items b { text-align: right; }
.current { background: var(--well); }
.items [aria-pressed=true] { box-shadow: inset 3px 0 var(--tone); }
.share-line { grid-column: 1 / -1; background: var(--line); height: .21rem; border-radius: 1rem; overflow: hidden; }
.share-line i { display: block; height: 100%; background: var(--tone); }
@media (prefers-reduced-motion: no-preference) {
  .revealed circle.reveal { animation: orbit-draw .66s var(--ease-tide) both; }
  @keyframes orbit-draw { from { stroke-dashoffset: 100; } to { stroke-dashoffset: 0; } }
  .items button { transition: background-color .2s, box-shadow .24s; }
  circle { transition: opacity .18s, stroke-width .2s var(--ease-tide); }
  .share-line i { transition: width .32s var(--ease-tide); }
}
@container (max-width: 20rem) {
  .spotlight { grid-template-columns: minmax(0, 1fr); gap: .5rem; text-align: center; }
  .orbit-ring { width: 8.5rem; margin-inline: auto; }
  .items button { grid-template-columns: minmax(0,1fr) auto; }
  .name { grid-column: 1 / -1; }
}
</style>
