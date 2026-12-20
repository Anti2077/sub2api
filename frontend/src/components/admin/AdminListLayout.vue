<template>
  <TablePageLayout class="admin-list min-w-0">
    <template #filters>
      <section class="workbench tide-enter" :class="{ pending: loading, failed: failed && !loading }" :aria-label="title" :data-testid="testId">
        <div class="command-row">
          <div class="result-count tide-number" role="status" aria-atomic="true">
            <svg aria-hidden="true" :class="{ sounding: loading }" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor">
              <circle cx="12" cy="12" r="9" stroke-dasharray="12 2.14" />
              <path d="M12 0v4m0 16v4M0 12h4m16 0h4M8 17l3-7 5-3-3 7z" />
              <path d="M11 10l5-3-3 7z" fill="currentColor" />
            </svg>
            <span v-if="loading">{{ t('common.loading') }}</span>
            <span v-else-if="failed">{{ t('common.error') }}</span>
            <span v-else>{{ t('admin.workbench.matches', { count: total }) }}</span>
          </div>
          <button ref="toggle" type="button" class="filter-toggle" :aria-expanded="expanded"
            :aria-controls="filterId" @click="expanded = !expanded">
            <Icon name="filter" size="sm" />{{ t('admin.workbench.filters') }}
            <span v-if="count" :key="count" class="counter tide-number">{{ count }}</span>
            <span class="chevron" aria-hidden="true"><Icon name="chevronDown" size="xs" /></span>
          </button>
          <button v-if="count" type="button" class="reset" :disabled="busy" @click="clearFilters">
            {{ t('admin.workbench.reset') }}
          </button>
          <div class="tools"><slot name="tools" /></div>
        </div>
        <slot name="scope" />
        <div v-show="expanded" :id="filterId" class="filter-row" :inert="busy">
          <slot name="filters" />
        </div>
        <slot name="notice" />
        <RecoveryNotice v-if="failed" class="failure" retryable :busy="loading || busy" :message="t('admin.workbench.loadFailed')" @retry="retry" />
      </section>
      <slot name="selection" />
    </template>
    <template #table><slot name="table" /></template>
    <template #pagination><slot name="pagination" /></template>
  </TablePageLayout>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import RecoveryNotice from './RecoveryNotice.vue'

const props = defineProps<{
  title: string
  total: number
  loading: boolean
  fields: unknown[]
  failed?: boolean
  busy?: boolean
  startCollapsed?: boolean
  testId?: string
}>()
const emit = defineEmits<{ reset: []; retry: [] }>()
const { t } = useI18n()
const expanded = ref(!props.startCollapsed)
const filterId = useId()
const toggle = ref<HTMLButtonElement>()
const count = computed(() => props.fields.filter(value => {
  if (typeof value === 'string') return value.trim() !== ''
  if (Array.isArray(value)) return value.length > 0
  return value != null
}).length)

function retry() {
  toggle.value?.focus({ preventScroll: true })
  emit('retry')
}

function clearFilters() {
  expanded.value = true
  toggle.value?.focus()
  emit('reset')
}
</script>

<style scoped>
.admin-list.table-page-layout {
  gap: .75rem;
  height: auto;
}
@media (min-width: 1024px) {
  .admin-list.table-page-layout { height: calc(100dvh - 8rem); min-height: min-content; }
  .admin-list :deep(.layout-section-scrollable) { min-height: 18rem; }
}
.workbench {
  background: var(--smoke-pane, var(--panel));
  border: 1px solid var(--line);
  border-radius: var(--panel-radius);
  box-shadow: var(--panel-shadow);
  color: var(--ink);
  font-size: .875rem;
}
.workbench.pending { border-color: color-mix(in srgb, var(--link) 48%, var(--line)); }
.workbench.failed { border-color: color-mix(in srgb, var(--solar-ink) 55%, var(--line)); }
.workbench.failed .result-count, .workbench.failed .result-count svg { color: var(--solar-ink); }
.workbench .failure { margin: 0 .625rem .625rem; }
.workbench .chevron { display: inline-flex; }
.filter-toggle[aria-expanded=true] .chevron { rotate: 180deg; }
.command-row, .tools, .result-count, .filter-toggle, .filter-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: .5rem;
  min-width: 0;
}
.command-row, .filter-row { padding: .625rem .875rem; }
.result-count { font-weight: 650; margin-inline-end: .25rem; }
.result-count svg { color: var(--link); }
@media (prefers-reduced-motion: no-preference) {
  .sounding { animation: signal 1s ease-in-out infinite alternate; }
  .workbench, .filter-toggle, .reset { transition: border-color .22s, background-color .22s; }
  .chevron { transition: rotate .23s var(--ease-tide); }
  .counter { animation: tally .24s var(--ease-tide); }
  .filter-row { animation: unpack .22s var(--ease-tide); }
  @keyframes unpack { from { opacity: .15; transform: translateY(-5px); } }
  @keyframes tally { from { opacity: .5; transform: scale(.75); } }
  @keyframes signal { from { transform: rotate(-25deg); } to { transform: rotate(40deg); } }
}
.filter-toggle, .reset {
  min-height: 2.25rem;
  padding-inline: .5rem;
  border-radius: var(--control-radius);
  color: var(--link);
  font-weight: 550;
}
.filter-toggle[aria-expanded=true], .filter-toggle:hover, .reset:hover { background: var(--well); }
.counter { min-width: 1.25rem; padding: .05rem .4rem; border-radius: 1rem; background: var(--link); color: var(--panel); font-size: .75rem; }
.reset:disabled { opacity: .55; cursor: not-allowed; }
.reset:enabled:hover { text-decoration: underline; text-underline-offset: .2em; }
.tools { margin-inline-start: auto; justify-content: flex-end; max-width: 100%; }
.tools:empty { display: none; }
.filter-row { border-top: 1px solid var(--line); }
.filter-row :deep(.admin-fields) {
  width: 100%;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
  align-items: end;
  gap: .5rem;
}
.filter-row :deep(.admin-fields > *) { min-width: 0; width: 100%; }
.workbench :deep(:is(button,input,select):focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
.workbench :deep(.btn) { min-height: 2.375rem; max-width: 100%; white-space: normal; }
@media (max-width: 640px) {
  .command-row, .filter-row { padding: .625rem; }
  .command-row { gap: .375rem; }
  .tools { margin-inline: 0; width: 100%; justify-content: flex-start; }
  .filter-row :deep(.admin-fields) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .filter-row :deep(.admin-fields > :first-child) { grid-column: 1 / -1; }
  .workbench :deep(.btn), .filter-toggle, .reset { min-height: 2.75rem; }
}
@media (max-width: 359px) {
  .filter-row :deep(.admin-fields) { grid-template-columns: minmax(0, 1fr); }
}
</style>
