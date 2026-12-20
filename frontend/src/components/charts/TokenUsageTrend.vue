<template>
  <section class="card usage-panel tide-number" data-smoke-pane :aria-label="t('admin.dashboard.tokenUsageTrend')" :aria-busy="loading">
    <header class="usage-head">
      <h3><Icon name="chart" size="sm" aria-hidden="true" />{{ t('admin.dashboard.tokenUsageTrend') }}</h3>
      <div v-if="point && !loading" class="time-picker">
        <button type="button" :aria-label="t('dashboard.lens.previous')" :disabled="index === 0" @click="select(index - 1)">
          <Icon name="chevronLeft" size="xs" aria-hidden="true" />
        </button>
        <time>{{ point.date }}</time>
        <button type="button" :aria-label="t('dashboard.lens.next')" :disabled="index === trendData.length - 1" @click="select(index + 1)">
          <Icon name="chevronRight" size="xs" aria-hidden="true" />
        </button>
      </div>
    </header>
    <div v-if="loading" class="usage-empty" role="status" :aria-label="t('common.loading')"><LoadingSpinner /></div>
    <div v-else-if="!point" class="usage-empty" role="status">{{ t('admin.dashboard.noDataAvailable') }}</div>
    <template v-else>
      <div class="series" role="group" :aria-label="t('admin.dashboard.chartSeries')">
        <button v-for="(line, position) in series" :key="line.id" type="button" :style="{ '--tone': line.color }"
          :aria-pressed="!hidden.has(position)" :disabled="hidden.size === series.length - 1 && !hidden.has(position)"
          @click="toggle(position)">
          <span><i :class="{ dashed: line.percent }" />{{ t(line.key) }}</span>
          <strong>{{ reading(position) }}</strong>
        </button>
      </div>
      <div class="plot" role="slider" tabindex="0" :aria-label="t('dashboard.lens.focus')"
        :aria-valuemin="0" :aria-valuemax="trendData.length - 1" :aria-valuenow="index" :aria-valuetext="description"
        @keydown.left.prevent="select(index - 1)" @keydown.right.prevent="select(index + 1)"
        @keydown.down.prevent="select(index - 1)" @keydown.up.prevent="select(index + 1)"
        @keydown.home.prevent="select(0)" @keydown.end.prevent="select(trendData.length - 1)"
        @pointermove="pick" @pointerdown="pick">
        <Line ref="plot" aria-hidden="true" :data="chartData" :options="options" :plugins="[guide]" />
      </div>
      <div class="costs">
        <span>{{ t('admin.dashboard.requests') }} <b>{{ point.requests.toLocaleString() }}</b></span>
        <span>{{ t('admin.dashboard.actual') }} <b>{{ money(point.actual_cost) }}</b></span>
        <span>{{ t('admin.dashboard.standard') }} <b>{{ money(point.cost) }}</b></span>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMutationObserver } from '@vueuse/core'
