<script setup lang="ts">
import { computed } from 'vue'
import { displayAmount as amount, displayCredit } from '@/api/admin/costEstimate'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  count: number
  face: string | null
  credit?: string
  received: string | null
  cost: string | null
  margin: string | null
  basis: string
  lossWarning?: boolean
  unpaid?: boolean
}>()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const rows = computed(() => [
  [zh.value ? '面值合计' : 'Face value', amount(props.face) ?? displayCredit(props.credit, zh.value)],
  [zh.value ? '实收人民币' : 'Cash received', props.unpaid ? (zh.value ? '未收款' : 'Unpaid') : amount(props.received)],
  [zh.value ? '预估上游成本' : 'Estimated cost', amount(props.cost)],
  [zh.value ? '预估毛利' : 'Estimated gross profit',
    amount(props.cost) && amount(props.received) ? amount(props.margin, 'CNY', true) : null]
])
const loss = computed(() => !!rows.value[3][1] && (props.lossWarning || rows.value[3][1]?.startsWith('−')))
</script>

<template>
  <section class="space-y-2 rounded-xl border border-gray-200 p-3 text-sm dark:border-gray-700" aria-live="polite">
    <h3 class="font-semibold">{{ zh ? '本批合计' : 'Batch total' }} · {{ count }} {{ zh ? '张' : 'codes' }}</h3>
    <dl class="grid grid-cols-2 gap-3">
      <div v-for="([label, value], i) in rows" :key="i" class="min-w-0">
        <dt class="text-xs text-gray-600 dark:text-gray-300">{{ label }}</dt>
        <dd class="break-all text-base font-semibold tabular-nums" :class="i === 3 && loss ? 'text-red-700 dark:text-red-300' : ''">
          {{ value ?? (zh ? '待核' : 'Unverified') }}
        </dd>
      </div>
    </dl>
    <p v-if="loss" role="alert" class="rounded-lg bg-red-50 p-2 font-medium text-red-800 dark:bg-red-950 dark:text-red-200">
      {{ zh ? '预计亏本，实收低于上游成本。请核对金额后再生成。' : 'Expected loss. Check the payment before generating codes.' }}
    </p>
    <p class="break-words text-xs text-gray-600 dark:text-gray-300">{{ basis }}</p>
  </section>
</template>
