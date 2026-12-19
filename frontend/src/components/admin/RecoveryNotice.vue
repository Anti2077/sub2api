<template>
  <div role="alert" class="recovery tide-enter">
    <Icon name="refresh" size="sm" aria-hidden="true" :class="{ retrying: busy }" />
    <span>{{ message }}</span>
    <button v-if="retryable" type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="$emit('retry')">
      {{ t('common.tryAgain') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ message: string; retryable?: boolean; busy?: boolean }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<style scoped>
.recovery { display: flex; align-items: center; gap: .75rem; flex-wrap: wrap; padding: .8rem 1rem;
  border-inline-start: 3px solid #cf8c39; border-radius: var(--control-radius); background: var(--well); color: var(--ink); font-size: .875rem; }
.recovery span { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
.recovery :deep(svg) { flex-shrink: 0; color: var(--solar-ink); }
.recovery button { margin-inline-start: auto; }
@media (prefers-reduced-motion:no-preference) {
  .recovery .retrying { animation: retry-spin 1.25s linear infinite; }
  @keyframes retry-spin { to { rotate: 360deg; } }
}
</style>
