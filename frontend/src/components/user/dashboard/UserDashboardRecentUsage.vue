<template>
  <section class="dash-panel tide-number recent-panel" aria-labelledby="recent-heading" :aria-busy="loading">
    <header class="flex flex-wrap items-center justify-between gap-x-3">
      <h2 id="recent-heading" class="dash-heading">{{ t('dashboard.recentRequests') }}</h2>
      <RouterLink
        :to="{ path: '/usage', query: { start_date: startDate, end_date: endDate, tab: activeMode } }"
        class="tide-drill"
      >
        {{ t('dashboard.viewAllUsage') }} <Icon name="arrowRight" size="sm" aria-hidden="true" />
      </RouterLink>
    </header>
    <p class="caption">{{ startDate }} – {{ endDate }}</p>
    <div v-if="allowErrors" v-tide-track class="request-modes tide-choice" role="group" :aria-label="t('dashboard.recentRequests')">
      <button
        v-for="option in modes"
        :key="option"
        type="button"
        :aria-pressed="activeMode === option"
        @click="$emit('update:mode', option)"
      >{{ t(`usage.tabs.${option}`) }}</button>
    </div>
    <p v-if="loading" role="status" class="empty">{{ t('common.loading') }}</p>
    <DashboardNotice
      v-else-if="failed"
      :message="t(activeMode === 'errors' ? 'usage.errors.failedToLoad' : 'dashboard.recentFailed')"
      @retry="$emit('retry')"
    />
    <p v-else-if="!records.length" role="status" class="empty">
      {{ t(activeMode === 'errors' ? 'usage.errors.empty' : 'dashboard.noUsageRecords') }}
    </p>
    <details v-for="row in records" v-else :key="`${activeMode}-${row.id}`" :class="{ issue: 'status_code' in row }">
      <summary>
        <svg class="signal" aria-hidden="true" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round">
          <path v-if="'status_code' in row" d="M16 7 26 24H6ZM16 13v4m0 3v.1" />
          <path v-else d="M6 16h5l3-8 4 16 3-8h5" />
        </svg>
        <span class="record-model">
          <strong>{{ 'status_code' in row ? row.model || '—' : usageName(row, t) }}</strong>
          <time class="caption" :datetime="row.created_at">{{ formatDateTime(row.created_at) }}</time>
        </span>
        <span v-if="'status_code' in row" class="text-right">
          <strong>{{ row.status_code || '—' }}</strong>
          <span class="caption">{{ t(`usage.errors.categories.${row.category}`) }}</span>
        </span>
        <span v-else class="text-right">
          <strong>{{ t('dashboard.actual') }} {{ usageMedia(row) ? usageCharge(row.actual_cost, t) : reading(row.actual_cost, 'actual_cost', true) }}</strong>
          <span class="caption">{{ t('dashboard.standard') }} {{ usageMedia(row) ? usageCharge(row.total_cost, t) : reading(row.total_cost, 'actual_cost', true) }}</span>
        </span>
        <Icon name="chevronDown" size="sm" class="arrow" aria-hidden="true" />
      </summary>
      <dl>
        <div v-if="row.inbound_endpoint && ('status_code' in row || !usageMedia(row))"><dt>{{ t('usage.endpoint') }}</dt><dd>{{ row.inbound_endpoint }}</dd></div>
        <template v-if="'status_code' in row">
          <div><dt>{{ t('usage.errors.keyName') }}</dt><dd>{{ row.key_name || '—' }} {{ row.key_deleted ? t('usage.errors.keyDeleted') : '' }}</dd></div>
          <div v-if="row.group_name"><dt>{{ t('dashboard.group') }}</dt><dd>{{ row.group_name }}</dd></div>
          <div v-if="row.platform"><dt>{{ t('usage.errors.platform') }}</dt><dd>{{ row.platform }}</dd></div>
        </template>
        <template v-else>
          <div v-if="row.api_key?.name"><dt>{{ t('usage.errors.keyName') }}</dt><dd>{{ row.api_key.name }}</dd></div>
          <div v-if="usageMedia(row)"><dt>{{ t('video.' + usageMedia(row) + 'Use') }}</dt><dd>{{ [usageUnit(row, t), usageDetails(row)].filter(Boolean).join(' · ') || '—' }}</dd></div>
          <div v-else><dt>{{ t('dashboard.tokens') }}</dt><dd>{{ Number.isFinite(row.input_tokens) && Number.isFinite(row.output_tokens) ? reading(row.input_tokens + row.output_tokens, 'total_tokens') : '—' }}</dd></div>
          <div v-if="!usageMedia(row)"><dt>{{ t('dashboard.input') }} / {{ t('dashboard.output') }}</dt><dd>{{ reading(row.input_tokens, 'total_tokens') }} / {{ reading(row.output_tokens, 'total_tokens') }}</dd></div>
          <div v-if="row.image_count && !usageMedia(row)"><dt>{{ t('usage.imageCount') }}</dt><dd>{{ row.image_count }}</dd></div>
          <div v-if="row.duration_ms != null"><dt>{{ t('usage.duration') }}</dt><dd>{{ row.duration_ms }} ms</dd></div>
          <div v-if="row.first_token_ms != null"><dt>{{ t('usage.firstToken') }}</dt><dd>{{ row.first_token_ms }} ms</dd></div>
          <div v-if="row.request_id" class="request-id">
            <dt>{{ t('dashboard.requestId') }}</dt>
            <dd>
              <code>{{ row.request_id }}</code>
              <button type="button" class="tide-copy" :class="{ 'is-copied': copiedId === row.id }"
                :aria-label="t('dashboard.copyRequestId')" @click="copy(row.request_id, row.id)">
                <Icon :name="copiedId === row.id ? 'check' : 'copy'" size="sm" aria-hidden="true" />
                <span aria-live="polite">{{ copiedId === row.id ? t('dashboard.lens.copied') : failedId === row.id ? t('common.copyFailed') : t('common.copy') }}</span>
              </button>
            </dd>
          </div>
        </template>
      </dl>
    </details>
  </section>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { vTideTrack } from '@/components/common/tideTrack'
