<template>
  <BaseDialog :show="true" :title="t(image ? 'video.imageUse' : 'video.videoUse')" @close="emit('close')">
    <div class="space-y-3 text-sm [overflow-wrap:anywhere]">
      <p ref="heading" tabindex="-1"><MediaIcon :kind="image ? 'image' : 'video'" /> {{ t('video.key') }} · {{ apiKey.name }}</p>
      <p v-if="error" role="alert" class="rounded-xl bg-amber-50 p-3 text-amber-900 dark:bg-amber-950 dark:text-amber-200">{{ t('video.' + error) }}</p>
      <p v-if="busy" role="status">{{ t(posted ? 'video.sending' : 'video.verifying') }}</p>
      <template v-if="posted">
        <code class="block select-all">{{ posted }}</code>
        <template v-if="picture">
          <img :src="picture" :alt="model" class="max-h-[50vh] w-full rounded-xl object-contain" />
          <a :href="picture" :download="fileName" class="btn btn-primary">{{ t('video.saveImage') }}</a>
        </template>
        <template v-else-if="job">
          <p role="status">{{ t('video.' + job.status) }}</p>
          <VideoMedia v-if="job.status === 'completed'" :id="job.id" :path="job.url" :expires-at="job.expires_at"
            :model="model" :credential="apiKey.key" />
          <RouterLink :to="{path: '/usage', query: {tab: 'video', task: job.id}}" class="btn btn-primary">{{ t('video.details') }}</RouterLink>
        </template>
        <template v-else-if="!busy">
          <p>{{ t('video.resetHint') }}</p>
          <button class="btn btn-secondary" type="button" @click="clearPending">{{ t('video.checked') }}</button>
        </template>
      </template>
      <p v-else-if="!offer || !sale" role="alert">{{ t('video.unavailable') }}</p>
      <template v-else-if="review">
        <p>{{ model }} · {{ dimensions(sale, t) }}</p>
        <p tabindex="0" class="max-h-32 overflow-auto whitespace-pre-wrap">{{ prompt.trim() }}</p>
        <p v-for="rule in sale.assets" :key="rule.role + rule.type">{{ t('video.roles.' + rule.role) }} · {{ t('video.types.' + rule.type) }} ×
          {{ links?.filter(a => a.type === rule.type && a.role === rule.role).length }}</p>
        <p class="rounded-xl bg-[var(--well)] p-3 font-semibold text-[var(--link)]">{{ quote(sale, t) }}</p>
        <p>{{ t('video.cost', {price: credits(sale.total_cost)}) }}</p>
        <p>{{ t(image ? 'video.imageCharge' : 'video.charge') }}</p>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary" @click="review = ''">{{ t('video.back') }}</button>
          <button type="button" class="btn btn-primary grow" data-testid="confirm" @click="submit">{{ t('video.confirm') }}</button>
        </div>
      </template>
      <form v-else @submit.prevent="verify">
        <fieldset :disabled="busy" class="min-w-0 space-y-3">
          <p v-if="products.length === 1" class="font-semibold">{{ model }}</p>
          <label v-else class="block">{{ t('video.model') }}
            <select v-model="model" class="input w-full" data-testid="variant-model">
              <option v-for="item in products" :key="item.model">{{ item.model }}</option>
            </select>
          </label>
          <VariantPicker v-model="variant" :offer="offer" editing />
          <label class="block">{{ t('video.prompt') }}
            <textarea v-model="prompt" data-testid="prompt" class="input h-auto w-full" rows="3" required />
          </label>
          <p v-if="sale.assets.length">{{ t('video.links') }}</p>
          <label v-for="(rule, i) in sale.assets" :key="rule.type + rule.role" class="block">
            {{ assetLabel(rule, t) }}
            <textarea v-model="lines[i]" class="input h-auto w-full" autocomplete="off" :rows="rule.max === 1 ? 1 : 3"
              :required="rule.min > 0" :data-role="rule.role" placeholder="https://" />
          </label>
          <p v-if="!links" role="status">{{ t('video.badAssets') }}</p>
          <button class="btn btn-primary w-full" data-testid="review" :disabled="!valid" type="submit">{{ t('video.review') }}</button>
        </fieldset>
      </form>
    </div>
  </BaseDialog>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { ApiKey } from '@/types'
