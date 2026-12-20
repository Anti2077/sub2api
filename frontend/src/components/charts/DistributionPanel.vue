<template>
  <section class="card usage-panel tide-number" data-smoke-pane :aria-label="title" :aria-busy="loading">
    <header class="usage-head">
      <h3>
        <Icon :name="icons[kind]" size="sm" aria-hidden="true" />{{ title }}
        <span v-if="rows.length && !failed && !loading" class="item-count">{{ rows.length }}</span>
      </h3>
      <div class="usage-options">
        <slot />
        <ChartSwitch v-if="showMetricToggle" :label="t('admin.dashboard.chartMetric')" :model-value="metric"
          :options="metrics" @update:model-value="emit('update:metric', $event)" />
      </div>
    </header>
    <div v-if="loading" class="usage-empty" role="status" :aria-label="t('common.loading')"><LoadingSpinner /></div>
    <div v-else-if="failed" class="usage-empty" role="alert">{{ t('admin.dashboard.failedToLoad') }}</div>
    <div v-else-if="!current" class="usage-empty" role="status">{{ t('admin.dashboard.noDataAvailable') }}</div>
    <template v-else>
      <PrismCard class="summary-card">
        <div class="summary" data-space :class="{ linear }" :style="{ '--tone': current.color }">
          <div v-if="!linear" class="distribution-donut" data-depth="base" aria-hidden="true" @pointerleave="preview = null" @pointercancel="preview = null">
            <RingRelief :parts="ordered" :active="selected" :linked="preview !== null">
              <Doughnut ref="ring" :data="chartData" :options="doughnutOptions" />
            </RingRelief>
            <strong data-depth="focal">{{ share(current.amount, total) }}</strong>
          </div>
          <div class="readout" data-space>
            <span class="chosen" data-depth="label" :title="current.name"><i class="dot" />{{ current.name }}</span>
            <div class="amount" data-depth="icon">{{ formatted(current.amount) }} <small v-if="metric === 'tokens'">Token</small></div>
          </div>
          <div class="aggregate" data-space>
            <span data-depth="middle">{{ t('admin.dashboard.chartTotal') }}</span>
            <strong data-depth="hint">{{ formatted(total) }}</strong>
            <span v-if="linear" class="ratio" data-depth="near">{{ share(current.amount, total) }}</span>
          </div>
          <div v-if="linear" class="segments" data-depth="meter" aria-hidden="true" @pointerleave="preview = null" @pointercancel="preview = null">
            <span v-for="(item, index) in ordered" :key="item.id" :class="{ selected: index === selected }"
              :style="{ flexGrow: total ? item.amount / total * 100 : 0, '--tone': item.color }" @pointerenter="preview = index" />
          </div>
        </div>
      </PrismCard>
      <div class="matrix-frame">
        <table class="matrix" :aria-label="title" :class="{ limited: !showCost || ranking }">
          <thead>
            <tr>
              <th scope="col">{{ t(names[kind]) }}</th>
              <th v-for="column in columns" :key="column.key" scope="col" :class="column.key"
                :aria-sort="!ranking && column.key === metricKey ? 'descending' : undefined">
                {{ column.label }}<span v-if="!ranking && column.key === metricKey" aria-hidden="true"> ↓</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <template v-for="(item, index) in visible" :key="item.id">
              <tr class="data-row" :class="{ active: index === selected, expanded: expanded === item.id }"
                :style="{ '--tone': item.color }" @pointerenter="preview = index" @pointerleave="preview = null"
                @focusin="preview = index" @focusout="preview = null" @click="choose(item, index)">
                <td class="first">
                  <button type="button" :title="item.name" :aria-expanded="item.query ? expanded === item.id : undefined"
                    :aria-pressed="!item.query && !item.user ? pinned === index : undefined"
                    @click.stop="choose(item, index)">
                    <i class="dot" aria-hidden="true" />
                    <span v-if="ranking" class="rank">{{ item.other ? 'Σ' : `#${index + 1}` }}</span>
                    <span class="name">{{ item.name }}</span>
                    <Icon v-if="item.query || item.user" :name="expanded === item.id ? 'chevronDown' : 'chevronRight'" size="xs" aria-hidden="true" />
                    <span class="sr-only">{{ t('admin.dashboard.chartShare') }} {{ share(item.amount, total) }}</span>
                  </button>
                </td>
                <td v-for="column in columns" :key="column.key" :class="[column.key, { measured: column.key === metricKey }]">
                  <span class="cell-title" aria-hidden="true">{{ column.label }}</span>
                  <span :title="String(item[column.key] ?? '—')">{{ column.format(item[column.key]) }}</span>
                  <i v-if="column.key === metricKey && total > 0" aria-hidden="true" class="weight"
                    :style="{ '--share': `${item.amount / total * 100}%` }" />
                </td>
              </tr>
              <tr v-if="expanded === item.id && item.query" class="detail-row">
                <td :colspan="columns.length + 1">
                  <div v-if="detailFailed" class="retry" role="alert">
                    {{ t('admin.dashboard.failedToLoad') }}
                    <button type="button" class="btn btn-secondary btn-sm" @click="load(item)">{{ t('common.tryAgain') }}</button>
                  </div>
                  <UserBreakdownSubTable v-else :items="users" :loading="busy" :show-account-cost="showCost" />
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
      <button v-if="ordered.length > limit" class="reveal" type="button" :aria-expanded="allRows" @click="reveal">
        {{ allRows ? t('admin.dashboard.chartFewer') : t('admin.dashboard.chartAll', { count: ordered.length }) }}
        <Icon :name="allRows ? 'chevronUp' : 'chevronDown'" size="xs" aria-hidden="true" />
      </button>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMotionAllowed } from '@/components/common/motionPreference'
