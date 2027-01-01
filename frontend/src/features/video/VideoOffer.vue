<template>
  <article class="card flex min-w-0 flex-col gap-3 p-4 [overflow-wrap:anywhere] sm:p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="tide-kicker">{{ publicName(offer.group_name, t(offer.unit === 'image' ? 'video.imageUse' : 'video.videoUse')) }}</span>
      <span class="rounded-lg bg-[var(--well)] px-3 py-1 text-sm font-semibold tabular-nums text-[var(--link)]"
        aria-live="polite">{{ priceLabel(offer, resolution, t) }}</span>
    </div>
    <MediaSummary :offer="offer" />
    <div class="flex flex-wrap gap-2">
      <button v-for="tier in sizes(offer)" :key="tier" type="button" class="btn min-h-11 max-w-full whitespace-normal"
        :class="tier === resolution ? 'btn-primary' : 'btn-secondary'" :aria-pressed="tier === resolution"
        @click="resolution = tier">{{ tier }}</button>
    </div>
    <div class="mt-auto flex flex-wrap items-center gap-2">
      <RouterLink v-if="offer.unit === 'image'" class="btn btn-primary min-h-11"
        :to="{ path: '/keys', query: { image: offer.model, group: offer.group_id, size: resolution } }">
        {{ t('video.createImageKey') }} <span aria-hidden="true">→</span>
      </RouterLink>
      <RouterLink v-else class="btn btn-primary min-h-11" :to="{ path: '/keys', query: {
        video: offer.model, group: offer.group_id, resolution
      } }">{{ t('video.useNow') }} <span aria-hidden="true">→</span></RouterLink>
      <button class="btn btn-secondary min-h-11" type="button" :aria-expanded="guide" @click="guide = !guide">
        {{ t('video.guide') }}
      </button>
    </div>
    <template v-if="guide">
      <ImageGuide v-if="offer.unit === 'image'" :offer="offer" :size="resolution" />
      <VideoGuide v-else :offer="offer" :resolution="resolution" />
    </template>
  </article>
</template>
<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { priceLabel, publicName, sizes, type Product } from '../media/catalog'
import MediaSummary from '../media/MediaSummary.vue'
import ImageGuide from '../media/ImageGuide.vue'
import VideoGuide from './VideoGuide.vue'

const props = defineProps<{ offer: Product }>()
const { t } = useI18n()
const guide = ref(false)
const resolution = ref('')
watch(() => props.offer, offer => {
  resolution.value = sizes(offer)[0]
}, { immediate: true })
</script>
