<template>
  <div class="min-w-0 space-y-1.5 text-sm [overflow-wrap:anywhere]">
    <h3 class="flex items-center gap-2 font-semibold">
      <MediaIcon :kind="offer.unit === 'image' ? 'image' : 'video'" :product="offer" />
      <span>{{ offer.model }}</span>
    </h3>
    <template v-if="offer.variants">
      <p v-if="compact && first" class="text-[var(--muted)]">{{ dimensions(first, t) }}</p>
      <p v-if="compact && first" class="font-semibold text-[var(--link)]">{{ quote(first, t) }}
        <span class="font-normal text-[var(--muted)]"> · {{ t('video.specCount', { count: options(offer).length }) }}</span>
      </p>
    </template>
    <p v-else-if="offer.unit === 'image'" class="text-[var(--muted)]">
      {{ [offer.supports_edit ? t('video.withEdit') : t('video.imageUse'), offer.qualities?.join(' / '),
        offer.max_images && t('video.maximum', { count: offer.max_images })].filter(Boolean).join(' · ') }}
    </p>
    <p v-else class="text-[var(--muted)]">{{ t(offer.supports_image ? 'video.textImage' : 'video.textOnly') }}
      · {{ offer.durations.join(' / ') }} s · {{ offer.ratios.join(' / ') }}</p>
    <p v-for="size in compact && !offer.variants ? sizes(offer) : []" :key="size" class="flex flex-wrap justify-between gap-1">
      <span>{{ size }}</span><strong class="text-[var(--link)]">{{ priceLabel(offer, size, t) }}</strong>
    </p>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MediaIcon from './MediaIcon.vue'
import { priceLabel, sizes, type Product } from './catalog'
import { computed } from 'vue'
import { options, dimensions, quote } from './variants'
const props = defineProps<{ offer: Product; compact?: boolean; preferred?: string }>()
const first = computed(() => options(props.offer).find(v => v.id === props.preferred) ?? options(props.offer)[0])
const { t } = useI18n()
</script>
