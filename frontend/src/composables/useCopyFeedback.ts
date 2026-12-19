import { onBeforeUnmount, shallowRef } from 'vue'
import { useClipboard } from '@/composables/useClipboard'

export function useCopyFeedback() {
  const { copyToClipboard } = useClipboard()
  const copiedId = shallowRef<string | number | null>(null)
  const failedId = shallowRef<string | number | null>(null)
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function reset() {
    generation++
    clearTimeout(timer)
    copiedId.value = null
    failedId.value = null
  }

  async function copy(text: string, id: string | number, message?: string) {
    reset()
    const current = generation
    let success = false
    try {
      success = await (message ? copyToClipboard(text, message) : copyToClipboard(text))
    } catch {
      success = false
    }
    if (current !== generation) return
    if (success) copiedId.value = id
    else failedId.value = id
    timer = setTimeout(reset, 1800)
  }

  onBeforeUnmount(reset)
  return { copiedId, failedId, copy, reset }
}
