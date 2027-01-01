<template>
  <div class="space-y-5">
    <ModelServiceNav v-if="embedded" :busy="loading" :failed="error" :model="linkedModel(names)"
      :summary="error ? t('modelPlaza.loadFailed') : t('serviceRail.models', { count: names.length, groups: visibleGroupCount })" />
    <!-- 页头(独立形态下展示标题;后台形态 AppHeader 已有页面标题) -->
    <div v-if="!embedded" data-smoke-quiet>
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="me-auto text-2xl font-bold tracking-tight text-gray-900 dark:text-white sm:text-3xl">{{ t('modelPlaza.title') }}</h1>
        <div class="flex items-center rounded-xl bg-[var(--paper)]">
          <PublicThemeButton />
          <SmokeToggle compact />
        </div>
      </div>
      <p class="mt-1.5 text-sm text-gray-700 dark:text-dark-300">{{ t('modelPlaza.description') }}</p>
    </div>

    <!-- 全局价格说明(管理员配置,Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description rounded-2xl border border-gray-100 bg-white px-5 py-4 text-sm shadow-card dark:border-dark-700/50 dark:bg-dark-800/50"
      v-html="descriptionHtml"
    ></div>

    <!-- 未登录提示 -->
    <p
      v-if="!isAuthenticated"
      class="flex items-center gap-1.5 text-xs text-gray-700 dark:text-dark-300"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      <span role="alert">{{ t('modelPlaza.loadFailed') }}</span>
      <button type="button" class="btn btn-secondary mx-3" @click="$emit('retry')">{{ t('common.tryAgain') }}</button>
    </div>
    <template v-else>
      <div class="flex flex-wrap gap-1 rounded-xl bg-[var(--well)] p-1 sm:w-fit" role="group" :aria-label="t('video.kind')">
        <button v-for="kind in kinds" :key="kind" type="button" :aria-pressed="category === kind"
          class="min-h-11 flex-1 rounded-lg px-1 text-sm font-medium sm:flex-none sm:px-5"
          :class="category === kind ? 'bg-[var(--panel)] text-[var(--link)] shadow-sm' : 'text-[var(--muted)]'"
          @click="category = kind">
          <MediaIcon v-if="kind === 'images' || kind === 'video'" :kind="kind === 'images' ? 'image' : 'video'" />
          {{ t('video.' + kind) }}
        </button>
      </div>
      <!-- 筛选区:平台 → 分组 → 倍率 -->
      <PlazaFilterBar
        class="card p-4"
        :platforms="platforms"
        :groups="groupOptions"
        :rates="rates"
        :platform="selectedPlatform"
        :group-id="selectedGroupId"
        :rate="selectedRate"
        :search="searchQuery"
        @update:platform="selectedPlatform = $event"
        @update:group-id="selectedGroupId = $event"
        @update:rate="selectedRate = $event"
        @update:search="searchQuery = $event"
      />
      <button v-if="searchActive" type="button" class="btn btn-secondary btn-sm" @click="resetFilters">
        <Icon name="refresh" size="sm" />{{ t('serviceRail.reset') }}
      </button>

      <template v-if="category !== 'text'">
        <RouterLink v-if="!isAuthenticated && category === 'video'" class="btn btn-primary"
          :to="{ path: '/login', query: { redirect: '/model-plaza?embedded=1&kind=video' } }">{{ t('video.login') }}</RouterLink>
        <p v-if="busy && category === 'video'" role="status">{{ t('video.loading') }}</p>
        <div v-else-if="failed && category === 'video'" role="alert" class="card p-4">
          {{ t('video.loadError') }}
          <button type="button" class="btn btn-secondary" @click="reload">{{ t('common.tryAgain') }}</button>
        </div>
        <RouterLink v-if="!isAuthenticated && category === 'images'" class="btn btn-primary"
          :to="{ path: '/login', query: { redirect: '/model-plaza?embedded=1&kind=images' } }">{{ t('video.imageLogin') }}</RouterLink>
        <p v-if="loadingImages && category === 'images'" role="status">{{ t('video.loading') }}</p>
        <div v-else-if="imageFailed && category === 'images'" role="alert" class="card p-4">
          {{ t('video.imageErrorList') }}
          <button type="button" class="btn btn-secondary" @click="retryImages">{{ t('common.tryAgain') }}</button>
        </div>
        <div v-if="visibleOffers.length || references.length" class="grid gap-4 lg:grid-cols-2">
          <VideoOffer v-for="item in visibleOffers" :key="(item.media_type || 'video') + item.group_id + '/' + item.model" :offer="item" />
          <article v-for="ref in references" :key="ref.id" class="card min-w-0 space-y-2 p-4 text-sm [overflow-wrap:anywhere]">
            <p class="tide-kicker">{{ ref.name }} · {{ t(ref.disabled ? 'video.disabled' : 'video.reference') }}</p>
            <h3 class="font-semibold"><MediaIcon :kind="ref.kind" /> {{ ref.model }}</h3>
            <p v-for="price in ref.prices" :key="price" class="tabular-nums text-[var(--link)]">{{ price }}</p>
          </article>
        </div>
      </template>
      <!-- 分组分节的模型清单(默认按生效倍率升序) -->
      <div v-if="filteredGroups.length > 0" v-tide-results="filteredGroups" class="space-y-5">
        <PlazaGroupSection v-for="g in filteredGroups" :key="g.id" :group="g">
          <template v-if="showChannels" #actions="{ model }">
            <RouterLink v-if="!model.includes(',')" :to="{ path: '/available-channels', query: { model } }"
              class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-[var(--link)] hover:bg-[var(--well)]"
              :aria-label="t('serviceRail.find', { model })">
              <Icon name="server" size="xs" />{{ t('nav.availableChannels') }}
            </RouterLink>
          </template>
        </PlazaGroupSection>
      </div>
      <div
        v-else-if="!visibleOffers.length && !references.length && (category !== 'images' || (isAuthenticated && !imageFailed && !loadingImages)) && (category !== 'video' || (isAuthenticated && !failed && !busy))"
        role="status" class="rounded-2xl border border-dashed border-gray-300 bg-[var(--panel)] px-5 py-12 text-center text-sm text-[var(--muted)] dark:border-dark-600"
      >
        {{ category === 'images' ? t('video.noImages') : category === 'video' ? t('video.noOffers') : searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { vTideResults } from '@/components/common/tideResults'
import { routeLocationKey } from 'vue-router'
import VideoOffer from '@/features/video/VideoOffer.vue'
import MediaIcon from '@/features/media/MediaIcon.vue'
import { legacyLabel } from '@/features/media/legacy'
import { dimensions, listedSales, quote, restrictProduct, type Listing } from '@/features/media/variants'
import { mediaKind, publicName, type Media, type Product } from '@/features/media/catalog'
import { useImageDirectory, useVideoDirectory } from '@/features/video/directory'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PublicThemeButton from '@/components/publicPages/PublicThemeButton.vue'
import SmokeToggle from '@/components/common/SmokeToggle.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import ModelServiceNav from './ModelServiceNav.vue'
import { useModelSearch } from '@/composables/useModelSearch'
import PlazaGroupSection from './PlazaGroupSection.vue'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)
const appStore = useAppStore()
const showChannels = computed(() => props.embedded && isAuthenticated.value && !authStore.isSimpleMode &&
  !appStore.backendModeEnabled && isFeatureFlagEnabled(FeatureFlags.availableChannels))

const route = inject(routeLocationKey, null)
const kinds = ['all', 'text', 'images', 'video'] as const
const category = ref<typeof kinds[number]>(route?.query.kind === 'video' ? 'video' : route?.query.kind === 'images' ? 'images' : 'all')
const { catalog: offers, busy, failed, reload } = useVideoDirectory(isAuthenticated)
const { catalog: images, busy: loadingImages, failed: imageFailed, reload: retryImages } = useImageDirectory(isAuthenticated)
const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
defineEmits<{ retry: [] }>()
const { searchQuery, matches, linkedModel } = useModelSearch(Boolean(props.embedded))

watch(category, () => {
  selectedPlatform.value = selectedGroupId.value = selectedRate.value = 'all'
})
const searchActive = computed(() => Boolean(searchQuery.value.trim()) || selectedPlatform.value !== 'all' ||
  selectedGroupId.value !== 'all' || selectedRate.value !== 'all')
function resetFilters() {
  selectedPlatform.value = selectedGroupId.value = selectedRate.value = 'all'
  searchQuery.value = ''
}

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

function rowRate(g: ModelPlazaGroup, m: ModelPlazaGroup['models'][number]): number {
  if (m.pricing?.billing_mode === 'image' && g.image_rate_independent) return g.image_rate_multiplier
  if (m.pricing?.billing_mode === 'video' && g.video_rate_independent) return g.video_rate_multiplier
  return g.user_rate_multiplier ?? m.model_rate_multiplier ?? g.rate_multiplier
}

const sources = computed(() => props.response?.groups ?? [])
type Model = ModelPlazaGroup['models'][number]
function kindFor(g: ModelPlazaGroup, m: Model) {
  if ('variants' in m) return mediaKind('', m.media_type)
  const kind = mediaKind('', m.media_type ?? g.media_type, m.pricing?.billing_mode, m.unit)
  if (kind || m.media_type || g.media_type || m.pricing?.billing_mode || g.models.some(row => 'variants' in row)) return kind
  return legacyLabel(m.name)
}
function declaration(m: Model) {
  return { model: m.name, media_type: m.media_type, unit: m.unit, available: m.available, variants: m.variants } as Listing
}
function inCategory(kind?: Media) {
  return category.value === 'all' || category.value === (kind === 'image' ? 'images' : kind ?? 'text')
}
const products = computed<Product[]>(() => [...offers.value, ...images.value].flatMap<Product>(o => {
  const group = sources.value.find(g => g.id === o.group_id)
  const rows = group?.models.filter(m => m.name === o.model) ?? []
  const row = rows[0]
  if (group?.available === false || rows.length > 1 || row?.available === false) return []
  if (row && 'variants' in row) return restrictProduct(o, [declaration(row)]) ?? []
  if (group?.models.some(m => 'variants' in m) || (row?.media_type && row.media_type !== (o.media_type ?? 'video'))) return []
  return [o]
}))
function isProduct(g: ModelPlazaGroup, name: string) {
  return products.value.some(o => o.group_id === g.id && o.model === name)
}
function matchMedia(id: number, model: string) {
  return (selectedGroupId.value === 'all' || selectedGroupId.value === id) &&
    selectedPlatform.value === 'all' && selectedRate.value === 'all' && matches(model)
}
const visibleOffers = computed(() => products.value.filter(o =>
  inCategory(o.unit === 'image' ? 'image' : 'video') && matchMedia(o.group_id, o.model)))

// The public catalog is informational. Only the authenticated directory can enable an action.
const references = computed(() => sources.value.flatMap(g => g.models.flatMap(m => {
  const kind = kindFor(g, m)
  if (!kind || !inCategory(kind) || isProduct(g, m.name) || !matchMedia(g.id, m.name) || !publicName(m.name, '')) return []
  if ('variants' in m) {
    const same = g.models.filter(other => other.name === m.name)
    if (same[0] !== m) return []
    const sales = g.available === false || same.length !== 1 ? [] : listedSales(declaration(m))
    const prices = [...new Set(sales.map(v => dimensions(v, t) + ' · ' + quote(v, t)))]
    return [{ id: g.id + '/' + m.name, kind, model: m.name, group: g.id, prices,
      name: publicName(g.name, t('video.' + kind + 'Use')), disabled: !sales.length }]
  }
  const unit = m.unit ?? (m.pricing?.billing_mode === 'per_request' ? 'request' : kind === 'image' ? 'image' : undefined)
  const intervals = m.pricing?.intervals?.filter(i => i.per_request_price != null)
  const tiers = intervals?.length ? intervals : [{ tier_label: '', per_request_price: m.pricing?.per_request_price }]
  const prices = !unit || !['request', 'image', 'second'].includes(unit) || m.pricing?.billing_mode === 'token' || m.time_pricing?.periods.length || g.peak_rate_enabled ? [] :
    tiers.flatMap(i => {
      const price = (i.per_request_price ?? 0) * rowRate(g, m)
      if (!(price > 0 && Number.isFinite(price))) return []
      return [[publicName(i.tier_label ?? '', ''), +price.toFixed(8) + ' ' + t('video.balance') + ' / ' + t('video.units.' + unit)].filter(Boolean).join(' · ')]
    })
  return [{ id: g.id + '/' + m.name, kind, model: m.name, group: g.id, prices,
    name: publicName(g.name, t('video.' + kind + 'Use')), disabled: m.available === false || g.available === false }]
})))
const textGroups = computed(() => sources.value.map(g => ({ ...g,
  ...(g.models.some(m => 'variants' in m) ? { name: publicName(g.name, t('keys.group')), description: '' } : {}),
  models: g.models.filter(m => !('variants' in m) && (!m.media_type || m.media_type === 'text') && !isProduct(g, m.name) && !kindFor(g, m) && inCategory())
})).filter(g => g.models.length))
const groupOptions = computed(() => {
  const list = new Map<number, { id: number; name: string; platform: string; rates: number[]; kind?: Media }>()
  function add(id: number, name: string, kind: Media) {
    if (!inCategory(kind) || list.has(id)) return
    list.set(id, { id, name: publicName(name, t('video.' + kind + 'Use')), platform: '', rates: [], kind })
  }
  for (const g of textGroups.value) list.set(g.id, { id: g.id, name: g.name, platform: g.platform, rates: g.models.map(m => rowRate(g, m)) })
  for (const o of products.value) add(o.group_id, o.group_name, o.unit === 'image' ? 'image' : 'video')
  for (const g of sources.value) for (const m of g.models) {
    const kind = kindFor(g, m)
    if (kind) add(g.id, g.name, kind)
  }
  return [...list.values()]
})
const platforms = computed(() => [...new Set(groupOptions.value.map(g => g.platform).filter(Boolean))].sort())

/** 全量生效倍率;当前组合下不可用的项由 FilterBar 置灰而非隐藏。 */
const rates = computed(() =>
  [...new Set(groupOptions.value.flatMap((g) => g.rates))].sort((a, b) => a - b)
)

/** 数据刷新后选中的倍率可能不复存在,重置为全部。 */
watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = textGroups.value
  if (selectedPlatform.value !== 'all') {
    groups = groups.filter((g) => g.platform === selectedPlatform.value)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.map((g) => ({ ...g, models: g.models.filter((m) => rowRate(g, m) === selectedRate.value) }))
      .filter((g) => g.models.length > 0)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((model) => matches(model.name)) }))
      .filter((g) => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})
const visibleGroupCount = computed(() => new Set([
  ...references.value.map(r => r.group), ...visibleOffers.value.map(o => o.group_id), ...filteredGroups.value.map(g => g.id)
]).size)
const names = computed(() => [...new Set([
  ...references.value.map(r => r.model), ...visibleOffers.value.map(o => o.model), ...filteredGroups.value.flatMap(group => group.models.map(model => model.name))
])])
</script>

<style scoped>
.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
