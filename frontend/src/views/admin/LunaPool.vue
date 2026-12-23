<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { accountFoldersAPI } from '@/api/admin/accountFolders'
import { unitCents } from '@/api/admin/ownerLedger'
import { MAX_ACCOUNT_TAGS, validAccountTags } from '@/utils/accountTags'

const { locale } = useI18n()
const say = (cn: string, en: string) => locale.value.startsWith('zh') ? cn : en
const storageKey = (() => {
  try {
    const user = JSON.parse(localStorage.getItem('auth_user') || 'null')
    if (Number.isSafeInteger(user?.id) && user.id > 0) return 'ledger.luna.tags.' + user.id
  } catch {
    return undefined
  }
})()
const selected = ref<string[]>([])
const match = ref<'any' | 'all'>('any')
const price = ref('0.70')
const search = ref('')
const tags = ref<string[]>([])
const total = ref<number>()
const loading = ref(false)
const counting = ref(false)
const error = ref('')
const saved = ref('')
const expanded = ref(!storageKey)
const remembered = ref(false)
const refresh = ref(0)
const cents = computed(() => unitCents(price.value))
const cost = computed(() => {
  if (total.value === undefined || !cents.value) return undefined
  const amount = total.value * cents.value
  if (!Number.isSafeInteger(amount)) return undefined
  return '¥' + Math.floor(amount / 100) + '.' + String(amount % 100).padStart(2, '0')
})
const choices = computed(() => [...new Set([...selected.value, ...tags.value.filter(tag =>
  tag.toLowerCase().includes(search.value.trim().toLowerCase())).slice(0, 24)])])
function remember() {
  if (!storageKey || !cost.value || error.value || counting.value) return
  try {
    localStorage.setItem(storageKey, JSON.stringify({ tags: selected.value, match: match.value, price: price.value }))
    remembered.value = true
    saved.value = say('已在此浏览器记住，刷新月报时重新匹配。','Saved here. Refresh the report to recount.')
  } catch {
    saved.value = say('浏览器禁止保存，本次试算仍有效。','Storage blocked. This estimate is temporary.')
  }
}
function forget() {
  if (!storageKey) return
  try {
    localStorage.removeItem(storageKey)
    remembered.value = false
    selected.value = []
    match.value = 'any'
    price.value = '0.70'
  } catch {
    saved.value = say('无法清除设置。','Could not remove the saved rule.')
  }
}
if (storageKey) {
  try {
    const rule = JSON.parse(localStorage.getItem(storageKey) || 'null')
    if (Array.isArray(rule?.tags) && rule.tags.length && rule.tags.every((tag: unknown) => typeof tag === 'string') &&
      validAccountTags(rule.tags) && ['all','any'].includes(rule.match) && typeof rule.price === 'string' && unitCents(rule.price)) {
      selected.value = [...new Set<string>(rule.tags)]
      match.value = rule.match
      price.value = rule.price
      remembered.value = true
    }
  } catch {
    expanded.value = false
  }
}
const started = computed(() => expanded.value || selected.value.length > 0)
watch([started, refresh], async ([active], _, cleanup) => {
  if (!active) return
  let stale = false
  cleanup(() => { stale = true })
  tags.value = []
  error.value = ''
  loading.value = true
  try {
    const list = await accountFoldersAPI.tags()
    if (stale) return
    if (!Array.isArray(list) || list.some(row => typeof row?.name !== 'string' || !validAccountTags([row.name]))) throw new Error()
    tags.value = list.map(row => row.name)
  } catch {
    if (!stale) error.value = say('标签读取失败，请检查账号权限。','Could not load tags. Check account access.')
  } finally {
    if (!stale) loading.value = false
  }
}, { immediate: true })
watch([selected, match, price], () => { saved.value = '' })
watch([selected, match, tags, loading], async (_, _previous, cleanup) => {
  total.value = undefined
  counting.value = false
  if (loading.value || !tags.value.length) return
  error.value = ''
  if (!selected.value.length) return
  if (selected.value.some(tag => !tags.value.includes(tag))) {
    error.value = say('所选标签已失效，请重新选择。','A selected tag no longer exists. Reselect tags.')
    return
  }
  let stale = false
  cleanup(() => { stale = true })
  counting.value = true
  try {
    const data = await accountFoldersAPI.preview({ tags: [...selected.value], tag_match: match.value }, { parent_id: null })
    if (stale) return
    if (!Number.isSafeInteger(data?.total) || data.total < 0) throw new Error()
    total.value = data.total
  } catch {
    if (!stale) error.value = say('匹配失败，请检查账号权限。','Match failed. Check account access.')
  } finally {
    if (!stale) counting.value = false
  }
})
</script>

