<template>
  <div role="alert" class="notice">
    <span>{{ message }}</span>
    <button type="button" @click="$emit('retry')">{{ t('dashboard.retry') }}</button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
defineProps<{ message: string }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<style scoped>
.notice {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: .25rem 1rem;
  padding: .5rem 1rem;
  border-inline-start: 3px solid var(--ocean);
  border-radius: var(--control-radius);
  background: var(--well);
  color: var(--ink);
  font-size: .875rem;
}
button { color: var(--link); min-height: 2.75rem; font-weight: 600; text-decoration: underline; }
</style>
