<template>
  <button v-if="smokeAvailable" type="button" class="smoke-toggle" :class="{ compact }"
    :aria-label="label" :title="label" @click="toggleSmoke">
    <svg viewBox="0 0 20 20" width="16" height="16" fill="currentColor" aria-hidden="true">
      <path :d="smokePaused ? 'M5 3 17 10 5 17Z' : 'M5 4h3v12H5zm7 0h3v12h-3z'" />
    </svg>
    <span v-if="!compact">{{ label }}</span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { smokeAvailable, smokePaused, toggleSmoke } from './smokeMotion'

defineProps<{ compact?: boolean }>()
const { t: translate } = useI18n()
const label = computed(() => translate(smokePaused.value ? 'accessPanel.playArt' : 'accessPanel.pauseArt'))
</script>

<style scoped>
.smoke-toggle { display: flex; align-items: center; gap: .5rem; }
.smoke-toggle.compact {
  flex: none; width: 44px; height: 44px; justify-content: center; border-radius: var(--control-radius);
  color: var(--muted);
}
.smoke-toggle.compact:is(:hover, :focus-visible) { color: var(--link); background: var(--well); }
</style>
