<template>
  <article class="card flex min-w-0 flex-col gap-3 p-4 [overflow-wrap:anywhere] sm:p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="tide-kicker">{{ t('video.video') }} · {{ offer.group_name }}</span>
      <span class="rounded-lg bg-[var(--well)] px-3 py-1 text-sm font-semibold text-[var(--link)]">
        {{ offer.price_cny ? t('video.rmb', { price: offer.price_cny }) : t('video.request') }}
      </span>
    </div>
    <h3 class="text-lg font-semibold">{{ offer.model }}</h3>
    <p class="text-sm text-[var(--muted)]">
      {{ t(offer.supports_image ? 'video.textImage' : 'video.textOnly') }} ·
      {{ offer.durations.join(' / ') }} s · {{ offer.ratios.join(' / ') }}
    </p>
    <div class="flex flex-wrap gap-2">
      <button v-for="(price, tier) in offer.prices" :key="tier" type="button" class="btn min-h-11"
        :class="tier === resolution ? 'btn-primary' : 'btn-secondary'" :aria-pressed="tier === resolution"
        @click="resolution = tier">
        {{ tier === 'default' ? t('video.uniform') : tier }} · {{ t('video.perJob', { price }) }}
      </button>
    </div>
    <div class="mt-auto flex flex-wrap items-center gap-2">
      <RouterLink class="btn btn-primary min-h-11" :to="{ path: '/keys', query: {
        video: offer.model, group: offer.group_id, resolution
      } }">{{ t('video.useNow') }} <span aria-hidden="true">→</span></RouterLink>
      <button class="btn btn-secondary min-h-11" type="button" :aria-expanded="guide" @click="guide = !guide">
        {{ t('video.guide') }}
      </button>
    </div>
    <VideoGuide v-if="guide" :offer="offer" :resolution="resolution" />
  </article>
</template>
<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Offer } from './directory'
import VideoGuide from './VideoGuide.vue'

const props = defineProps<{ offer: Offer }>()
const { t } = useI18n()
const guide = ref(false)
const resolution = ref('')
watch(() => props.offer, offer => {
  resolution.value = offer.prices['720p'] ? '720p' : Object.keys(offer.prices)[0]
}, { immediate: true })
</script>
