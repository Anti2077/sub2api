<template>
  <div class="min-w-0 space-y-2 rounded-xl bg-[var(--well)] p-3 text-sm [overflow-wrap:anywhere]">
    <p>{{ t('video.imageKey', { group: publicName(offer.group_name, t('video.imageUse')) }) }}</p>
    <code class="block select-all">POST /v1/images/generations</code>
    <p v-if="offer.model === 'sr-5.5'">{{ t('video.imageRequestId') }}</p>
    <pre class="whitespace-pre-wrap break-all text-xs">{{ JSON.stringify({
      model: offer.model, prompt: t('video.imageSample'), size: size || sizes(offer)[0],
      ...(offer.model === 'sr-5.5' ? { quality: '1k', n: 1, response_format: 'b64_json' } : {})
    }, null, 2) }}</pre>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { publicName, sizes, type ImageOffer } from './catalog'
defineProps<{ offer: ImageOffer; size?: string }>()
const { t } = useI18n()
</script>