import { Chart as ChartJS, ArcElement, Tooltip, type ChartOptions } from 'chart.js'
import { Doughnut, type ChartComponentRef } from 'vue-chartjs'
import { getUserBreakdown } from '@/api/admin/dashboard'
import type { UserBreakdownItem, UserSpendingRankingItem } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import PrismCard from '@/components/common/PrismCard.vue'
import RingRelief from './RingRelief.vue'
import UserBreakdownSubTable from './UserBreakdownSubTable.vue'
import ChartSwitch from './ChartSwitch.vue'
import { finite, money, share, swatch, tokens, type DistributionKind, type DistributionMetric, type DistributionRow } from './usageChart'
import './usagePanel.css'

ChartJS.register(ArcElement, Tooltip)
const props = defineProps<{
  title: string
  kind: DistributionKind
  rows: DistributionRow[]
  metric: DistributionMetric
  showMetricToggle?: boolean
  showAccountCost: boolean
  loading?: boolean
  failed?: boolean
}>()
const emit = defineEmits<{
  'update:metric': [value: DistributionMetric]
  'ranking-click': [item: UserSpendingRankingItem]
}>()
const { t } = useI18n()
const icons = { model: 'cpu', group: 'cube', endpoint: 'link', ranking: 'users' } as const
const names = { model: 'admin.dashboard.model', group: 'admin.dashboard.group', endpoint: 'usage.endpoint', ranking: 'admin.dashboard.spendingRankingUser' }
const ranking = computed(() => props.kind === 'ranking')
const showCost = computed(() => !ranking.value && props.showAccountCost)
const metricKey = computed(() => props.metric === 'tokens' ? 'total_tokens' : 'actual_cost')
const metrics = computed(() => [
  { value: 'tokens' as const, label: t('admin.dashboard.metricTokens') },
  { value: 'actual_cost' as const, label: t('admin.dashboard.metricActualCost') }
])
type ColumnKey = 'requests' | 'total_tokens' | 'actual_cost' | 'account_cost' | 'cost'
const columns = computed(() => {
  const list: { key: ColumnKey; label: string; format: (value?: number) => string }[] = [
    { key: 'requests', label: t('admin.dashboard.requests'), format: value => finite(value).toLocaleString() },
    { key: 'total_tokens', label: t('admin.dashboard.tokens'), format: value => tokens(finite(value)) },
    { key: 'actual_cost', label: t(ranking.value ? 'admin.dashboard.spendingRankingSpend' : 'admin.dashboard.actual'), format: money }
  ]
  if (showCost.value) list.push({ key: 'account_cost', label: t('admin.dashboard.accountCost'), format: money })
  if (!ranking.value) list.push({ key: 'cost', label: t('admin.dashboard.standard'), format: money })
  return list
})
const limit = 4
const allRows = ref(false)
const pinned = ref(0)
const preview = ref<number | null>(null)
const selected = computed(() => preview.value ?? pinned.value)
const ordered = computed(() => {
  const rows = props.rows.map((row, index) => ({ ...row, color: row.other ? '#94a3b8' : swatch(index),
    amount: finite(row[metricKey.value]) }))
  return ranking.value ? rows : rows.sort((first, second) => second.amount - first.amount)
})
const current = computed(() => ordered.value[selected.value] ?? ordered.value[0])
const visible = computed(() => allRows.value ? ordered.value : ordered.value.slice(0, limit))
const total = computed(() => ordered.value.reduce((sum, item) => sum + item.amount, 0))
const linear = computed(() => props.kind === 'endpoint' || ordered.value.length < 2 || !total.value)
const formatted = (value: number) => props.metric === 'actual_cost' ? money(value) : tokens(value)
const ring = ref<ChartComponentRef<'doughnut'> | null>(null)
const motion = useMotionAllowed()
const chartData = computed(() => ({
  labels: ordered.value.map((item, index) => item.user ? `#${index + 1} ${item.name}` : item.name),
  datasets: [{
    data: ordered.value.map(item => item.amount), backgroundColor: ordered.value.map(item => item.color),
    borderWidth: 0, spacing: ordered.value.length > 12 ? 0 : 2, borderRadius: ordered.value.length > 12 ? 0 : 3, hoverOffset: motion.value ? 5 : 0
  }]
}))
const doughnutOptions = computed<ChartOptions<'doughnut'>>(() => ({
  responsive: true, maintainAspectRatio: false, cutout: '74%', layout: { padding: 3 },
  animation: motion.value ? { duration: 380 } : false,
  onHover: (_event, elements) => { preview.value = elements[0]?.index ?? null },
  onClick: (_event, elements) => {
    const index = elements[0]?.index
    if (index == null || !ordered.value[index]) return
    pinned.value = index
    if (expanded.value !== ordered.value[index].id) closeDetail()
  },
  plugins: {
    legend: { display: false },
    tooltip: { enabled: false, displayColors: false, callbacks: {
      label: context => `${context.label}: ${formatted(Number(context.raw))} (${share(Number(context.raw), total.value)})`
    } }
  }
}))
watch(selected, index => {
  const chart = ring.value?.chart
  if (!chart || !chart.data.datasets[0]?.data[index]) return
  chart.setActiveElements([{ datasetIndex: 0, index }])
  chart.draw()
})
const expanded = ref<DistributionRow['id'] | null>(null)
const users = ref<UserBreakdownItem[]>([])
const busy = ref(false)
const detailFailed = ref(false)
let request = 0
function closeDetail() {
  request++
  expanded.value = null
  users.value = []
  busy.value = false
  detailFailed.value = false
}
watch([() => props.rows, () => props.metric, () => props.loading, () => props.failed], () => {
  closeDetail()
  preview.value = null
  pinned.value = 0
  allRows.value = false
})
async function load(item: DistributionRow) {
  if (!item.query) return
  const version = ++request
  expanded.value = item.id
  busy.value = true
  detailFailed.value = false
  users.value = []
  try {
    const result = await getUserBreakdown(item.query)
    if (version === request) users.value = result.users ?? []
  } catch {
    if (version === request) detailFailed.value = true
  } finally {
    if (version === request) busy.value = false
  }
}
function choose(item: DistributionRow, index: number) {
  pinned.value = index
  if (item.user) return emit('ranking-click', item.user)
  if (expanded.value === item.id || !item.query) return closeDetail()
  void load(item)
}
function reveal() {
  allRows.value = !allRows.value
  if (!allRows.value && pinned.value >= limit) {
    pinned.value = 0
    closeDetail()
  }
}
</script>

