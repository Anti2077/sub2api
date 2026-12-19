<template>
  <div v-tide-track class="chart-switch tide-choice" role="group" :aria-label="label">
    <button v-for="choice in options" :key="choice.value" type="button" :aria-pressed="choice.value === modelValue"
      @click="emit('update:modelValue', choice.value)">{{ choice.label }}</button>
  </div>
</template>

<script setup lang="ts" generic="Value extends string">
import { vTideTrack } from '@/components/common/tideTrack'

defineProps<{ label: string; modelValue: Value; options: { value: Value; label: string }[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: Value] }>()
</script>

<style scoped>
.chart-switch { display: flex; flex-wrap: wrap; align-items: stretch; border-radius: .7rem; padding: 3px; background: var(--well); }
button { flex: 1 0 auto; min-height: 32px; padding: .3rem .65rem; font-size: .75rem; font-weight: 550; border-radius: .5rem; color: var(--muted); }
button:hover { color: var(--link); }
button[aria-pressed=true] { background: var(--panel); box-shadow: var(--panel-shadow); color: var(--link); font-weight: 650; }
@media (pointer: coarse) { button { min-height: 44px; } }
@media (forced-colors: active) { button[aria-pressed=true] { outline: 2px solid Highlight; } }
</style>
