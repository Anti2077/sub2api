<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import { ownerBase, operationKey, lookupOperation, unresolvedWrite, keyConflict } from '@/api/admin/ownerLedger'

type Target = { id: string; version: string; name: string; note?: string; unit_cny?: string | null; courtesy?: boolean }
const props = defineProps<{ kind: 'suppliers' | 'customers' }>()
const emit = defineEmits<{ saved: []; lock: [state: boolean] }>()
const { locale } = useI18n()
const say = (cn: string, en: string) => locale.value.startsWith('zh') ? cn : en
const suppliers = computed(() => props.kind === 'suppliers')
const url = computed(() => ownerBase + '/' + props.kind)
const rows = ref<Target[]>([])
const selected = ref<Target[]>([])
const filter = ref('')
const query = ref('')
const reload = ref(0)
const loading = ref(false)
const failed = ref(false)
const more = ref(false)
const mode = ref<'equal' | 'custom' | 'usd' | 'free'>('equal')
const rate = ref('')
const backfill = ref(false)
const remove = ref(false)
const message = ref('')
const busy = ref(false)
const review = ref<{ token: string; key: string; affected: number; skipped: number }>()
const retry = ref(false)
watch(filter, () => {
  selected.value = []
  backfill.value = false
  remove.value = false
})
watch(selected, () => {
  backfill.value = false
  remove.value = false
  mode.value = 'equal'
  rate.value = ''
})
watch([review, busy], () => emit('lock', busy.value || !!review.value))
const factor = computed(() => mode.value === 'equal' ? '1' : mode.value === 'free' ? '0' : rate.value)
const valid = computed(() => !suppliers.value || mode.value === 'free' ||
  (/^\d{1,6}(\.\d{1,8})?$/.test(factor.value) && Number(factor.value) > 0))