<style scoped>
.item-count { border-radius: .5rem; background: var(--well); color: var(--muted); padding: 1px .42rem; font-size: .7rem; }
.summary-card { margin-block: .8rem; --prism-radius: .95rem; }
.summary { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: .85rem; padding: .4rem 1rem .4rem .65rem; border-radius: inherit; background: radial-gradient(ellipse at 0 45%, color-mix(in srgb, var(--tone) 10%, transparent), transparent 68%), color-mix(in srgb, var(--well) 55%, var(--panel)); }
.distribution-donut { width: 92px; height: 92px; position: relative; }
.distribution-donut :deep(canvas) { cursor: pointer; }
.distribution-donut strong { pointer-events: none; position: absolute; inset: 0; display: grid; place-items: center; font-size: .9rem; letter-spacing: -.025em; }
.chosen { display: block; overflow-wrap: anywhere; font-size: .84rem; font-weight: 600; }
.dot { display: inline-block; width: .5rem; height: .5rem; flex-shrink: 0; background: var(--tone); border-radius: 50%; }
.chosen .dot { margin-inline-end: .48rem; vertical-align: .05em; }
.amount { font-size: 1.45rem; line-height: 1.35; font-weight: 700; letter-spacing: -.035em; overflow-wrap: anywhere; }
.amount small { color: var(--muted); font-size: .7rem; font-weight: 500; letter-spacing: 0; }
.aggregate { color: var(--muted); font-size: .75rem; text-align: end; }
.aggregate span { display: block; }
.aggregate strong { display: block; color: var(--ink); margin-top: 3px; font-size: .94rem; font-weight: 600; }
.ratio { color: var(--link); font-weight: 650; }
.linear { grid-template-columns: minmax(0,1fr) auto; gap: .5rem; padding: .85rem 1rem .55rem; }
.segments { display: flex; grid-column: 1 / -1; width: 100%; background: var(--line); height: 10px; border-radius: 1rem; overflow: hidden; }
.segments span { flex: 0 0 0; background: var(--tone); opacity: .68; }
.segments span.selected { opacity: 1; }
.matrix-frame { overflow-x: auto; scrollbar-width: thin; background: var(--panel); }
.matrix { width: 100%; border-spacing: 0; border-collapse: separate; font-size: .775rem; text-align: end; }
th { white-space: nowrap; font-size: .72rem; font-weight: 550; color: var(--muted); padding: .3rem .38rem .55rem; }
th[aria-sort] { color: var(--link); font-weight: 700; }
th:first-child, .first { text-align: start; }
.data-row { cursor: pointer; }
.data-row td { border-top: 1px solid color-mix(in srgb, var(--line) 72%, transparent); padding: .28rem .38rem; white-space: nowrap; }
.data-row td:first-child { max-width: 0; width: 33%; min-width: 7rem; }
.data-row.active td, .data-row:focus-within td { background: color-mix(in srgb, var(--tone) 8%, var(--panel)); }
.data-row.active td:first-child { box-shadow: inset 3px 0 var(--tone); border-radius: .45rem 0 0 .45rem; }
.data-row.active td:last-child { border-radius: 0 .45rem .45rem 0; }
.data-row button { width: 100%; display: flex; align-items: center; gap: .4rem; min-height: 32px; padding-inline: .15rem; text-align: start; font-weight: 550; border-radius: .35rem; }
.data-row button:focus-visible { outline-offset: 0 !important; }
.data-row button svg { flex-shrink: 0; color: var(--muted); }
.name { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.expanded .name, .data-row button:focus-visible .name { white-space: normal; overflow-wrap: anywhere; }
.rank, .cost { color: var(--muted); }
.actual_cost { color: var(--link); font-weight: 650; }
.account_cost { color: var(--solar-ink); }
.measured { position: relative; font-weight: 650; }
.weight { height: 3px; position: absolute; inset: auto .38rem .22rem; overflow: hidden; border-radius: 2rem; background: var(--line); }
.weight::after { content: ''; display: block; width: var(--share); height: 100%; background: var(--tone); border-radius: inherit; }
.retry, .reveal { display: flex; justify-content: center; align-items: center; gap: .5rem; color: var(--muted); min-height: 42px; }
.reveal { width: 100%; font-size: .78rem; font-weight: 600; color: var(--link); border-top: 1px solid var(--line); }
.cell-title { display: none; }
@media (prefers-reduced-motion: no-preference) {
  .weight::after { transition: width .35s var(--ease-tide); }
  .segments span { transition: flex-grow .35s var(--ease-tide), opacity .2s, box-shadow .2s; }
  .data-row td { transition: background .15s; }
}
@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .summary .segments { transition: transform .42s var(--ease-tide), box-shadow .22s; }
  .prism-plane.lit .segments { box-shadow: 0 4px 0 color-mix(in srgb, var(--tone) 48%, #0a2143), 0 8px 10px -3px #092c5554; }
  .prism-plane.lit .segments span { box-shadow: inset 0 2px 0 #ffffff56, inset 0 -2px 0 #06254438; }
}
@container (max-width: 480px) {
  .matrix, .matrix > tbody, .detail-row, .detail-row > td { display: block; }
  .matrix > thead { position: absolute; clip-path: inset(50%); height: 1px; width: 1px; overflow: hidden; }
  .data-row { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); border-top: 1px solid var(--line); }
  .matrix.limited .data-row { grid-template-columns: repeat(auto-fit, minmax(22%, 1fr)); }
  .data-row td { border: 0; padding: .2rem .25rem .55rem; font-size: .735rem; white-space: normal; overflow-wrap: anywhere; text-align: start; }
  .data-row td:first-child { grid-column: 1 / -1; width: auto; min-width: 0; max-width: none; padding-block: .1rem; }
  .data-row button { min-height: 38px; }
  .data-row button svg { margin-inline-start: auto; }
  .name { white-space: normal; overflow-wrap: anywhere; }
  .cell-title { display: block; font-size: .68rem; font-weight: 500; color: var(--muted); }
  .weight { inset-inline: .25rem; }
}
@container (max-width: 350px) {
  .summary { gap: .48rem; padding: .55rem; }
  .distribution-donut { width: 74px; height: 74px; }
  .distribution-donut strong { font-size: .74rem; }
  .amount { font-size: 1.12rem; }
  .aggregate strong { font-size: .78rem; }
  .data-row, .matrix.limited .data-row { grid-template-columns: repeat(6, minmax(0, 1fr)); }
  .data-row td:not(.first) { grid-column: span 2; }
  .data-row:has(.cost) :is(.requests, .total_tokens), .matrix.limited .data-row:has(.cost) td:not(.first) { grid-column: span 3; }
}
@media (pointer: coarse) { .data-row button, .reveal { min-height: 44px; } }
@media (forced-colors: active) { .data-row.active { outline: 1px solid Highlight; outline-offset: -1px; } }
</style>
