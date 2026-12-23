<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { lookupOperation, operationKey, unitCents, unresolvedWrite, keyConflict, type StockTarget } from '@/api/admin/ownerLedger'

const props = defineProps<{ items: StockTarget[] }>()
const emit = defineEmits<{ saved: []; lock: [state: boolean] }>()
const { locale } = useI18n()
const say = (cn: string, en: string) => locale.value.startsWith('zh') ? cn : en
const suggested = props.items[0]?.unit_cny
const price = ref(props.items.every(item => item.unit_cny === suggested) ? suggested ?? '' : '')
const total = computed(() => {
  const cents = unitCents(price.value)
  return cents ? (cents * props.items.length / 100).toFixed(2) : null
})
const review = ref<{ preview_token: string; idempotency_key: string }>()
const busy = ref(false)
const uncertain = ref(false)
const conflict = ref(false)
const errorText = ref('')
const path = '/admin/operating-ledger/sales'
function edit() {
  if (busy.value || uncertain.value) return
  review.value = undefined
  emit('lock',false)
}
async function submit() {
  if (!total.value || busy.value || conflict.value || !props.items.length) return
  busy.value = true
  emit('lock',true)
  errorText.value = ''
  try {
    if (!review.value) {
      const { data } = await apiClient.post(path + '/preview', {
        code_ids: props.items.map(item => item.id),
        expected_versions: Object.fromEntries(props.items.map(item => ['code:' + item.id, item.version])),
        final_total: total.value, amount: total.value, currency: 'CNY',
        received_at: new Date().toISOString(), reason: 'stock-receipt'
      })
      if (!data?.result?.preview_token) throw new Error()
      review.value = { preview_token: data.result.preview_token, idempotency_key: operationKey() }
      return
    }
    const result = (uncertain.value && await lookupOperation('sales', review.value.idempotency_key)) ||
      (await apiClient.post(path, review.value)).data?.result
    if (result?.status !== 'succeeded') throw new Error()
    review.value = undefined
    uncertain.value = false
    emit('saved')
  } catch (error) {
    if (review.value && keyConflict(error)) {
      conflict.value = true
      review.value = undefined
      errorText.value = say('收款编号冲突。请关闭并核对原流水。','Receipt conflict. Verify the original transaction.')
    } else if (review.value && (uncertain.value || unresolvedWrite(error))) {
      uncertain.value = true
      errorText.value = say('收款结果待查，请勿再次记收款。','Receipt uncertain. Check the original operation.')
    } else {
      review.value = undefined
      errorText.value = (error as {status?:number}).status === 409
        ? say('备码状态已变化，请刷新核对。','Stock changed. Refresh before retrying.')
        : say('未完成，请核对收款权限和金额。','Check sales access and amount.')
    }
  } finally {
    busy.value = false
    emit('lock', !!review.value)
  }
}
</script>
<template>
  <form class="space-y-4 text-sm" @submit.prevent="submit">
    <p class="break-words">{{ say('选中备码','Selected stock') }} · {{ items.length }} {{ say('张','codes') }} · {{ items.map(item => '#' + item.id).join(', ') }}</p>
    <label class="block">{{ say('每张实收（元）','Received per code (CNY)') }}
      <input v-model.trim="price" inputmode="decimal" required class="input" :disabled="busy || !!review" />
    </label>
    <p>{{ say('本次实收','Received now') }} <strong class="text-xl">{{ total ? '¥' + total : '—' }}</strong></p>
    <p>{{ say('仅在钱已到账时确认。按当前时间入账，不会向客户扣款。','Confirm only after payment. Records cash now; does not charge the customer.') }}</p>
    <p v-if="errorText" role="alert">{{ errorText }}</p>
    <div class="flex justify-end gap-2">
      <button v-if="review && !uncertain" type="button" class="btn btn-secondary" :disabled="busy" @click="edit">{{ say('修改','Edit') }}</button>
      <button class="btn btn-primary" :disabled="busy || conflict || !total">{{ busy ? '…' : uncertain ? say('查单并原单重试','Check and retry') : review ? say('确认已收款','Confirm receipt') : say('核对收款','Review receipt') }}</button>
    </div>
  </form>
</template>
