<template>
  <div class="min-w-0 space-y-2 rounded-xl bg-[var(--well)] p-3 text-sm [overflow-wrap:anywhere]">
    <p>{{ t('video.guideKey', { group: publicName(offer.group_name, t('video.videoUse')) }) }}</p>
    <code class="block select-all">GET {{ endpoints.video.models }}</code>
    <p>{{ t('video.guidePost') }}</p>
    <code class="block select-all">POST {{ endpoints.video.create }}</code>
    <pre class="whitespace-pre-wrap break-all text-xs">{{ example }}</pre>
    <p>{{ t('video.guideGet') }}</p>
    <code class="block select-all">GET {{ endpoints.video.create }}/{id}</code>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Offer } from './directory'
import { publicName, sizes } from '../media/catalog'
import { endpoints } from '../media/protocol'
import { serialize } from './client'

const props = defineProps<{ offer: Offer; resolution?: string }>()
const { t } = useI18n()
const example = computed(() => {
  const tier = props.resolution || sizes(props.offer)[0]
  return JSON.stringify(serialize(props.offer, t('video.sample'), props.offer.durations[0],
    props.offer.ratios[0], tier, ''), null, 2)
})
</script>