<template>
  <section class="card min-w-0 space-y-3 p-4 text-sm">
    <button type="button" class="flex w-full flex-wrap items-center gap-2 text-left" :aria-expanded="expanded" @click="expanded = !expanded">
      <strong class="text-base">Luna {{ say('号池','pool') }}</strong>
      <span class="text-gray-600 dark:text-gray-300">{{ say('当前存量估算 · 不计入月利润','Current pool estimate · outside monthly profit') }}</span>
      <span class="ml-auto font-semibold text-blue-700 dark:text-blue-300">
        {{ selected.length ? (cost ? total + ' × ¥' + price + ' = ' + cost : say('待核','Unknown')) : say('按标签估算','Match tags') }}
        {{ expanded ? '−' : '+' }}
      </span>
    </button>
    <div v-if="expanded" class="space-y-3">
      <div class="flex flex-wrap items-end gap-3">
        <label class="min-w-0 grow">{{ say('账号标签','Account tags') }}
          <input type="search" class="input" v-model="search" :placeholder="say('搜索已有标签','Search tags')" />
        </label>
        <label>{{ say('匹配条件','Match') }}
          <select v-model="match" class="input">
            <option value="any">{{ say('任一标签','Any tag') }}</option>
            <option value="all">{{ say('全部标签','All tags') }}</option>
          </select>
        </label>
        <label class="w-32">{{ say('单号成本（元）','CNY / account') }}
          <input v-model.trim="price" inputmode="decimal" class="input" :aria-invalid="!cents" />
        </label>
      </div>
      <div class="flex flex-wrap gap-2">
        <label v-for="tag in choices" :key="tag" class="flex min-w-0 cursor-pointer items-center gap-2 rounded-xl border px-3 py-2"
          :class="selected.includes(tag) ? 'border-blue-500 bg-blue-500/10' : 'border-gray-400/40'">
          <input type="checkbox" v-model="selected" :value="tag" :disabled="selected.length >= MAX_ACCOUNT_TAGS && !selected.includes(tag)" />
          <span class="break-all">{{ tag }}</span>
        </label>
        <span v-if="loading">{{ say('正在读取标签…','Loading tags…') }}</span>
        <span v-else-if="!error && !tags.length">{{ say('暂无标签，先在账号管理里打标签。','Add tags in account management first.') }}</span>
        <span v-else-if="!choices.length && !error">{{ say('无匹配标签','No matching tags') }}</span>
      </div>
      <p>{{ say('按账号去重，含停用号。仅估算现有号池，不按请求或模型重复算。','Unique accounts including inactive ones. No per-request or per-model charges.') }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <strong class="mr-auto text-base tabular-nums" role="status">
          {{ !cents ? say('输入正数，最多两位小数','Positive amount, up to two decimals') : counting ? say('匹配中…','Counting…') :
            total === undefined ? (selected.length ? say('待核','Unknown') : say('请选择标签','Select tags')) :
            total + say(' 个号 · ',' accounts · ') + (cost || say('金额超出范围','Amount out of range')) }}
        </strong>
        <button v-if="remembered" class="btn btn-secondary" @click="forget">{{ say('清除设置','Forget') }}</button>
        <button v-if="storageKey" class="btn btn-primary" :disabled="!cost || !!error || counting" @click="remember">{{ say('记住设置','Remember here') }}</button>
        <button v-if="!error" class="btn btn-secondary" :disabled="loading" @click="refresh++">{{ say('重新匹配','Recount') }}</button>
      </div>
      <p v-if="saved" role="status">{{ saved }}</p>
    </div>
    <p v-if="error" role="alert">{{ error }} <button class="underline" @click="refresh++">{{ say('重试','Retry') }}</button></p>
  </section>
</template>
