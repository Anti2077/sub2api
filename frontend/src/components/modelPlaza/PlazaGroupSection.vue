<template>
  <section
    class="plaza-group overflow-hidden rounded-2xl border bg-white shadow-card dark:bg-dark-800/50"
    @pointerenter="illuminate"
    @pointermove="illuminate"
    @pointerleave="extinguish"
    @pointercancel="extinguish"
    :class="[platformBorderStrongClass(group.platform)]"
  >
    <!-- 分组头部:名称/平台/倍率徽章/专属/订阅徽章 + 描述 -->
    <header class="border-b border-gray-100 px-5 py-4 dark:border-dark-700/60">
      <div class="flex flex-wrap items-center gap-2">
        <GroupBadge
          :name="group.name"
          :platform="group.platform as GroupPlatform"
          :subscription-type="(group.subscription_type || 'standard') as SubscriptionType"
          :rate-multiplier="group.rate_multiplier"
          :user-rate-multiplier="group.user_rate_multiplier ?? null"
          :peak-rate-enabled="group.peak_rate_enabled"
          :peak-start="group.peak_start"
          :peak-end="group.peak_end"
          :peak-rate-multiplier="group.peak_rate_multiplier"
          always-show-rate
        />
        <span
          v-if="group.is_exclusive"
          class="inline-flex items-center gap-1 rounded-md bg-purple-50 px-2 py-0.5 text-xs font-medium text-purple-600 dark:bg-purple-900/20 dark:text-purple-400"
        >
          <Icon name="shield" size="xs" class="h-3 w-3" />
          {{ t('modelPlaza.badges.exclusive') }}
        </span>
        <span
          v-if="group.subscription_type === 'subscription'"
          class="inline-flex items-center rounded-md bg-violet-50 px-2 py-0.5 text-xs font-medium text-violet-600 dark:bg-violet-900/20 dark:text-violet-400"
        >
          {{ t('modelPlaza.badges.subscription') }}
        </span>
      </div>
      <p v-if="group.description" class="mt-2 text-sm text-gray-500 dark:text-dark-400">
        {{ group.description }}
      </p>
      <p
        v-if="peakNote"
        class="mt-1.5 inline-flex items-center gap-1 text-xs text-amber-600 dark:text-amber-400"
      >
        <Icon name="clock" size="xs" class="h-3 w-3" />
        {{ peakNote }}
      </p>
      <p
        v-if="longContextNote"
        class="mt-1.5 flex items-center gap-1 text-xs text-gray-500 dark:text-dark-400"
      >
        <Icon name="infoCircle" size="xs" class="h-3 w-3" />
        {{ longContextNote }}
      </p>
    </header>

    <!-- 模型价格表:整行(含 hover 底色/分区底色)顶到卡片边缘,左右留白由表格首列/末列的 padding 提供 -->
    <div>
      <PlazaModelPricingTable
        v-if="group.models.length > 0"
        :models="group.models"
        :platform="group.platform"
        :rate-multiplier="group.rate_multiplier"
        :user-rate-multiplier="group.user_rate_multiplier ?? null"
        :image-rate-independent="group.image_rate_independent"
        :image-rate-multiplier="group.image_rate_multiplier"
        :video-rate-independent="group.video_rate_independent"
        :video-rate-multiplier="group.video_rate_multiplier"
        :peak-window="peakWindow"
        :peak-rate-multiplier="group.peak_rate_multiplier"
      >
        <template #actions="{ model }"><slot name="actions" :model="model" /></template>
      </PlazaModelPricingTable>
      <p v-else class="px-5 py-4 text-center text-sm text-gray-400 dark:text-dark-500">
        {{ t('modelPlaza.detail.noModels') }}
      </p>
    </div>
    <span ref="rim" class="plaza-rim" aria-hidden="true" />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { reduceMotion } from '@/components/common/motionPreference'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import PlazaModelPricingTable from './PlazaModelPricingTable.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import type { GroupPlatform, SubscriptionType } from '@/types'
