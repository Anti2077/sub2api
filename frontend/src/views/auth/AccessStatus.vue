<template>
  <div v-if="failed" role="alert" class="access-error flex flex-wrap items-center justify-between gap-2">
    <span>{{ t('accessPanel.unavailable') }}</span>
    <button type="button" class="btn btn-secondary min-h-11" @click="$emit('retry')">
      <Icon name="refresh" size="sm" class="me-2" />{{ t('home.retry') }}
    </button>
  </div>
  <p v-else role="status" class="text-sm text-[var(--muted)]">{{ t('common.loading') }}</p>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ failed: boolean }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>
