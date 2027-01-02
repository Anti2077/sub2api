<template>
  <div class="min-w-0 space-y-2 rounded-xl bg-[var(--well)] p-3 text-sm [overflow-wrap:anywhere]">
    <p>{{ t('video.guideKey', { group: publicName(offer.group_name, t(image ? 'video.imageUse' : 'video.videoUse')) }) }}</p>
    <code class="block select-all">GET {{ api.models }}</code>
    <p>{{ t(image ? 'video.imageRequestId' : 'video.guidePost') }}</p>
    <code class="block select-all">{{ api.expected }}: {{ credits(variant.total_cost) }}</code>
    <code class="block select-all">POST {{ api.create }}</code>
    <pre class="whitespace-pre-wrap break-all text-xs">{{ example }}</pre>
    <p v-if="variant.assets.length">{{ t('video.links') }}</p>
    <p v-if="!image">{{ t('video.guideGet') }}</p>
  </div>
</template>
<script setup lang="ts">
import { endpoints } from './protocol'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { publicName, type Product } from './catalog'
import { credits } from '../video/pricing'
import { payload, type Sale } from './variants'
const props = defineProps<{ offer: Product; variant: Sale }>()
const { t } = useI18n()
const image = computed(() => props.offer.unit === 'image')
const api = computed(() => image.value ? endpoints.image : endpoints.video)
const example = computed(() => JSON.stringify(payload(props.offer, props.variant,
  t(image.value ? 'video.imageSample' : 'video.sample'),
  props.variant.assets.flatMap(a => Array.from({ length: a.min }, (_, i) =>
    ({ type: a.type, role: a.role, url: 'https://example.invalid/' + a.role + '/' + a.type + '/' + (i + 1) })))), null, 2))
</script>
