<template>
  <!-- Primary: saved scopes and counts; secondary: rule management; tertiary:
       explanation. Existing primary/gray/dark tokens and rounded-xl surfaces. -->
  <aside class="flex min-w-0 flex-col rounded-xl border border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-800 " data-testid="account-folder-panel">
    <div class="flex shrink-0 items-center justify-between gap-2">
      <button type="button" class="flex items-center gap-2 text-sm font-semibold text-gray-800 dark:text-gray-100 " :aria-expanded="expanded" @click="expanded = !expanded">
        <Icon name="folder" size="sm" />{{ t('admin.accounts.folders.title') }}
        <Icon name="chevronDown" size="xs"  />
      </button>
      <button type="button" class="rounded p-2 text-primary-600 hover:bg-primary-50 dark:text-primary-400 dark:hover:bg-dark-700" :aria-label="t('admin.accounts.folders.create')" @click="edit()"><Icon name="plus" size="sm" /></button>
    </div>
    <nav v-if="path.length" class="flex flex-wrap items-center text-sm text-primary-600 dark:text-primary-300">
      <button v-for="item in path" :key="item.id" type="button" class="max-w-full truncate p-1" @click="emit('select', String(item.id))">› {{ item.name }}</button>
    </nav>
    <p v-if="modelValue === 'unfiled'" class="text-sm">{{ t('admin.accounts.folders.unfiled') }}</p>
    <div v-show="expanded" class="mt-1" :aria-busy="loading">
      <div class="flex flex-wrap items-center gap-2">
      <button type="button" :class="rowClass('')" :aria-current="modelValue === '' ? 'true' : undefined" @click="emit('select', '')"><span>{{ t('admin.accounts.folders.all') }}</span><span class="text-xs tabular-nums">{{ overview.total }}</span></button>
      <button type="button" :class="rowClass('unfiled')" :aria-current="modelValue === 'unfiled' ? 'true' : undefined" @click="emit('select', 'unfiled')"><span>{{ t('admin.accounts.folders.unfiled') }}</span><span class="text-xs tabular-nums">{{ overview.unfiled }}</span></button>
        <template v-for="item in singles" :key="item.id">
          <div class="flex max-w-full items-center">
            <button type="button" :class="rowClass(String(item.id))" :title="ruleSummary(item)" @click="emit('select', String(item.id))"><Icon name="folder" size="xs" /><span class="truncate">{{ item.name }}</span><span v-if="item.error_count" class="text-red-500" :title="t('admin.accounts.folders.errors', { count:item.error_count })">●</span>{{ item.account_count }}</button>
            <button type="button" class="p-2" :aria-label="t('admin.accounts.folders.manage') + ': ' + item.name" @click="edit(item)"><Icon name="more" size="sm" /></button>
          </div>
        </template>
        <button v-if="groups.length" type="button" class="ml-auto p-2 text-xs text-primary-600 dark:text-primary-300" @click="complete = !complete">{{ t(complete ? 'admin.accounts.folders.compact' : 'admin.accounts.folders.full') }}</button>
      </div>
      <p v-if="error" class="px-2 py-2 text-xs text-red-600" role="alert">{{ error }} <button type="button" class="underline" @click="refresh">{{ t('common.tryAgain') }}</button></p>
      <div class="my-2 border-t border-gray-100 dark:border-dark-700" />
      <div class="folder-grid" :class="{ complete }">
        <section v-for="group in groups" :key="group[0].item.id" :aria-label="group[0].item.name">
          <div v-for="{item, depth, lines} in group" :key="item.id" class="relative">
            <span v-for="(line, index) in lines" :key="index" aria-hidden="true" class="guide" :class="line" :style="{ left: (index * 16 + 12) + 'px' }" />
        <div class="tree-row flex items-center rounded-lg" :style="{ minWidth: (depth * 16 + 226) + 'px', paddingLeft: depth * 16 + 'px' }" :class="modelValue === String(item.id) ? 'bg-primary-50 dark:bg-primary-900/20' : ''">
          <button v-if="children(item.id).length" type="button" class="rounded p-1.5 text-gray-500" :aria-label="item.name" :aria-expanded="!collapsed.has(item.id)" @click="toggle(item.id)"><Icon :name="collapsed.has(item.id) ? 'chevronRight' : 'chevronDown'" size="xs" /></button>
          <Icon name="folder" size="xs" class="ml-2 shrink-0 folder-icon" />
          <button type="button" class="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left text-sm text-gray-700 dark:text-gray-200" :aria-current="modelValue === String(item.id) ? 'true' : undefined" @click="emit('select', String(item.id))"><span class="flex-1 truncate" :title="ruleSummary(item)">{{ item.name }}</span><small v-if="children(item.id).length" class="whitespace-nowrap text-xs text-gray-500 dark:text-gray-300">{{ t('admin.accounts.folders.childCount', { count: children(item.id).length }) }}</small><span v-if="item.error_count" class="h-1.5 w-1.5 rounded-full bg-red-500" :title="t('admin.accounts.folders.errors', { count: item.error_count })" /><span class="text-xs tabular-nums text-gray-500">{{ item.account_count }}</span></button>
          <button type="button" class="rounded p-1.5 text-gray-400 hover:text-primary-600" :aria-label="`${t('admin.accounts.folders.manage')}: ${item.name}`" @click="edit(item)"><Icon name="more" size="sm" /></button>
        </div>
          </div>
        </section>
      </div>
      <p v-if="!loading && !roots.length && !error" class="px-2 py-3 text-xs leading-relaxed text-gray-500">{{ t('admin.accounts.folders.empty') }}</p>
    </div>
    <BaseDialog :show="showEdit" :title="editing ? t('admin.accounts.folders.manage') : t('admin.accounts.folders.create')" width="normal" @close="!busy && (showEdit = false)">
      <form id="account-folder-form" class="space-y-4" @submit.prevent="save">
        <fieldset :disabled="busy" class="space-y-4">
        <label class="block text-sm text-gray-700 dark:text-gray-200">{{ t('admin.accounts.folders.name') }}<input v-model="name" required maxlength="80" class="input mt-2 w-full" /></label>
        <label class="block text-sm text-gray-700 dark:text-gray-200">{{ t('admin.accounts.folders.parent') }}<select :aria-label="t('admin.accounts.folders.parent')" v-model="parentID" class="input mt-2 w-full"><option :value="null">{{ t('admin.accounts.folders.root') }}</option><option v-for="root in parents" :key="root.id" :value="root.id">{{ root.label }}</option></select></label>
        <label v-if="parentID !== null" class="flex items-start gap-2 text-sm">
          <input v-model="rules.inherit_parent" type="checkbox" data-testid="inherit" />
          {{ t('admin.accounts.folders.inherit') }}
        </label>
        <SmartFolderRulesEditor v-model="rules" />
        <p class="input-hint">{{ t('admin.accounts.folders.previewHint') }}</p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="previewLoading" @click="previewRules">{{ t('admin.accounts.folders.preview') }}</button>
        <div v-if="preview" aria-live="polite" class="text-sm text-gray-700 dark:text-gray-200">
          <p>{{ t('admin.accounts.folders.previewCount', { count: preview.total }) }}</p>
          <ul><li v-for="sample in preview.samples" :key="sample.id">{{ sample.name }} · {{ t('admin.accounts.folders.alsoMatches') }}: {{ sample.matching_folder_ids.map(folderName).join(', ') || '—' }}</li></ul>
        </div>
        <label v-if="!hasRules && !rules.inherit_parent" class="flex gap-2 text-sm">
          <input v-model="container" type="checkbox" data-testid="container" />
          {{ t('admin.accounts.folders.container') }}
        </label>
        </fieldset>
        <p v-if="formError" class="text-sm text-red-600" role="alert">{{ formError }}</p>
      </form>
      <template #footer>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex gap-2"><button v-if="editing" type="button" class="btn btn-danger btn-sm" :disabled="busy" @click="showDelete = true">{{ t('common.delete') }}</button><button v-if="editing && ancestors(editing.id).length < 16" type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="edit(undefined, editing.id)">{{ t('admin.accounts.folders.createChild') }}</button></div>
          <button type="submit" form="account-folder-form" class="btn btn-primary btn-sm" :disabled="busy || !name.trim() || !validScope">{{ busy ? t('common.saving') : t('common.save') }}</button>
        </div>
      </template>
    </BaseDialog>
    <ConfirmDialog :show="showDelete" :title="t('admin.accounts.folders.delete')" :message="t('admin.accounts.folders.deleteHint', { name: editing?.name, count: descendants.length })" :confirm-text="t('common.delete')" @confirm="remove" @cancel="showDelete = false" />
    <BaseDialog :show="showTags" :title="t('admin.accounts.tags.bulkTitle')" width="normal" @close="!busy && (showTags = false)">
      <form id="account-tags-form" class="space-y-4" @submit.prevent="updateTags">
        <p class="text-sm text-gray-500 dark:text-dark-300">{{ t('admin.accounts.selectedCount', { count: tagIDs.length }) }}</p>
        <label class="block"><span class="input-label">{{ t('admin.accounts.tags.operation') }}</span>
          <select :aria-label="t('admin.accounts.tags.operation')" v-model="tagOperation" class="input" :disabled="busy"><option value="add">{{ t('admin.accounts.tags.add') }}</option><option value="remove">{{ t('admin.accounts.tags.remove') }}</option></select>
        </label>
        <AccountTagsInput v-model="tags" :disabled="busy" />
        <p class="input-hint">{{ t('admin.accounts.tags.bulkHint') }}</p>
        <p v-if="formError" class="text-sm text-red-600" role="alert">{{ formError }}</p>
      </form>
      <template #footer><button type="submit" form="account-tags-form" class="btn btn-primary" :disabled="busy || !tags.length">{{ busy ? t('common.saving') : t('common.save') }}</button></template>
    </BaseDialog>
  </aside>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AccountTagsInput from '@/components/account/AccountTagsInput.vue'
