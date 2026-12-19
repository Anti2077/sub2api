<template>
  <div class="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-xl bg-[var(--well)] px-3 py-2">
    <div class="flex flex-wrap items-center gap-2">
      <span v-if="allResultsSelected" class="text-sm font-medium text-primary-900 dark:text-primary-100">
        {{ t('admin.accounts.bulkActions.selectedAll', { count: selectedIds.length }) }}
      </span>
      <span v-else-if="selectedIds.length > 0" class="text-sm font-medium text-primary-900 dark:text-primary-100">
        {{ t('admin.workbench.selected', { count: selectedIds.length }) }}
      </span>
      <span v-else class="text-sm font-medium text-primary-900 dark:text-primary-100">
        {{ t('admin.accounts.bulkEdit.title') }}
      </span>
      <template v-if="selectedIds.length > 0">
        <button
          @click="$emit('select-page')"
          class="text-xs font-medium text-primary-700 hover:text-primary-800 dark:text-primary-300 dark:hover:text-primary-200"
        >
          {{ t('admin.accounts.bulkActions.selectCurrentPage') }}
        </button>
      </template>
      <template v-if="!allResultsSelected && totalResults > selectedIds.length">
        <span v-if="selectedIds.length > 0" class="text-gray-300 dark:text-primary-800">•</span>
        <button
          :disabled="selectingAll"
          @click="$emit('select-all-results')"
          class="text-xs font-medium text-primary-700 hover:text-primary-800 disabled:cursor-not-allowed disabled:opacity-60 dark:text-primary-300 dark:hover:text-primary-200"
        >
          {{
            selectingAll
              ? t('admin.accounts.bulkActions.selectingAll')
              : t('admin.accounts.bulkActions.selectAllResults', { count: totalResults })
          }}
        </button>
      </template>
      <template v-if="selectedIds.length > 0">
        <span class="text-gray-300 dark:text-primary-800">•</span>
        <button
          @click="$emit('clear')"
          class="text-xs font-medium text-primary-700 hover:text-primary-800 dark:text-primary-300 dark:hover:text-primary-200"
        >
          {{ t('admin.accounts.bulkActions.clear') }}
        </button>
      </template>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <button type="button" class="btn btn-secondary btn-sm" :disabled="!totalResults || selectingAll" @click="$emit('edit-filtered')">
        {{ t('admin.workbench.editMatching', { count: totalResults }) }}
      </button>
      <template v-if="selectedIds.length">
        <button type="button" class="btn btn-primary btn-sm" :disabled="selectingAll" @click="$emit('edit-selected')">
          {{ t('admin.workbench.editSelected', { count: selectedIds.length }) }}
        </button>
        <div ref="tray" class="relative ml-auto" @keydown.esc="escapeMenu" @focusout="leave">
          <button ref="trigger" class="btn btn-secondary btn-sm" type="button" :disabled="selectingAll" :aria-expanded="opened"
            :aria-controls="panelId" @click="toggle" @keydown.down.prevent="focusFirst">
            {{ t('common.actions') }}<Icon name="chevronDown" size="sm" />
          </button>
          <div v-show="opened" :id="panelId" class="batch-menu" :class="{ above }" @click.capture="close(true)">
            <button type="button" @click="$emit('manage-tags')">{{ t('admin.accounts.tags.bulkTitle') }}</button>
            <button type="button" @click="$emit('reset-status')">{{ t('admin.accounts.bulkActions.resetStatus') }}</button>
            <button type="button" @click="$emit('refresh-token')">{{ t('admin.accounts.bulkActions.refreshToken') }}</button>
            <button type="button" @click="$emit('probe-upstream-billing')">{{ t('admin.accounts.bulkActions.probeUpstreamBilling') }}</button>
            <button type="button" @click="$emit('toggle-schedulable', true)">{{ t('admin.accounts.bulkActions.enableScheduling') }}</button>
            <button type="button" @click="$emit('toggle-schedulable', false)">{{ t('admin.accounts.bulkActions.disableScheduling') }}</button>
            <button type="button" class="text-red-700 dark:text-red-300" @click="$emit('delete')">
              <Icon name="trash" size="sm" />{{ t('admin.accounts.bulkActions.delete') }}
            </button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import { nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  selectedIds: number[]
  totalResults: number
  selectingAll: boolean
  allResultsSelected: boolean
}>()

defineEmits([
  'manage-tags',
  'delete',
  'edit-selected',
  'edit-filtered',
  'clear',
  'select-page',
  'select-all-results',
  'toggle-schedulable',
  'reset-status',
  'refresh-token',
  'probe-upstream-billing'
])

const { t } = useI18n()
const opened = ref(false)
const above = ref(false)
const tray = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const panelId = useId()
function close(restore = false) {
  opened.value = false
  if (restore) trigger.value?.focus()
}
function escapeMenu(event: KeyboardEvent) {
  if (!opened.value) return
  event.stopPropagation()
  close(true)
}
function leave(event: FocusEvent) {
  if (!tray.value?.contains(event.relatedTarget as Node | null)) close()
}
function outside(event: Event) {
  if (!tray.value?.contains(event.target as Node)) close()
}
function open() {
  const bounds = trigger.value?.getBoundingClientRect()
  above.value = !!bounds && window.innerHeight - bounds.bottom < Math.min(window.innerHeight * .54, 352) + 16 && bounds.top > window.innerHeight - bounds.bottom
  opened.value = true
}
function toggle() {
  if (opened.value) close()
  else open()
}
async function focusFirst() {
  open()
  await nextTick()
  tray.value?.querySelector<HTMLButtonElement>('.batch-menu button')?.focus()
}
watch(() => props.selectedIds, () => close())
onMounted(() => document.addEventListener('pointerdown', outside))
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))
</script>

<style scoped>
.batch-menu {
  position: absolute; z-index: 32; right: 0; top: calc(100% + .4rem); width: min(16rem, 78vw);
  padding: .4rem; border-radius: 14px; border: 1px solid var(--line); background: var(--panel);
  box-shadow: 0 14px 36px #102a4830; max-height: min(54dvh, 22rem); overflow: auto;
}
.batch-menu.above { top: auto; bottom: calc(100% + .4rem); transform-origin: bottom right; }
.batch-menu button { display: flex; align-items: center; gap: .4rem; width: 100%; padding: .6rem .75rem; border-radius: 9px; text-align: start; font-size: .875rem; }
.batch-menu button:hover, .batch-menu button:focus-visible { background: var(--well); }
.batch-menu button:last-child { border-top: 1px solid var(--line); margin-top: .3rem; }
@media (prefers-reduced-motion: no-preference) {
  .batch-menu { transform-origin: top right; animation: unfold .19s var(--ease-tide); }
  @keyframes unfold { from { opacity: 0; transform: translateY(-5px) scale(.98); } }
}
</style>
