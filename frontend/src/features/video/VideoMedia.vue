<template>
  <div class="flex w-full flex-wrap items-center gap-2">
    <button type="button" class="btn btn-primary" :disabled="busy" :aria-expanded="!!src" @click="toggle">
      {{ t(busy ? 'video.mediaLoading' : src ? 'common.close' : 'video.play') }}
    </button>
    <a v-if="src" :href="src" :download="id + '.mp4'" class="btn btn-secondary" rel="noopener noreferrer">{{ t('video.download') }}</a>
    <p v-if="failed" role="alert">{{ t('video.mediaError') }}</p>
    <video v-if="src" :src="src" controls playsinline autoplay class="max-h-[60vh] w-full rounded-xl" :aria-label="model" @error="fail" />
  </div>
</template>
<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { mediaPath } from './client'

const props = defineProps<{ id: string; model: string; path: string; credential?: string }>()
const { t } = useI18n()
const busy = ref(false)
const failed = ref(false)
const src = ref('')
let request: AbortController | undefined

function clear() {
  request?.abort()
  if (src.value) URL.revokeObjectURL(src.value)
  src.value = ''
  busy.value = false
  failed.value = false
}
function fail() {
  clear()
  failed.value = true
}
async function toggle() {
  if (src.value) return clear()
  if (busy.value) return
  const controller = request = new AbortController()
  busy.value = true
  failed.value = false
  try {
    const viaKey = props.credential !== undefined
    if (!mediaPath(props.id, props.path, viaKey)) return fail()
    const credential = viaKey ? props.credential : localStorage.getItem('auth_token')
    if (!credential) return fail()
    const response = await fetch(props.path, {
      headers: { Authorization: 'Bearer ' + credential },
      signal: controller.signal, credentials: 'omit', cache: 'no-store', redirect: 'error',
      mode: 'same-origin', referrerPolicy: 'no-referrer'
    })
    if (controller.signal.aborted) return
    if (!response.ok || response.headers.get('Content-Type') !== 'video/mp4') return fail()
    const media = await response.blob()
    if (controller.signal.aborted) return
    if (media.size < 12 || media.size > 128 * 1024 * 1024) return fail()
    src.value = URL.createObjectURL(media)
  } catch {
    if (!controller.signal.aborted) fail()
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
watch(() => [props.id, props.path, props.credential], clear, { flush: 'sync' })
onBeforeUnmount(clear)
</script>
