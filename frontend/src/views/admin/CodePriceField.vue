<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { unitCents, type PriceMode } from '@/api/admin/ownerLedger'

const props = defineProps<{ count: number; price: string; mode: PriceMode }>()
const emit = defineEmits<{ 'update:price': [amount: string]; 'update:mode': [choice: PriceMode] }>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const total = computed(() => {
  const cents = unitCents(props.price)
  if (props.mode === 'gift') return '¥0.00'
  if (!cents || !Number.isInteger(props.count) || props.count < 1 || props.count > 100) return '—'
  return '¥' + (cents * props.count / 100).toFixed(2)
})
const modes = ['paid', 'stock', 'gift'] as const
</script>

<template>
  <fieldset class="space-y-3 rounded-xl bg-blue-50 p-3 text-sm text-blue-950 dark:bg-blue-950/50 dark:text-blue-100">
    <legend class="sr-only">{{ zh ? '售码方式' : 'Sale type' }}</legend>
    <div class="flex rounded-lg bg-white/70 p-1 dark:bg-black/20">
      <button v-for="(item,index) in modes" :key="item" type="button"
        class="min-h-9 flex-1 rounded-md font-medium aria-pressed:bg-blue-600 aria-pressed:text-white"
        :aria-pressed="mode === item" @click="emit('update:mode',item)">
        {{ (zh ? ['已收款','先备码','免费送'] : ['Paid','Stock','Gift'])[index] }}
      </button>
    </div>
    <label v-if="mode !== 'gift'" class="block">
      {{ mode === 'paid' ? (zh ? '每张实收（元）' : 'Paid per code (CNY)') : (zh ? '每张售价（选填）' : 'Price each (optional)') }}
      <input :value="price" @input="emit('update:price', ($event.target as HTMLInputElement).value.trim())" inputmode="decimal" class="input mt-1" placeholder="0.00"
        :required="mode === 'paid'" :aria-invalid="!!price && !unitCents(price)" />
    </label>
    <p v-if="mode !== 'gift' && price && !unitCents(price)" role="alert">
      {{ zh ? '请填正数，最多两位小数。免费请选「免费送」。' : 'Positive amount, up to two decimals. Use Gift for free codes.' }}
    </p>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span>{{ mode === 'stock' ? (zh ? '预计总价 · 不计收款' : 'Expected only') : (zh ? '本批实收' : 'Cash received') }}</span>
      <strong class="text-lg tabular-nums">{{ total }}</strong>
    </div>
  </fieldset>
</template>