import { credits } from '../video/pricing'
import { lastSubmission, videoClient, VideoPriceChanged, type Job } from '../video/client'
import VideoMedia from '../video/VideoMedia.vue'
import type { Product } from './catalog'
import { assetLabel, dimensions, matchesKey, material, options, payload, quote } from './variants'
import MediaIcon from './MediaIcon.vue'
import VariantPicker from './VariantPicker.vue'

const props = defineProps<{ apiKey: ApiKey; products: Product[]; initialModel: string; initialVariant?: string }>()
const emit = defineEmits<{close: []}>()
const { t } = useI18n()
const key = props.apiKey
const model = ref(props.initialModel)
const offer = computed(() => props.products.find(o => o.model === model.value && o.group_id === key.group_id))
const image = props.products[0]?.unit === 'image'
const variant = ref(props.initialVariant || (offer.value && options(offer.value)[0]?.id) || '')
const sale = computed(() => offer.value && options(offer.value).find(v => v.id === variant.value))
const lines = ref<string[]>([])
const prompt = ref('')
const busy = ref(false)
const error = ref('')
const review = ref('')
let reviewedOffer: Product | undefined
let reviewedSale: typeof sale.value
const picture = ref('')
const fileName = ref('')

// Image.decode also succeeds for animations. Check the container before displaying a still.
function stillType(encoded: string) {
  if (encoded.startsWith('/9j/')) return 'jpeg'
  const png = encoded.startsWith('iVBORw0KGgo')
  if (!png && !encoded.startsWith('UklGR')) return
  const bytes = atob(encoded)
  const word = (i: number) => bytes.charCodeAt(i)
  if (!png && (bytes.slice(0, 4) !== 'RIFF' || bytes.slice(8, 12) !== 'WEBP')) return
  const le = (i: number) => word(i) + 256 * word(i + 1) + 65536 * word(i + 2) + 16777216 * word(i + 3)
  if (!png && le(4) !== bytes.length - 8) return
  let i = png ? 8 : 12
  let frames = 0
  while (i + (png ? 12 : 8) <= bytes.length) {
    if (png) {
      const tag = bytes.slice(i + 4, i + 8)
      if (['acTL', 'fcTL', 'fdAT'].includes(tag)) return
      const n = word(i) * 16777216 + word(i + 1) * 65536 + word(i + 2) * 256 + word(i + 3)
      if (tag === 'IEND') return n === 0 && i + 12 === bytes.length ? 'png' : undefined
      i += n + 12
    } else {
      const tag = bytes.slice(i, i + 4)
      const n = le(i + 4)
      if (tag === 'ANIM' || tag === 'ANMF' || (tag === 'VP8X' && (n !== 10 || (word(i + 8) & 2)))) return
      if (tag === 'VP8 ' || tag === 'VP8L') frames++
      i += 8 + n + n % 2
    }
  }
  if (!png && i === bytes.length && frames === 1) return 'webp'
}
const job = ref<Job>()
const heading = ref<HTMLElement>()
const links = computed(() => sale.value && material(sale.value, lines.value, key.key))
const valid = computed(() => !!(links.value && prompt.value.trim() && !prompt.value.includes(key.key)))
const history = lastSubmission(key.user_id, key.id, image ? 'image' : 'video')
const stored = history.read()
const posted = ref(stored.startsWith('request:') ? stored.slice(8) : '')
if (posted.value) error.value = 'uncertain'
watch(model, () => { variant.value = offer.value && options(offer.value)[0]?.id || '' })
watch([model, variant], () => { lines.value = []; error.value = ''; review.value = '' })
watch([review, posted], () => nextTick(() => heading.value?.focus()))
let active: AbortController | undefined
onBeforeUnmount(() => active?.abort())

