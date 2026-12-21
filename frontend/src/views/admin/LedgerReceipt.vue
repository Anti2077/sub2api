<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  target: string
  submit: (entry: { target: string; amount: string; reason: string; key: string }) => Promise<string>
}>()
const { locale } = useI18n()
const cn = computed(() => locale.value.startsWith('zh'))
const amount = ref('')
const reason = ref('')
const free = ref(false)
const review = ref<Parameters<typeof props.submit>[0]>()
const busy = ref(false)
const uncertain = ref(false)
const receipt = ref('')
const invalid = ref(false)
function preview() {
  const value = free.value ? '0' : amount.value
  invalid.value = !reason.value.trim() || !/^(0|[1-9]\d{0,17})(\.\d{1,2})?$/.test(value) ||
    (!free.value && !/[1-9]/.test(value))
  if (invalid.value) return
  review.value = { target: props.target, amount: value, reason: reason.value.trim(), key: crypto.randomUUID() }
}
async function confirm() {
  if (busy.value || !review.value || receipt.value) return
  busy.value = true
  try {
    receipt.value = await props.submit({ ...review.value })
    uncertain.value = false
  } catch {
    uncertain.value = true
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="card space-y-3 p-5">
    <h2 class="font-semibold">{{ cn ? '售码实收' : 'Code receipts' }} · {{ review?.target ?? target }}</h2>
    <p v-if="receipt" role="status">{{ cn ? '已登记' : 'Recorded' }} · {{ receipt }} · ¥{{ review?.amount }}</p>
    <form v-else-if="!review" class="space-y-3" @submit.prevent="preview">
      <label class="block">{{ cn ? '实收金额（待核）' : 'Receipt (unverified)' }} · CNY
        <input v-model="amount" class="input" inputmode="decimal" :disabled="free" />
      </label>
      <label class="block"><input v-model="free" type="checkbox" /> {{ cn ? '明确免费' : 'Confirmed free' }} · ¥0</label>
      <label class="block">{{ cn ? '补账依据' : 'Evidence' }}<input v-model="reason" class="input" maxlength="180" /></label>
      <p v-if="invalid" role="alert">{{ cn ? '请填补账依据及正数金额，最多两位小数。免费请单独勾选。' : 'Add evidence and a positive amount with up to two decimals, or mark free.' }}</p>
      <button class="btn btn-primary">{{ cn ? '核对实收' : 'Review' }}</button>
    </form>
    <div v-else class="space-y-3">
      <p class="break-all">¥{{ review.amount }} · {{ review.reason }}</p>
      <p v-if="uncertain" role="alert">{{ cn ? '结果待核，请用原记录重试' : 'Unconfirmed. Retry the same entry.' }}</p>
      <button v-if="!uncertain" class="btn" :disabled="busy" @click="review = undefined">{{ cn ? '修改' : 'Edit' }}</button>
      <button class="btn btn-primary" :disabled="busy" @click="confirm">{{ uncertain ? (cn ? '原单重试' : 'Retry') : (cn ? '确认登记' : 'Confirm') }}</button>
    </div>
  </section>
</template>