import { useMotionAllowed } from '@/components/common/motionPreference'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Filler, type ChartOptions, type Plugin } from 'chart.js'
import { Line, type ChartComponentRef } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import type { TrendDataPoint } from '@/types'
import { tokens, money } from './usageChart'
import './usagePanel.css'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Filler)
const { t } = useI18n()
const props = defineProps<{ trendData: TrendDataPoint[]; loading?: boolean }>()
const plot = ref<ChartComponentRef<'line'> | null>(null)
const hidden = ref(new Set<number>())
const index = ref(0)
watch(() => props.trendData, points => { index.value = Math.max(0, points.length - 1) }, { immediate: true })
const point = computed(() => props.trendData[index.value])
const dark = ref(document.documentElement.classList.contains('dark'))
useMutationObserver(document.documentElement, () => {
  dark.value = document.documentElement.classList.contains('dark')
}, { attributes: true, attributeFilter: ['class'] })
const motion = useMotionAllowed()
const series = computed(() => [
  { id: 'Input', key: 'admin.dashboard.input', color: dark.value ? '#68a9ff' : '#3277e4', value: (row: TrendDataPoint) => row.input_tokens },
  { id: 'Output', key: 'admin.dashboard.output', color: dark.value ? '#4ed7bc' : '#0b9383', value: (row: TrendDataPoint) => row.output_tokens },
  { id: 'Cache Creation', key: 'usage.cacheCreationTokensLabel', color: dark.value ? '#ffc26d' : '#db8123', value: (row: TrendDataPoint) => row.cache_creation_tokens },
  { id: 'Cache Read', key: 'usage.cacheReadTokensLabel', color: dark.value ? '#5cdbfa' : '#169abf', value: (row: TrendDataPoint) => row.cache_read_tokens },
  { id: 'Cache Hit Rate', key: 'usage.cacheHitRate', color: dark.value ? '#bfa3ff' : '#8154c8', percent: true,
    value: (row: TrendDataPoint) => {
      const prompt = row.input_tokens + row.cache_read_tokens + row.cache_creation_tokens
      return prompt > 0 ? 100 * row.cache_read_tokens / prompt : 0
    } }
])
function reading(position: number) {
  const line = series.value[position]
  const amount = line.value(point.value)
  return line.percent ? `${amount.toFixed(1)}%` : tokens(amount)
}
const description = computed(() => point.value ? [point.value.date,
  ...series.value.map((line, position) => `${t(line.key)} ${reading(position)}`),
  `${t('admin.dashboard.actual')} ${money(point.value.actual_cost)}`, `${t('admin.dashboard.standard')} ${money(point.value.cost)}`
].join(', ') : '')
function toggle(position: number) {
  if (hidden.value.has(position)) hidden.value.delete(position)
  else if (hidden.value.size < series.value.length - 1) hidden.value.add(position)
}
function select(next: number) {
  const target = Math.min(props.trendData.length - 1, Math.max(0, next))
  if (index.value === target || !props.trendData[target]) return
  index.value = target
  plot.value?.chart?.draw()
}
function pick(event: PointerEvent) {
  if (event.pointerType === 'touch' && event.type !== 'pointerdown') return
  const chart = plot.value?.chart
  if (!chart?.scales.x) return
  const bounds = chart.canvas.getBoundingClientRect()
  if (!bounds.width) return
  const bucket = chart.scales.x.getValueForPixel((event.clientX - bounds.left) * chart.width / bounds.width)
  if (bucket != null) select(Math.round(bucket))
}
const guide: Plugin<'line'> = {
  id: 'usage-guide',
  afterDatasetsDraw(chart) {
    if (!point.value) return
    const context = chart.ctx
    const horizontal = chart.scales.x.getPixelForValue(index.value)
    context.save()
    context.strokeStyle = dark.value ? '#94bbe9' : '#6d88aa'
    context.setLineDash([3, 4])
    context.beginPath()
    context.moveTo(horizontal, chart.chartArea.top)
    context.lineTo(horizontal, chart.chartArea.bottom)
    context.stroke()
    context.setLineDash([])
    for (const meta of chart.getSortedVisibleDatasetMetas()) {
      const marker = meta.data[index.value]
      if (!marker || !Number.isFinite(marker.y)) continue
      context.beginPath()
      context.arc(marker.x, marker.y, 3.7, 0, Math.PI * 2)
      context.lineWidth = 1.8
      context.strokeStyle = dark.value ? '#14243c' : '#fff'
      context.fillStyle = series.value[meta.index].color
      context.fill()
      context.stroke()
    }
    context.restore()
  }
}
const chartData = computed(() => ({
  labels: props.trendData.map(row => row.date),
  datasets: series.value.map((line, position) => ({
    label: line.id, data: props.trendData.map(line.value), hidden: hidden.value.has(position),
    borderColor: line.color, backgroundColor: `${line.color}18`, pointRadius: 0,
    borderWidth: line.percent ? 1.9 : 2.4, borderDash: line.percent ? [5, 5] : [],
    fill: position === 0, cubicInterpolationMode: 'monotone' as const, yAxisID: line.percent ? 'yPercent' : 'y'
  }))
}))
const options = computed<ChartOptions<'line'>>(() => {
  const color = dark.value ? '#a7bbd3' : '#526883'
  const ticks = { color, font: { size: 10 }, maxTicksLimit: 5, maxRotation: 0 }
  const sameDay = props.trendData[0]?.date.slice(0, 10) === props.trendData[props.trendData.length - 1]?.date.slice(0, 10)
  return {
    responsive: true, maintainAspectRatio: false, events: [],
    animation: motion.value ? { duration: 340 } : false,
    plugins: { legend: { display: false }, tooltip: { enabled: false } },
    scales: {
      x: { grid: { display: false }, border: { display: false }, ticks: { ...ticks, autoSkip: true,
        callback(value) {
          const label = props.trendData[Number(value)]?.date ?? ''
          if (!/^\d{4}-\d\d-\d\d/.test(label)) return label
          if (label.length <= 10) return label.slice(5)
          return sameDay ? label.slice(11, 16) : [label.slice(11, 16), label.slice(5, 10)]
        }
      } },
      y: { beginAtZero: true, grid: { color: dark.value ? '#2b415d' : '#e2eaf4', drawTicks: false },
        border: { display: false, dash: [3, 4] }, ticks: { ...ticks, padding: 6, callback: value => tokens(Number(value)) } },
      yPercent: { position: 'right', min: 0, max: 100, display: !hidden.value.has(4), grid: { display: false },
        border: { display: false }, ticks: { ...ticks, color: series.value[4].color, callback: value => `${value}%` } }
    }
  }
})
</script>