function clearPending() {
  history.save('')
  error.value = posted.value = review.value = ''
}
function liveKey() {
  return !!key.key && key.status === 'active' && !!key.group_id && key.group?.available !== false &&
    key.group?.status !== 'inactive' && (!key.group_ids?.length || (key.group_ids.length === 1 && key.group_ids[0] === key.group_id)) &&
    (!key.expires_at || Date.parse(key.expires_at) > Date.now()) && (!key.quota || key.quota_used < key.quota)
}
function request(signal: AbortSignal, post?: { body: string; cost: string }) {
  return fetch(post ? '/v1/images/generations' : image ? '/v1/images/models' : '/v1/videos/models', {
    method: post ? 'POST' : 'GET', signal, mode: 'same-origin', credentials: 'omit',
    redirect: 'error', cache: 'no-store', referrerPolicy: 'no-referrer',
    headers: { Authorization: 'Bearer ' + key.key, ...(post ? { 'Content-Type': 'application/json',
      'X-Image-Request-Id': posted.value, 'X-Image-Expected-Cost': post.cost } : {}) }, body: post?.body
  })
}
async function verify() {
  const o = offer.value
  const v = sale.value
  if (!o || !v || busy.value || !valid.value || review.value || posted.value) return
  if (!liveKey()) { error.value = 'reasons.key_mismatch'; return }
  busy.value = true
  error.value = ''
  const controller = active = new AbortController()
  const timer = setTimeout(() => controller.abort(), 15000)
  try {
    const response = await request(controller.signal)
    if (!response.ok) throw new Error()
    const { data } = await response.json()
    if (controller.signal.aborted || o !== offer.value || v !== sale.value || !matchesKey(o, v, data)) {
      error.value = 'priceConflict'
      return
    }
    reviewedOffer = o
    reviewedSale = v
    review.value = JSON.stringify(payload(o, v, prompt.value.trim(), links.value))
  } catch {
    error.value = 'verifyFailed'
  } finally {
    clearTimeout(timer)
    busy.value = false
  }
}

async function submit() {
  const o = offer.value
  const v = sale.value
  if (!o || !v || !valid.value || !review.value || posted.value || busy.value) return
  if (!liveKey() || reviewedSale !== v || reviewedOffer !== o || review.value !== JSON.stringify(payload(o, v, prompt.value.trim(), links.value))) {
    review.value = ''
    error.value = 'priceConflict'
    return
  }
  if (!window.crypto?.randomUUID) { error.value = 'uuidError'; return }
  const uuid = window.crypto.randomUUID()
  const expected = credits(v.total_cost)
  const body = review.value
  posted.value = uuid
  history.save('request:' + uuid)
  busy.value = true
  error.value = ''
  const controller = active = new AbortController()
  const timer = setTimeout(() => controller.abort(), image ? 310000 : 60000)
  try {
    if (image) {
      const response = await request(controller.signal, { body, cost: expected })
      if (response.status === 412) throw new VideoPriceChanged()
      if (!response.ok) throw new Error()
      const { data } = await response.json()
      const encoded = data?.[0]?.b64_json
      if (!Array.isArray(data) || data.length !== 1 || typeof encoded !== 'string') throw new Error()
      const type = stillType(encoded)
      if (!type) throw new Error()
      const img = new Image()
      img.src = 'data:image/' + type + ';base64,' + encoded
      await img.decode()
      if (!img.naturalWidth || !img.naturalHeight || (/^\d+x\d+$/.test(v.size!) && v.size !== img.naturalWidth + 'x' + img.naturalHeight)) throw new Error()
      fileName.value = type === 'jpeg' ? 'image.jpg' : 'image.' + type
      picture.value = img.src
      history.save('')
    } else {
      const result = await videoClient(key.key).job(controller.signal, { uuid, body, expected })
      if (result.model !== o.model) throw new Error()
      job.value = result
      posted.value = result.id
      history.save(result.id)
    }
  } catch (e) {
    if (e instanceof VideoPriceChanged) {
      clearPending()
      error.value = 'priceChanged'
    } else error.value = 'uncertain'
  } finally {
    clearTimeout(timer)
    busy.value = false
  }
}
</script>