watch([url, query, reload], async ([path, search], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  rows.value = []
  selected.value = []
  failed.value = false
  more.value = false
  loading.value = false
  if (!suppliers.value && !search) return
  loading.value = true
  try {
    const { data } = await apiClient.get(path, { params: { q: search, limit: 30 }, signal: controller.signal })
    if (controller.signal.aborted) return
    const list = data?.result?.items
    if (!Array.isArray(list) || !list.every(row => row?.id && row.version && row.name)) throw new Error()
    rows.value = list
    more.value = !!data.result.has_more
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

function search() {
  message.value = ''
  query.value = filter.value.trim()
  reload.value++
}
async function save() {
  if (!selected.value.length || !valid.value || busy.value || filter.value.trim() !== query.value) return
  busy.value = true
  message.value = ''
  try {
    if (!review.value) {
      const targets = selected.value.map(({ id, version }) => ({ id, version }))
      const changes = suppliers.value
        ? { mode: mode.value, unit_cny: factor.value }
        : { courtesy: !remove.value, include_history: !remove.value && backfill.value }
      const { data } = await apiClient.post(url.value + '/preview', { targets, ...changes })
      const result = data?.result
      if (!result?.preview_token || ![result.affected, result.skipped].every(value => Number.isSafeInteger(value) && value >= 0)) throw new Error()
      review.value = { token: result.preview_token, key: operationKey(), affected: result.affected, skipped: result.skipped }
      return
    }
    const previous = retry.value ? await lookupOperation('owner-' + props.kind, review.value.key) : null
    if (!previous) {
      const { data } = await apiClient.post(url.value, { preview_token: review.value.token, idempotency_key: review.value.key })
      if (data?.result?.status !== 'succeeded') throw new Error()
    }
    review.value = undefined
    retry.value = false
    backfill.value = false
    remove.value = false
    message.value = say('已保存', 'Saved')
    emit('saved')
    reload.value++
  } catch (error) {
    const status = (error as { status?: number }).status
    if (review.value && keyConflict(error)) {
      review.value = undefined
      retry.value = false
      reload.value++
      message.value = say('操作编号冲突，请核对已保存的规则。','Operation conflict. Verify saved rules.')
    } else if (review.value && (unresolvedWrite(error) || retry.value)) {
      retry.value = true
      message.value = say('结果待查，先查原单，不要重复操作。','Check the original change before retrying.')
    } else if (status === 409) {
      review.value = undefined
      retry.value = false
      reload.value++
      message.value = say('数据有变化，请重新选择。','Data changed. Select again.')
    } else {
      review.value = undefined
      message.value = status === 403 ? say('无操作权限','Permission denied') : say('未保存，请核对后重试。','Not saved. Check and retry.')
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="card space-y-3 p-4 text-sm">
    <p>{{ suppliers ? say('按上游实际扣减额度换算，不改客户价格。','Convert upstream debits without changing customer pricing.')
      : say('只标记免费来源，不改余额和付费记录，免费用量仍计成本。','Only tag free sources. Preserve balances, payments and upstream costs.') }}</p>
    <fieldset :disabled="!!review || busy" class="min-w-0 space-y-3">
      <form class="flex gap-2" @submit.prevent="search">
        <input v-model="filter" type="search" class="input min-w-0 flex-1"
          :aria-label="say('搜索','Search')" :placeholder="suppliers ? say('搜索上游','Supplier name') : say('搜索用户名或邮箱','Search by username or email')" />
        <button class="btn btn-secondary">{{ say('搜索','Search') }}</button>
      </form>
      <p v-if="filter.trim() !== query">{{ say('按回车搜索','Press Enter to search') }}</p>
      <p v-else-if="loading" role="status">{{ say('读取中…','Loading…') }}</p>
      <button v-else-if="failed" class="btn" @click="search">{{ say('读取失败，重试','Load failed. Retry') }}</button>
      <p v-else-if="!rows.length && (suppliers || query)">{{ say('没有匹配记录','No matches') }}</p>
      <div v-else class="max-h-52 overflow-y-auto">
        <label v-for="row in rows" :key="row.id" class="flex cursor-pointer items-center gap-3 border-b py-3">
          <input v-model="selected" :value="row" type="checkbox" class="h-4 w-4" />
          <span class="min-w-0 flex-1 break-all">{{ row.name }} <small>{{ row.note }}</small></span>
          <span>{{ suppliers ? (row.unit_cny == null ? say('未设置','Unset') : '¥' + row.unit_cny + ' / $1')
            : row.courtesy ? say('人情','Courtesy') : say('普通','Standard') }}</span>
        </label>
      </div>
      <p v-if="more">{{ say('仅显示前 30 项，请缩小搜索范围。','First 30 only. Narrow the search.') }}</p>
      <template v-if="selected.length && suppliers">
        <div class="flex flex-wrap gap-2">
          <button v-for="choice in (['equal','usd','custom','free'] as const)" :key="choice" type="button"
            class="btn btn-secondary aria-pressed:bg-blue-600 aria-pressed:text-white"
            :aria-pressed="mode === choice" @click="mode = choice; rate = ''">
            {{ { equal: say('人民币 1:1','CNY 1:1'), usd: say('美元结算','USD'), custom: say('自定义折算','Custom'), free: say('免费上游','Free') }[choice] }}
          </button>
        </div>
        <label v-if="mode === 'usd' || mode === 'custom'" class="block">
          {{ mode === 'usd' ? say('每美元实际结算多少元','CNY paid per USD') : say('每 $1 上游额度花多少元','CNY per upstream credit') }}
          <input v-model.trim="rate" class="input" inputmode="decimal" />
        </label>
        <p class="rounded-lg bg-blue-50 p-3 text-blue-900 dark:bg-blue-950 dark:text-blue-100">
          {{ valid ? say('例如上游扣 $10，折合成本 ','For $10 debited, cost is ') + '¥' + (Number(factor)*10).toFixed(2) : say('请输入有效的正数。','Enter a positive rate.') }}
          {{ say('仅影响今后的用量。','Future usage only.') }}
        </p>
      </template>
      <template v-else-if="selected.length">
        <label class="block"><input v-model="remove" type="checkbox" /> {{ say('从现在起取消人情标记','End courtesy from now') }}</label>
        <label v-if="!remove" class="block"><input v-model="backfill" type="checkbox" /> {{ say('确认一直免费，同时标记可识别的历史免费用量','Always free: include eligible historical usage') }}</label>
        <p v-if="backfill && !remove">{{ say('只含有免费凭据的历史记录。付费、混合来源、期初及来源不明的记录全部跳过。','Only documented free usage. Skip paid, mixed, opening and unknown activity.') }}</p>
      </template>
    </fieldset>
    <p v-if="review" class="break-words" role="status">
      {{ selected.map(row=>row.name).join('、') }} · {{ suppliers ? '¥' + factor + ' / $1' : remove ? say('取消人情','End courtesy') : say('标为人情','Set courtesy') }}
      · {{ say('将更新','Changes') }} {{ review.affected }} · {{ say('跳过','Skipped') }} {{ review.skipped }}
    </p>
    <p v-if="message" role="status">{{ message }}</p>
    <div v-if="selected.length" class="flex flex-wrap justify-end gap-2">
      <button v-if="review && !retry" class="btn btn-secondary" :disabled="busy" @click="review = undefined">{{ say('修改','Edit') }}</button>
      <button class="btn btn-primary" :disabled="busy || !valid || review?.affected === 0" @click="save">
        {{ retry ? say('原单重试','Retry') : review ? say('确认保存','Save') : say('预览影响','Preview') + ' · ' + selected.length }}
      </button>
    </div>
  </section>
</template>
