<template>
  <div class="min-w-0 space-y-3 text-sm [overflow-wrap:anywhere]">
    <template v-if="selected">
      <div v-if="changing.length" class="grid min-w-0 grid-cols-2 gap-2">
        <label v-for="{field, index} in changing" :key="field" class="min-w-0" :class="{ 'col-span-full': changing.length === 1 || field === 'id' }">
          {{ t('video.fields.' + field) }}
          <select class="input mt-1 w-full min-w-0" :value="selected[field]" :data-field="field"
            @change="change(index, ($event.target as HTMLSelectElement).value)">
            <option v-for="value in choices(index)" :key="value" :value="value">{{ field === 'mode' ? t('video.modes.' + value) : value }}</option>
          </select>
        </label>
      </div>
      <p v-if="fixed.length" class="flex flex-wrap gap-x-3 gap-y-1 text-[var(--muted)]" aria-live="polite">
        <span v-for="{ field } in fixed" :key="field" :data-field="field">{{ field === 'mode' ? t('video.modes.' + selected.mode) : selected[field] }}{{ field === 'seconds' ? ' s' : '' }}</span>
      </p>
      <p v-for="rule in editing ? [] : selected.assets" :key="rule.role + rule.type" class="text-[var(--muted)]">{{ assetLabel(rule, t) }}</p>
      <p class="rounded-xl bg-[var(--well)] px-3 py-2 font-semibold tabular-nums text-[var(--link)]" aria-live="polite">{{ quote(selected, t) }}</p>
    </template>
    <p v-else role="status">{{ t(blocked(offer)) }}</p>
    <details v-if="pending.length">
      <summary class="cursor-pointer py-2 font-medium text-[var(--muted)]">{{ t('video.pendingSpecs') }} ({{ pending.length }})</summary>
      <ul class="max-h-48 divide-y overflow-auto" tabindex="0">
        <li v-for="v in pending" :key="v.id" class="space-y-1 py-2">
          <p>{{ dimensions(v, t) }}</p>
          <p v-for="rule in v.assets" :key="rule.role + rule.type">{{ assetLabel(rule, t) }}</p>
          <strong>{{ t(blocked(offer, v)) }}</strong>
        </li>
      </ul>
    </details>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Product } from './catalog'
import { options, sellable, assetLabel, dimensions, quote, blocked } from './variants'

const props = defineProps<{ offer: Product; modelValue: string; editing?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [id: string] }>()
const { t } = useI18n()
const sales = computed(() => options(props.offer))
const selected = computed(() => sales.value.find(v => v.id === props.modelValue))
const pending = computed(() => props.offer.variants?.filter(v => !sellable(props.offer, v)) ?? [])
type Field = 'mode' | 'quality' | 'size' | 'ratio' | 'resolution' | 'seconds' | 'id'
const fields = computed(() => {
  const keys: Field[] = props.offer.unit === 'image' ? ['mode', 'quality', 'ratio', 'size'] : ['mode', 'resolution', 'ratio', 'seconds']
  if (sales.value.filter(v => keys.every(k => v[k] === selected.value?.[k])).length > 1) keys.push('id')
  return keys
})
// Every option is a projection of rows matching the already selected prefix.
function matching(index: number) {
  const prefix = fields.value.slice(0, index)
  return sales.value.filter(v => prefix.every(k => v[k] === selected.value?.[k]))
}
function choices(index: number) {
  return [...new Set(matching(index).map(v => String(v[fields.value[index]])))]
}
const controls = computed(() => fields.value.map((field, index) => ({ field, index, multiple: choices(index).length > 1 })))
const changing = computed(() => controls.value.filter(c => c.multiple))
const fixed = computed(() => controls.value.filter(c => !c.multiple))
function change(index: number, value: string) {
  const next = matching(index).find(v => String(v[fields.value[index]]) === value)
  if (next) emit('update:modelValue', next.id)
}
</script>