import { platformBorderStrongClass } from '@/utils/platformColors'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { useAppStore } from '@/stores/app'

const props = defineProps<{
  group: ModelPlazaGroup
}>()

const rim = ref<HTMLElement>()
let motion: MediaQueryList | undefined
let frame = 0

function extinguish() {
  cancelAnimationFrame(frame)
  rim.value?.style.removeProperty('opacity')
}

function illuminate(event: PointerEvent) {
  if (reduceMotion.value || event.pointerType !== 'mouse' || !window.matchMedia) return
  if (!motion) {
    motion = window.matchMedia('(hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none)')
    motion.addEventListener?.('change', extinguish)
  }
  if (!motion.matches) return
  const host = event.currentTarget as HTMLElement
  const { clientX, clientY } = event
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    const edge = rim.value
    const bounds = host.getBoundingClientRect()
    if (!edge || !bounds.width || !bounds.height) return
    const horizontal = (clientX - bounds.left) / bounds.width * 2 - 1
    const vertical = (clientY - bounds.top) / bounds.height * 2 - 1
    const radius = Math.max(Math.abs(horizontal), Math.abs(vertical))
    if (!radius) return extinguish()
    edge.style.setProperty('--beam-x', `${50 + 50 * horizontal / radius}%`)
    edge.style.setProperty('--beam-y', `${50 + 50 * vertical / radius}%`)
    edge.style.opacity = String(Math.min(1, radius * 3))
  })
}

watch(reduceMotion, extinguish, { flush: 'sync' })
onBeforeUnmount(() => {
  motion?.removeEventListener?.('change', extinguish)
  extinguish()
})

const { t } = useI18n()
const appStore = useAppStore()

/** 高峰窗口描述(含倍率与服务器时区标注);分组未启用高峰为空串。 */
const peakWindow = computed(() => {
  if (!hasPeakRate(props.group)) return ''
  return formatPeakRateWindow(
    props.group,
    serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset)
  )
})

const peakNote = computed(() => {
  if (!peakWindow.value) return ''
  return t('modelPlaza.detail.peakNote', {
    window: peakWindow.value,
    multiplier: props.group.peak_rate_multiplier
  })
})

/**
 * 分组关闭了长上下文阶梯、但组内有模型官方带阶梯时提示:实付列只展示基础档,
 * 官方阶梯仅供参考。字段缺失(旧后端)不提示。
 */
const longContextNote = computed(() => {
  if (props.group.long_context_pricing_enabled !== false) return ''
  const hasOfficialLadder = props.group.models.some(
    (m) => (m.official_pricing?.intervals?.length ?? 0) > 1
  )
  return hasOfficialLadder ? t('modelPlaza.detail.longContextDisabledNote') : ''
})
</script>

<style scoped>
.plaza-group { position: relative; isolation: isolate; }
.plaza-rim { display: none; pointer-events: none; }
.plaza-group:focus-within { border-color: var(--focus); }
@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .plaza-group { transition: border-color .25s, box-shadow .3s; }
  .plaza-group:hover { box-shadow: 0 12px 32px -21px #3274e78c; }
  @supports (mask-composite: exclude) or (-webkit-mask-composite: xor) {
    .plaza-rim {
      display: block; position: absolute; inset: 0; z-index: 10; opacity: 0;
      border-radius: inherit; padding: 2px; transition: opacity .16s ease-out;
      background: radial-gradient(circle 128px at var(--beam-x, 50%) var(--beam-y, 0%), var(--solar) 0, var(--solar-light) 9%, #68caff 27%, #3282ee 51%, transparent 100%);
      -webkit-mask: linear-gradient(black 0 0) content-box, linear-gradient(black 0 0);
      -webkit-mask-composite: xor;
      mask: linear-gradient(black 0 0) content-box, linear-gradient(black 0 0);
      mask-composite: exclude;
    }
  }
}
</style>