import { useCopyFeedback } from '@/composables/useCopyFeedback'
import { formatDateTime } from '@/utils/format'
import { reading } from './usageLens'
import { usageCharge, usageDetails, usageMedia, usageName, usageUnit } from '@/features/media/usage'
import type { UsageLog, UserErrorRequest } from '@/types'
import DashboardNotice from './DashboardNotice.vue'

const modes = ['usage', 'errors'] as const
type Mode = typeof modes[number]
const props = defineProps<{
  mode: Mode
  allowErrors: boolean
  data: (UsageLog | UserErrorRequest)[]
  loading: boolean
  failed: boolean
  startDate: string
  endDate: string
}>()
defineEmits<{ 'update:mode': [value: Mode]; retry: [] }>()
const { t } = useI18n()
const { copiedId, failedId, copy, reset } = useCopyFeedback()
const activeMode = computed(() => props.allowErrors ? props.mode : 'usage')
const records = computed(() => props.data.filter(row => ('status_code' in row) === (activeMode.value === 'errors')))
watch([activeMode, () => props.data, () => props.loading, () => props.failed], reset)
</script>

<style scoped>
.recent-panel { container: recent / inline-size; overflow-wrap: anywhere; }
.request-id button { display: inline-flex; align-items: center; gap: .375rem; min-height: 2.75rem; color: var(--link); padding-inline: .5rem; border-radius: var(--control-radius); }
.request-id button:hover { text-decoration: underline; }
.recent-panel > header { column-gap: .625rem; }
.caption { display: block; color: var(--muted); font-size: .75rem; margin-top: .15rem; }
.request-modes { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 1rem 0 .75rem; gap: .25rem; padding: 3px; border-radius: .875rem; background: var(--well); }
.request-modes button { min-height: 2.75rem; color: var(--muted); font-size: .85rem; border-radius: .675rem; }
.request-modes [aria-pressed='true'] { color: var(--link); font-weight: 650; background: var(--panel); box-shadow: var(--panel-shadow); }
.request-modes button:hover { color: var(--link); }
.recent-panel > .caption + :not(.request-modes) { margin-top: 1rem; }
.empty { padding: 3rem 0; text-align: center; font-size: .875rem; color: var(--muted); }
details + details { border-top: 1px solid var(--line); }
summary {
  display: grid;
  grid-template-columns: 2rem minmax(0, 1fr) minmax(0, auto) 1.5rem;
  align-items: center;
  gap: .625rem;
  padding: 1rem 0;
  font-size: .875rem;
  cursor: pointer;
  list-style: none;
}
summary::-webkit-details-marker { display: none; }
summary strong { font-weight: 600; }
.text-right { text-align: end; }
.signal { width: 2rem; height: 2rem; color: var(--link); border-radius: .65rem; background: var(--well); }
.issue .signal, .issue .text-right strong { color: #ad3538; }
html.dark .issue .signal, html.dark .issue .text-right strong { color: #ffabab; }
.arrow { color: var(--muted); justify-self: center; width: 1rem; height: 1rem; }
summary:hover, details[open] summary { color: var(--link); }
details[open] .arrow { transform: rotate(180deg); }
dl { background: var(--well); padding: .875rem; border-radius: var(--control-radius); font-size: .8125rem; margin-bottom: .75rem; border-inline-start: 2px solid var(--swell); }
.issue dl { border-inline-start-color: var(--solar); }
dl div, .request-id dd { display: flex; justify-content: space-between; gap: .25rem .75rem; align-items: baseline; flex-wrap: wrap; }
dl div + div { margin-top: .5rem; }
dt { color: var(--muted); }
dl .request-id { display: block; padding-top: .625rem; border-top: 1px solid var(--line); }
.request-id code { user-select: all; min-width: 0; overflow-wrap: anywhere; font-size: .78rem; }
@container recent (max-width: 23.5rem) {
  summary { grid-template-columns: 2rem minmax(0, 1fr) 1.5rem; gap: .375rem .625rem; }
  summary .text-right { grid-column: 2; display: flex; flex-wrap: wrap; gap: .125rem .5rem; align-items: baseline; text-align: start; }
  .arrow { grid-area: 1 / 3 / 3 / 4; }
}
@media (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .arrow, .signal { transition: transform .27s var(--ease-tide), color .22s; }
  summary:is(:hover, :focus-visible) .signal { transform: scale(1.08); }
  details[open] dl { animation: inspect .28s var(--ease-tide); }
  @keyframes inspect { from { opacity: .55; transform: translateY(-5px); } }
}
@media (forced-colors: active) {
  .request-modes [aria-pressed='true'] { outline: 2px solid Highlight; outline-offset: -4px; }
}
</style>
