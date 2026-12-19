import { onMounted, ref } from 'vue'
import { getPublicSettings } from '@/api/auth'

type AccessSettings = Awaited<ReturnType<typeof getPublicSettings>>

export function useAccessSettings(apply: (settings: AccessSettings) => void | Promise<void>) {
  const settingsLoaded = ref(false)
  const settingsFailed = ref(false)
  let pending = false

  async function loadSettings() {
    if (pending || settingsLoaded.value) return
    pending = true
    settingsFailed.value = false
    try {
      await apply(await getPublicSettings())
      settingsLoaded.value = true
    } catch {
      settingsFailed.value = true
    } finally {
      pending = false
    }
  }

  onMounted(loadSettings)
  return { settingsLoaded, settingsFailed, loadSettings }
}
