<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PrismCard from '@/components/common/PrismCard.vue'

const props = defineProps<{
  cards: { label: string; amount: string; numeric: number | null }[]
  costs?: { known_requests: string; unknown_requests: string }
}>()
const { locale } = useI18n()
const say = (cn: string, en: string) => locale.value.startsWith('zh') ? cn : en
const colors = ['#17b298', '#427dfa', '#7894ff', '#8867f6', '#f4a540']
const bars = computed(() => [1, 2, 3, 4, 0].map(index => {
  const card = props.cards[index]
  return { ...card, color: (card.numeric ?? 0) < 0 ? '#ef606a' : colors[index] }
}))
const peak = computed(() => Math.max(...bars.value.map(bar => Math.abs(bar.numeric ?? 0))))
const coverage = ref(false)
function count(value?: string) {
  return typeof value === 'string' && /^\d+$/.test(value) && Number.isSafeInteger(Number(value)) ? Number(value) : null
}
const slices = computed(() => {
  if (!coverage.value) return [3, 4].map(index => ({ ...props.cards[index], color: colors[index] }))
  return [count(props.costs?.known_requests), count(props.costs?.unknown_requests)].map((numeric, index) => ({
    numeric, color: index ? '#f4a540' : '#427dfa',
    label: index ? say('成本待核','Unpriced') : say('成本已知','Priced'),
    amount: numeric === null ? say('待核','Unknown') : numeric.toLocaleString(locale.value)
  }))
})
const share = computed(() => {
  const [first, second] = slices.value.map(slice => slice.numeric)
  if (first === null || second === null || first < 0 || second < 0 || !Number.isFinite(first + second)) return null
  if (first + second === 0) return undefined
  return first / (first + second) * 100
})
const percent = computed(() => {
  if (share.value === null) return say('待核','Unknown')
  if (share.value === undefined) return say('暂无','Empty')
  if (share.value > 99.9 && share.value < 100) return '>99.9%'
  if (share.value < 0.1 && share.value > 0) return '<0.1%'
  return Number(share.value.toFixed(1)) + '%'
})
</script>

<template>
  <div class="grid min-w-0 gap-4 lg:grid-cols-5">
    <PrismCard class="lg:col-span-3" :reading="say('本月金额对比','Monthly comparison')">
      <section class="card min-w-0 space-y-3 p-5" data-space>
        <h2 class="flex flex-wrap items-center justify-between gap-2 font-semibold" data-depth="label">
          {{ say('本月经营对比','Monthly comparison') }}
          <span class="text-xs font-normal text-gray-600 dark:text-gray-300">{{ say('已知金额 · 人民币','Known amounts · CNY') }}</span>
        </h2>
        <div v-for="bar in bars" :key="bar.label" class="space-y-1.5" data-space>
          <div class="flex flex-wrap justify-between gap-x-2 text-sm" data-depth="detail">
            <span>{{ bar.label }}</span>
            <strong class="break-all tabular-nums">{{ bar.amount }}</strong>
          </div>
          <div class="h-2 rounded-full bg-slate-400/15" aria-hidden="true" data-depth="meter">
            <div v-if="bar.numeric && peak" class="ledger-bar h-full rounded-full"
              :style="{ width: (Math.abs(bar.numeric) / peak * 100) + '%', backgroundColor: bar.color }" />
          </div>
        </div>
      </section>
    </PrismCard>
    <PrismCard class="lg:col-span-2">
      <section class="card flex min-w-0 flex-col justify-between gap-3 p-5" data-space>
        <div class="flex flex-wrap gap-1 text-sm" data-depth="label">
          <button v-for="(label,index) in [say('成本构成','Cost mix'),say('请求覆盖','Coverage')]" :key="index"
            class="rounded-lg px-3 py-1.5 font-medium" type="button" :aria-pressed="coverage === !!index"
            :class="coverage === !!index ? 'bg-blue-500/15 text-blue-700 dark:text-blue-300' : ''" @click="coverage = !!index">{{ label }}</button>
        </div>
        <div class="relative mx-auto grid h-36 w-36 place-items-center" data-depth="meter">
          <svg viewBox="0 0 120 120" aria-hidden="true" class="absolute inset-0 h-full w-full -rotate-90" fill="none" stroke-width="13">
            <circle cx="60" cy="60" r="51" :stroke="share == null ? '#94a3b833' : slices[1].color" />
            <circle v-if="share != null" cx="60" cy="60" r="51" pathLength="100" :stroke="slices[0].color"
              :stroke-dasharray="share + ' 100'" />
          </svg>
          <div class="text-center" aria-live="polite">
            <strong class="block text-lg tabular-nums">{{ percent }}</strong>
            <span class="text-xs">{{ coverage ? say('已知率','Priced') : say('上游占比','Upstream') }}</span>
          </div>
        </div>
        <div class="space-y-1 text-sm" data-depth="middle">
          <div v-for="slice in slices" :key="slice.label" class="flex flex-wrap items-center gap-x-2">
            <span class="h-2 w-2 rounded-full" :style="{backgroundColor:slice.color}" />
            <span class="mr-auto">{{ slice.label }}</span>
            <strong class="break-all tabular-nums">{{ slice.amount }}</strong>
          </div>
        </div>
      </section>
    </PrismCard>
  </div>
</template>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
  :deep(.prism-plane.lit) .ledger-bar { box-shadow: 0 3px 0 #33415545, 0 6px 10px #3660bf22; }
}
</style>
