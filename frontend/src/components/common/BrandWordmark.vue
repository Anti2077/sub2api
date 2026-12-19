<template>
  <span class="tide-wordmark" :class="{ inverse }">
    <img v-if="!inverse" class="day" :src="day" :alt="name" width="800" height="112" />
    <img class="night" :src="night" :alt="name" width="800" height="112" />
  </span>
</template>

<script setup lang="ts">
import day from '@/assets/wordmark-light.svg'
import night from '@/assets/wordmark-dark.svg'
defineProps<{ name: string; inverse?: boolean }>()
</script>

<style scoped>
.tide-wordmark { display: block; width: var(--brand-width, 10.5rem); max-width: 100%; }
.tide-wordmark img { width: 100%; height: auto; }
.night, html.dark .day { display: none; }
.inverse .night, html.dark .night { display: block; }
</style>
