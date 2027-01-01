<template>
  <div class="min-w-0 space-y-2 rounded-xl bg-[var(--well)] p-3 text-sm [overflow-wrap:anywhere]">
    <p>{{ t('video.imageKey', { group: publicName(offer.group_name, t('video.imageUse')) }) }}</p>
    <code class="block select-all">POST {{ endpoints.image.create }}</code>
    <p>{{ t('video.imageRequestId') }}</p>
    <pre class="whitespace-pre-wrap break-all text-xs">{{ JSON.stringify(example, null, 2) }}</pre>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { imageExample, endpoints } from './protocol'
import { useI18n } from 'vue-i18n'
import { publicName, sizes, type ImageOffer } from './catalog'
const props = defineProps<{ offer: ImageOffer; size?: string }>()
const { t } = useI18n()
const example = computed(() => imageExample(props.offer, props.size || sizes(props.offer)[0], t('video.imageSample')))
</script>