<style scoped>
.time-picker { display: flex; align-items: center; gap: .4rem; color: var(--muted); font-size: .76rem; }
.time-picker button { display: grid; place-items: center; width: 32px; height: 32px; border: 1px solid var(--line); border-radius: .65rem; color: var(--link); }
.time-picker button:disabled { opacity: .4; }
.time-picker button:enabled:hover { background: var(--well); }
.series { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); margin-block: .8rem; gap: .18rem; background: color-mix(in srgb, var(--well) 56%, var(--panel)); padding: .3rem; border-radius: .95rem; }
.series button { display: grid; align-content: space-between; text-align: start; gap: .2rem; padding: .4rem .48rem; border-radius: .7rem; overflow-wrap: anywhere; }
.series button:hover { background: var(--panel); box-shadow: var(--panel-shadow); }
.series span { font-size: .72rem; color: var(--muted); }
.series strong { font-size: .96rem; letter-spacing: -.015em; }
.series i { display: inline-block; vertical-align: middle; margin-inline-end: .32rem; width: .63rem; border-top: 3px solid var(--tone); border-radius: 3px; }
.series .dashed { border-top-style: dashed; width: .86rem; border-top-width: 2px; }
.series button[aria-pressed=false] span { text-decoration: line-through; }
.series button[aria-pressed=false] i { border-color: var(--muted); }
.series button[aria-pressed=false] strong { color: var(--muted); font-weight: 450; }
.plot { flex: 1 1 11.5rem; position: relative; min-height: 11.5rem; max-height: 19rem; cursor: crosshair; touch-action: pan-y; border-radius: .6rem; background: var(--panel); }
.plot :deep(canvas) { position: absolute; inset: 0; }
.plot:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; }
.costs { display: flex; flex-wrap: wrap; gap: .4rem .9rem; justify-content: space-between; color: var(--muted); font-size: .76rem; padding-top: .7rem; margin-top: .65rem; border-top: 1px solid var(--line); }
.costs b { color: var(--ink); font-weight: 620; margin-inline-start: .15rem; }
.costs span:nth-child(2) b { color: var(--link); }
@container (max-width: 450px) {
  .series { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .series button { padding: .35rem; }
  .series strong { font-size: .85rem; }
  .time-picker { width: 100%; justify-content: space-between; }
}
@media (pointer: coarse) { .time-picker button { width: 44px; height: 44px; } }
</style>
