import { ref } from 'vue'

const key = 'anti2077:smoke-paused'
export const smokeAvailable = ref(false)
export const smokePaused = ref(false)

try {
  smokePaused.value = localStorage.getItem(key) === '1'
} catch {
  smokePaused.value = false
}

export function toggleSmoke() {
  smokePaused.value = !smokePaused.value
  try {
    localStorage.setItem(key, smokePaused.value ? '1' : '0')
  } catch {
    return
  }
}
