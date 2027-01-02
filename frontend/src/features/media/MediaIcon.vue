<template>
  <PlatformIcon v-if="official" platform="openai" size="sm" aria-hidden="true" />
  <svg v-else :data-media="kind" class="inline-block h-[1.2em] w-[1.2em] shrink-0 align-[-0.2em] text-[var(--link)]"
    viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true">
    <template v-if="kind === 'video'">
      <rect x="2" y="5" width="14" height="14" rx="3" />
      <path d="m16 10 6-4v12l-6-4zM7 9.5l4 2.5-4 2.5z" />
    </template>
    <template v-else>
      <rect x="3" y="3" width="18" height="18" rx="3" />
      <circle cx="9" cy="9" r="1.7" />
      <path d="m4 18 5-5 3 3 4-5 5 6" />
    </template>
  </svg>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { Media, Metadata } from './catalog'
import { legacyImage } from './legacy'
const props = defineProps<{ kind: Media; product?: Metadata }>()
const official = computed(() => props.kind === 'image' && !props.product?.variants && props.product?.icon_key === 'openai' &&
  props.product.brand?.toLowerCase() === 'openai' && legacyImage(props.product.model))
</script>