import SmartFolderRulesEditor from './SmartFolderRulesEditor.vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { accountFoldersAPI, type AccountFolder, type AccountFolderOverview, type AccountFolderPreview, type AccountFolderRules } from '@/api/admin/accountFolders'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ select: [folder: string]; tagged: []; changed: [] }>()
const { t } = useI18n()
const overview = ref<AccountFolderOverview>({ folders: [], total: 0, unfiled: 0 })
const loading = ref(false), busy = ref(false), error = ref(''), formError = ref('')
const expanded = ref(typeof window !== 'undefined' && window.innerWidth >= 768)
const complete = ref(false)
const showEdit = ref(false), showDelete = ref(false), showTags = ref(false)
const editing = ref<AccountFolder>(), name = ref(''), parentID = ref<number | null>(null)
const rules = ref<AccountFolderRules>({})
const hasRules = computed(() => !!(rules.value.exclude_tags?.length || rules.value.runtime_states?.length || rules.value.platforms?.length || rules.value.tags?.length || rules.value.types?.length || rules.value.statuses?.length || rules.value.name?.trim() || rules.value.tag_state || rules.value.expiry || rules.value.schedulable !== undefined))
const preview = ref<AccountFolderPreview | null>(null), previewLoading = ref(false)
let previewGeneration = 0
const container = ref(false)
const validScope = computed(() => hasRules.value || rules.value.inherit_parent || container.value)
watch(parentID, parent => {
  if (parent === null) delete rules.value.inherit_parent
}, { flush: 'sync' })
watch([rules, parentID, editing], () => {
  preview.value = null
  previewGeneration++
  previewLoading.value = false
  container.value = false
}, { deep: true, flush: 'sync' })
const folderName = (id: number) => overview.value.folders.find(folder => folder.id === id)?.name || String(id)
async function previewRules() {
  const generation = ++previewGeneration
  previewLoading.value = true; preview.value = null; formError.value = ''
  try {
    const result = await accountFoldersAPI.preview(JSON.parse(JSON.stringify(rules.value)), { id: editing.value?.id, parent_id: parentID.value })
    if (generation === previewGeneration) preview.value = result
  } catch { if (generation === previewGeneration) formError.value = t('common.error') }
  finally { if (generation === previewGeneration) previewLoading.value = false }
}
const tags = ref<string[]>([]), tagIDs = ref<number[]>([]), tagOperation = ref<'add' | 'remove'>('add')
const collapsed = ref(new Set<number>())
try {
  const saved: unknown = JSON.parse(localStorage.getItem('account-folders-collapsed') || '[]')
  if (Array.isArray(saved)) collapsed.value = new Set(saved.filter((id): id is number => Number.isInteger(id) && id > 0))
} catch { /* Storage is optional. */ }
const roots = computed(() => overview.value.folders.filter(f => !f.parent_id))
const children = (id: number) => overview.value.folders.filter(f => f.parent_id === id)
const singles = computed(() => roots.value.filter(item => !children(item.id).length))
function ancestors(id: number) {
  const result: AccountFolder[] = []
  let current = overview.value.folders.find(item => item.id === id)
  while (current && !result.includes(current)) {
    result.unshift(current)
    const parent = current.parent_id
    current = overview.value.folders.find(item => item.id === parent)
  }
  return result
}
const descendants = computed(() => {
  const id = editing.value?.id
  return id ? overview.value.folders.filter(f => f.id !== id && ancestors(f.id).some(a => a.id === id)) : []
})
const parents = computed(() => {
  const id = editing.value?.id
  const height = id ? Math.max(1, ...descendants.value.map(f => ancestors(f.id).length - ancestors(id).length + 1)) : 1
  return overview.value.folders.flatMap(f => {
    const chain = ancestors(f.id)
    if (chain.some(a => a.id === id) || chain.length + height > 16) return []
    return [{ id: f.id, label: chain.map(a => a.name).join(' / ') }]
  })
})
const path = computed(() => ancestors(Number(props.modelValue)))
type TreeRow = { item: AccountFolder; depth: number; lines: string[] }
function flatten(item: AccountFolder, lines: string[] = []): TreeRow[] {
  const rows = [{ item, depth: lines.length, lines }]
  if (collapsed.value.has(item.id)) return rows
  const next = lines.map(line => line === 'last' ? 'blank' : line === 'joint' ? 'stem' : line)
  children(item.id).forEach((child, index, list) => {
    rows.push(...flatten(child, [...next, index === list.length - 1 ? 'last' : 'joint']))
  })
  return rows
}
const groups = computed(() => roots.value.filter(item => children(item.id).length).map(item => flatten(item)))
function ruleSummary(folder: AccountFolder) {
  const r = folder.rules || {}
  const parts = [folder.name, ...(r.platforms || []).map(value => CONCRETE_PLATFORM_OPTIONS.find(p => p.value === value)?.label || value), ...(r.tags || []).map(tag => `#${tag}`)]
  if (r.exclude_tags?.length) parts.push(`${t('admin.accounts.folders.excludeTags')}: ${r.exclude_tags.join(', ')}`)
  if (r.runtime_states?.length) parts.push(r.runtime_states.map(value => t(`admin.accounts.folders.runtime.${value}`)).join(', '))
  if (r.name) parts.push(`${t('admin.accounts.folders.nameContains')}: ${r.name}`)
  return parts.join(' · ')
}
const rowClass = (key: string) => ['flex min-w-0 items-center gap-2 rounded-lg px-2 py-2.5 text-left text-sm', props.modelValue === key ? 'bg-primary-50 font-medium text-primary-700 dark:bg-primary-900/20 dark:text-primary-300' : 'text-gray-700 hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-700']
function toggle(id: number) {
  if (collapsed.value.has(id)) collapsed.value.delete(id); else collapsed.value.add(id)
  try { localStorage.setItem('account-folders-collapsed', JSON.stringify([...collapsed.value])) } catch { /* Storage is optional. */ }
}
async function refresh() {
  loading.value = true
  try {
    overview.value = await accountFoldersAPI.overview(); error.value = ''
    if (props.modelValue && props.modelValue !== 'unfiled' && !overview.value.folders.some(f => String(f.id) === props.modelValue)) emit('select', '')
  } catch { error.value = t('admin.accounts.folders.loadFailed') }
  finally { loading.value = false }
}
function edit(folder?: AccountFolder, parent: number | null = null) {
  rules.value = folder?.rules ? JSON.parse(JSON.stringify(folder.rules)) : {}; editing.value = folder; name.value = folder?.name || ''; parentID.value = folder?.parent_id ?? parent; container.value = !!folder && !hasRules.value && !rules.value.inherit_parent; formError.value = ''; showEdit.value = true
}
async function save() {
  if (busy.value || !validScope.value || !name.value.trim()) return
  busy.value = true
  try { await accountFoldersAPI.save({ id: editing.value?.id, name: name.value.trim(), parent_id: parentID.value, rules: rules.value }); showEdit.value = false; await refresh(); emit('changed') }
  catch (err: any) { formError.value = err?.response?.data?.message || err?.message || t('common.error') }
  finally { busy.value = false }
}
async function remove() {
  if (!editing.value || busy.value) return
  busy.value = true
  try { await accountFoldersAPI.delete(editing.value.id); showDelete.value = false; showEdit.value = false; await refresh(); emit('changed') }
  catch { showDelete.value = false; formError.value = t('common.error') }
  finally { busy.value = false }
}
function openTags(ids: number[]) { tagIDs.value = [...ids]; tags.value = []; tagOperation.value = 'add'; formError.value = ''; showTags.value = true }
async function updateTags() {
  if (busy.value || !tags.value.length) return
  busy.value = true
  try { await accountFoldersAPI.updateTags(tagIDs.value, tags.value, tagOperation.value); showTags.value = false; await refresh(); emit('tagged') }
  catch (err: any) { formError.value = err?.response?.data?.message || err?.message || t('common.error') }
  finally { busy.value = false }
}
onMounted(refresh)
defineExpose({ refresh, openTags, overview })
</script>

<style scoped>
.folder-grid {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,19rem),1fr));gap:.75rem;max-height: min(38vh,19rem);overflow:auto}
.folder-grid.complete {max-height:none}
section {--accent:#479cdb;min-width:0;padding-inline:.25rem;max-height:inherit;overflow:auto;scrollbar-width:thin}
section:nth-child(3n+2){--accent:#9977d9}
section:nth-child(3n){--accent:#21a682}
.folder-icon {color:var(--accent)}
.tree-row:hover,.tree-row:focus-within{background:color-mix(in srgb,var(--accent) 10%,transparent)}
.tree-row:has([aria-current]){box-shadow:inset 3px 0 var(--accent)}
.guide{position:absolute;inset-block:0;border-left:1px solid #8294aa80;pointer-events:none}
.blank{display:none}
.last{bottom:50%}
.last::after,.joint::after{content:"";position:absolute;top:50%;width:10px;border-top:1px solid #8294aa80}
.last::after{top:100%}
@media(max-width:767px){section{max-height:none;overflow:auto}}
</style>
