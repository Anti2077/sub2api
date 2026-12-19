<template>
  <div class="measure" role="group" :aria-label="t('dashboard.lens.metric')" :style="{ '--step': position }">
    <button v-for="item in metrics" :key="item.key" type="button" :aria-pressed="item.key === metric"
      :data-metric="item.key" @click="metric = item.key">
      <span aria-hidden="true" />{{ t(item.label) }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { metrics, type UsageMetric } from './usageLens'

const { t } = useI18n()
const metric = defineModel<UsageMetric>({ required: true })
const position = computed(() => metrics.findIndex(item => item.key === metric.value))
</script>

<style scoped>
.measure {
  display: inline-grid; grid-template-columns: repeat(3, minmax(0, 1fr)); isolation: isolate;
  background: var(--well); border-radius: .875rem; padding: 3px; position: relative; max-width: 100%;
}
.measure::before {
  content: ''; position: absolute; inset-block: 3px; left: 3px; width: calc((100% - 6px) / 3);
  background: var(--panel); box-shadow: 0 2px 5px #071d3917, inset 0 0 0 1px var(--line);
  border-radius: .68rem; transform: translateX(calc(100% * var(--step))); z-index: -1;
}
button {
  display: inline-flex; align-items: center; justify-content: center; gap: .35rem; padding: .25rem .7rem;
  font-size: .8rem; min-height: 2.35rem; color: var(--muted); font-weight: 550; border-radius: .68rem;
}
button:is(:hover,[aria-pressed=true]) { color: var(--ink); }
button[aria-pressed=true] { font-weight: 700; }
button span { background: #509aff; border-radius: 50%; width: .42rem; height: .42rem; flex: none; }
[data-metric=actual_cost] span { background: #ee9b47; }
[data-metric=requests] span { background: #1eb59b; }
@media (prefers-reduced-motion: no-preference) {
  .measure::before { transition: transform .36s var(--ease-tide); }
  button, button span { transition: color .2s, transform .22s var(--ease-tide); }
  button:hover span { transform: scale(1.36); }
}
@media (pointer: coarse) { button { min-height: 2.75rem; } }
@media (forced-colors: active) { [aria-pressed=true] { outline: 2px solid Highlight; outline-offset: -3px; } }
@container (max-width: 20rem) { .measure { width: 100%; } button { padding-inline: .15rem; } button span { display: none; } }
</style>
