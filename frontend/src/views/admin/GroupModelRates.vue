<template>
  <section class="mt-4 border-t border-gray-200 pt-4 dark:border-dark-400">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ t('admin.groups.modelRates.title') }}</h4>
      <button type="button" class="btn btn-secondary" :disabled="rows.length >= 256" @click="rows.push({ model: '', rate: '' })">
        {{ t('admin.groups.modelRates.add') }}
      </button>
    </div>
    <p class="mt-2 text-xs leading-5 text-gray-600 dark:text-gray-300">{{ t('admin.groups.modelRates.hint', { rate: defaultRate }) }}</p>
    <div v-for="(row, index) in rows" :key="index" class="mt-3 flex flex-wrap items-end gap-2">
      <label class="min-w-36 flex-1 text-xs">{{ t('admin.groups.modelRates.model') }}
        <input v-model.trim="row.model" class="input mt-1" required maxlength="200" placeholder="gpt-6.3-astra" />
      </label>
      <label class="w-28 text-xs">{{ t('admin.groups.modelRates.rate') }}
        <input v-model.number="row.rate" type="number" class="input mt-1" required step="0.0001" min="0.0001" max="999999.9999" placeholder="0.12" />
      </label>
      <button type="button" class="btn btn-secondary" @click="rows.splice(index, 1)">{{ t('admin.groups.modelRates.remove') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ModelRateRow } from './groupModelRates'

defineProps<{ defaultRate: number | string | null }>()
const rows = defineModel<ModelRateRow[]>({ required: true })
const { t } = useI18n()
</script>
