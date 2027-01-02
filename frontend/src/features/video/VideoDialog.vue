<template>
  <BaseDialog :show="true" :title="t('video.title')" @close="emit('close')">
    <div ref="panel" class="video-panel space-y-4 text-sm">
      <p ref="heading" tabindex="-1" class="font-medium"><MediaIcon kind="video" /> {{ t('video.key') }} · {{ apiKey.name }}</p>
      <p v-if="pending && !posting" role="alert" class="warning">
        {{ t('video.uncertain') }} <code class="block select-all">{{ pending }}</code>
      </p>
      <template v-if="phase === 'edit'">
        <p v-if="priceChanged" class="warning" role="alert">{{ t('video.priceChanged') }}</p>
        <p v-if="loading" role="status">{{ t('video.loading') }}</p>
        <div v-else-if="!models.length" class="space-y-2">
          <p role="status">{{ t(catalogError ? 'video.catalogError' : 'video.empty') }}</p>
          <button type="button" class="btn btn-secondary" @click="load">{{ t('video.reload') }}</button>
        </div>
        <form v-else class="space-y-3" @submit.prevent="review">
          <label class="block">{{ t('video.model') }}
            <select v-model="selected" class="input" data-testid="model">
              <option v-for="m in models" :key="m.model" :value="m.model">{{ m.model }}</option>
            </select>
          </label>
          <div class="grid grid-cols-2 items-end gap-2 min-[380px]:grid-cols-3">
            <label>{{ t('video.duration') }}
              <select v-if="durations" v-model="seconds" class="input" data-testid="seconds">
                <option v-for="n in durations" :key="n" :value="n">{{ n }}</option>
              </select>
              <input v-else v-model="seconds" class="input" type="number" min="1" max="60" step="1" required data-testid="seconds" />
            </label>
            <label>{{ t('video.resolution') }}
              <select v-model="resolution" class="input" data-testid="resolution">
                <option v-for="r in choices" :key="r">{{ r }}</option>
              </select>
            </label>
            <label>{{ t('video.ratio') }}
              <select v-model="ratio" class="input">
                <option v-for="r in ratios" :key="r">{{ r }}</option>
              </select>
            </label>
          </div>
          <label class="block">{{ t('video.prompt') }}
            <textarea v-model="prompt" class="input" rows="3" required data-testid="prompt"></textarea>
          </label>
          <label v-if="supportsImage" class="block">{{ t('video.image') }}
            <input v-model="image" class="input" type="url" placeholder="https://" autocomplete="off" data-testid="image" />
          </label>
          <p v-if="!imageValid || !durationValid" role="alert" class="warning">{{ t(!imageValid ? 'video.imageError' : 'video.durationError') }}</p>
          <p v-if="!offer" class="input-hint">{{ t('video.limit') }}</p>
          <p v-if="conflict" role="alert" class="warning">{{ t('video.priceConflict') }}</p>
          <div class="quote" aria-live="polite">{{ quote }}</div>
          <button type="submit" class="btn btn-primary w-full" :disabled="!canReview" data-testid="review">{{ t('video.review') }}</button>
        </form>
      </template>
      <template v-else-if="phase === 'review'">
        <div class="space-y-2">
          <p class="font-medium">{{ selected }} · {{ seconds }}s · {{ resolution }} · {{ ratio }}</p>
          <p class="max-h-40 overflow-auto whitespace-pre-wrap" tabindex="0">{{ prompt.trim() }}</p>
          <p v-if="image.trim()">{{ t('video.image') }} · {{ image.trim() }}</p>
          <div class="quote">{{ quote }}</div>
          <p>{{ t('video.charge') }}</p>
          <p v-if="uuidError" class="warning" role="alert">{{ t('video.uuidError') }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary" @click="change('edit')">{{ t('video.back') }}</button>
          <button type="button" class="btn btn-primary grow" data-testid="confirm" @click="submit">{{ t('video.confirm') }}</button>
        </div>
      </template>
      <template v-else>
        <p v-if="busy" role="status">{{ t(posting ? 'video.sending' : 'video.checking') }}</p>
        <p v-if="lookupError" role="alert" class="warning">{{ t('video.lookupError') }}</p>
        <div v-if="job" class="space-y-3">
          <p role="status" class="quote">{{ t('video.' + job.status) }}</p>
          <p>{{ publicName(job.model, t('video.videoUse')) }} · {{ t(job.status === 'completed' ? 'video.charged' : job.status === 'failed' ? 'video.returned' : 'video.held', { price: credits(job.cost) }) }}</p>
          <p>{{ t('video.id') }} <code class="select-all">{{ job.id }}</code></p>
          <RouterLink v-if="offers" :to="{ path: '/usage', query: { tab: 'video', task: job.id } }"
            class="btn btn-secondary">{{ t('video.details') }}</RouterLink>
          <p v-if="running">{{ t('video.tracking') }}</p>
          <template v-if="job.status === 'completed'">
            <VideoMedia :id="job.id" :model="job.model"
              :expires-at="job.expires_at" :path="job.url" :credential="apiKey.key" />
          </template>
        </div>
        <template v-if="!posting">
          <p v-if="resetting" class="warning">{{ t('video.resetHint') }}</p>
          <div class="flex flex-wrap gap-2">
            <button v-if="resetting" type="button" class="btn btn-secondary" @click="resetting = false">{{ t('video.cancel') }}</button>
            <button type="button" class="btn btn-secondary" data-testid="new" @click="startOver">{{ t(resetting ? 'video.checked' : 'video.new') }}</button>
          </div>
        </template>
      </template>
      <form v-if="phase !== 'review' && !posting" class="space-y-2 border-t pt-3 dark:border-dark-600" @submit.prevent="lookup">
        <label class="block">{{ t('video.restore') }}
          <input v-model="task" class="input font-mono" autocomplete="off" placeholder="vid_…" data-testid="task" />
        </label>
        <p v-if="task.trim() && !canLookup(task.trim())" role="alert">{{ t('video.idError') }}</p>
        <button type="submit" class="btn btn-secondary w-full" data-testid="lookup" :disabled="busy || !canLookup(task.trim())">{{ t('video.check') }}</button>
      </form>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { useMediaBalance } from '@/features/media/balance'
import { computed, nextTick, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { ApiKey } from '@/types'
import { videoSizes, publicName, priceLabel } from '../media/catalog'
import MediaIcon from '../media/MediaIcon.vue'
import VideoMedia from './VideoMedia.vue'
import { lastSubmission, serialize, validId, videoClient, type Job, type Submission, VideoPriceChanged } from './client'
import { credits, https, legacyChoices, legacyDefaults, type VideoModel } from './pricing'

import type { Offer } from './directory'
const refreshBalance = useMediaBalance()
const props = defineProps<{ apiKey: ApiKey; offers?: Offer[]; initialModel?: string; initialResolution?: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const client = videoClient(props.apiKey.key)
const history = lastSubmission(props.apiKey.user_id, props.apiKey.id)
const saved = history.read()
const pending = ref(saved.startsWith('request:') ? saved.slice(8) : '')
function canLookup(id: string) {
  return validId(id) && !id.includes(props.apiKey.key)
}
const task = ref(canLookup(saved) ? saved : '')
const phase = ref<'edit' | 'review' | 'result'>(pending.value || task.value ? 'result' : 'edit')
const loading = ref(false)
const catalogError = ref(false)
const models = ref<VideoModel[]>([])
const selected = ref(props.initialModel || '')
const current = computed(() => models.value.find(m => m.model === selected.value))
const offer = computed(() => props.offers?.find(o => o.model === selected.value && o.group_id === props.apiKey.group_id))
const choices = computed(() => (offer.value ? videoSizes(offer.value) : current.value ? legacyChoices(current.value) : [])
  .filter(r => (!current.value?.resolutions || current.value.resolutions.includes(r)) &&
    (current.value?.prices.default || current.value?.prices[r])))
function intersect<T>(listed?: T[], allowed?: T[]) {
  return listed && allowed ? listed.filter(value => allowed.includes(value)) : listed ?? allowed
}
const durations = computed(() => intersect(offer.value?.durations, current.value?.durations))
const ratios = computed(() => intersect(offer.value?.ratios, current.value?.ratios) ?? legacyDefaults.ratios)
const supportsImage = computed(() => offer.value?.supports_image !== false && current.value?.supports_image !== false)
const resolution = ref('')
watch(current, model => {
  if (!model) return
  resolution.value = choices.value.find(r => r === props.initialResolution && model.model === props.initialModel)
    ?? choices.value[0] ?? ''
  seconds.value = durations.value?.[0] ?? legacyDefaults.seconds
  ratio.value = ratios.value[0] ?? ''
  if (!supportsImage.value) image.value = ''
})
const seconds = ref<number | string>(legacyDefaults.seconds)
const ratio = ref(legacyDefaults.ratios[0])
const prompt = ref('')
const image = ref('')
const imageValid = computed(() => !image.value.trim() || (https(image.value.trim()) && !image.value.includes(props.apiKey.key)))
const durationValid = computed(() => Number.isInteger(seconds.value) && +seconds.value >= 1 && +seconds.value <= 60)
const rate = computed(() => current.value?.prices.default ?? current.value?.prices[resolution.value])
const conflict = computed(() => {
  if (!choices.value.includes(resolution.value) || !ratios.value.includes(ratio.value) ||
    (durations.value && !durations.value.includes(+seconds.value)) || (!supportsImage.value && !!image.value)) return true
  if (!props.offers) return false
  const spec = offer.value
  return !spec || current.value?.format !== spec.format || current.value?.unit !== spec.unit ||
    rate.value !== (spec.prices.default ?? spec.prices[resolution.value])
})
const quote = computed(() => {
  if (conflict.value || !current.value || !rate.value || !durationValid.value) return t('video.noQuote')
  const { unit } = current.value
  const count = unit === 'second' ? +seconds.value : 1
  if (offer.value?.price_cny) {
    const unitPrice = priceLabel(offer.value, resolution.value, t)
    return unitPrice + ' · ' + t('video.cost', { price: credits(rate.value, count) })
  }
  return t('video.quote', { unit: t('video.' + unit), price: credits(rate.value), count, total: credits(rate.value, count) })
})
const canReview = computed(() => !!(!conflict.value && rate.value && durationValid.value && imageValid.value && prompt.value.trim()))
const panel = ref<HTMLElement>()
const heading = ref<HTMLElement>()
const opener = document.activeElement as HTMLElement | null
const job = ref<Job>()
const busy = ref(false)
const posting = ref(false)
const lookupError = ref(false)
const running = computed(() => !lookupError.value && (job.value?.status === 'queued' || job.value?.status === 'in_progress'))
const priceChanged = ref(false)
const uuidError = ref(false)
const resetting = ref(false)
let timer: ReturnType<typeof setTimeout>
let request: AbortController | undefined
let body = ''

function stop() {
  clearTimeout(timer)
  request?.abort()
  request = undefined
  busy.value = loading.value = false
}
function change(next: typeof phase.value) {
  phase.value = next
  nextTick(() => heading.value?.focus())
}
async function load() {
  stop()
  const controller = request = new AbortController()
  loading.value = true
  catalogError.value = false
  timer = setTimeout(() => controller.abort(), 15000)
  try {
    const data = await client.catalog(controller.signal)
    if (controller !== request) return
    const available = props.offers
      ? data.filter(m => props.offers?.some(o => o.model === m.model && o.group_id === props.apiKey.group_id &&
        videoSizes(o).some(r => m.prices.default || m.prices[r])))
      : data
    if (props.initialModel && !available.some(m => m.model === props.initialModel)) {
      models.value = []
      catalogError.value = true
      return
    }
    models.value = available
    if (!available.some(m => m.model === selected.value)) selected.value = available[0]?.model ?? ''
  } catch {
    if (controller === request) catalogError.value = true
  } finally {
    if (controller === request) stop()
  }
}
function review() {
  if (phase.value !== 'edit' || !canReview.value || !current.value) return
  body = JSON.stringify(serialize(current.value, prompt.value.trim(), +seconds.value, ratio.value, resolution.value, image.value.trim()))
  priceChanged.value = false
  change('review')
}
function submit() {
  if (phase.value !== 'review' || conflict.value || busy.value || pending.value || !body || !current.value || !rate.value) return
  if (!window.crypto?.randomUUID) {
    uuidError.value = true
    return
  }
  pending.value = window.crypto.randomUUID()
  history.save('request:' + pending.value)
  change('result')
  void run({ uuid: pending.value, body, expected: credits(rate.value, current.value.unit === 'second' ? +seconds.value : 1) })
}
async function run(input: string | Submission, delay = 2000) {
  stop()
  const controller = request = new AbortController()
  busy.value = true
  posting.value = typeof input !== 'string'
  lookupError.value = false
  const timeout = setTimeout(() => controller.abort(), posting.value ? 60000 : 15000)
  try {
    const result = await client.job(controller.signal, input)
    if (controller !== request) return
    if (posting.value || result.status === 'completed' || result.status === 'failed') refreshBalance()
    job.value = result
    if (posting.value) pending.value = ''
    if (!pending.value) history.save(result.id)
    if (posting.value || !task.value) task.value = result.id
    if (running.value) timer = setTimeout(() => run(result.id, Math.min(delay * 2, 30000)), delay)
  } catch (error) {
    if (controller === request && posting.value && error instanceof VideoPriceChanged) {
      pending.value = ''
      history.save('')
      posting.value = false
      priceChanged.value = true
      change('edit')
      void load()
      return
    }
    if (controller === request && !posting.value) lookupError.value = true
  } finally {
    clearTimeout(timeout)
    if (controller === request) {
      busy.value = posting.value = false
      request = undefined
    }
  }
}
function lookup() {
  if (!canLookup(task.value.trim()) || busy.value) return
  task.value = task.value.trim()
  if (job.value?.id !== task.value) job.value = undefined
  resetting.value = false
  change('result')
  void run(task.value)
}
function startOver() {
  if (posting.value) return
  if (!resetting.value && (pending.value || !job.value || !['failed', 'completed'].includes(job.value.status))) {
    resetting.value = true
    return
  }
  stop()
  history.save('')
  body = task.value = pending.value = image.value = prompt.value = ''
  job.value = undefined
  models.value = []
  resetting.value = lookupError.value = false
  change('edit')
  void load()
}
function trap(event: KeyboardEvent) {
  if (event.key !== 'Tab') return
  const root = panel.value?.closest('[role="dialog"]')
  const items = root?.querySelectorAll<HTMLElement>('button:enabled,input:enabled,select:enabled,textarea:enabled,a[href],[tabindex="0"]')
  if (!items?.length) return
  const first = items[0]
  const last = items[items.length - 1]
  if (document.activeElement === (event.shiftKey ? first : last) || !root?.contains(document.activeElement)) {
    event.preventDefault()
    const target = event.shiftKey ? last : first
    target.focus()
  }
}
onMounted(() => {
  document.addEventListener('keydown', trap)
  if (task.value) void run(task.value)
  else if (!pending.value) void load()
})
onBeforeUnmount(stop)
onUnmounted(() => {
  document.removeEventListener('keydown', trap)
  opener?.focus()
})
</script>

<style scoped>
.video-panel { overflow-wrap: anywhere; color: var(--ink); }
.video-panel label { min-width: 0; font-weight: 500; }
.video-panel .input { display: block; width: 100%; min-width: 0; margin-top: .35rem; }
.video-panel textarea { height: auto; resize: vertical; }
.quote, .warning { padding: .8rem 1rem; border-radius: .75rem; line-height: 1.6; }
.quote { background: var(--well); color: var(--link); font-weight: 650; font-variant-numeric: tabular-nums; }
.warning { @apply bg-amber-50 text-amber-900 dark:bg-amber-950 dark:text-amber-200; }
.video-panel :focus-visible { outline: 2px solid var(--link); outline-offset: 2px; }
</style>
