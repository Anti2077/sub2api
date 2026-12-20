import { computed, ref } from 'vue'
import { useMediaQuery } from '@vueuse/core'

const key = 'anti2077:reduce-motion'
export const reduceMotion = ref(false)

try {
  reduceMotion.value = localStorage.getItem(key) === '1'
} catch {
  reduceMotion.value = false
}

export function toggleReducedMotion() {
  reduceMotion.value = !reduceMotion.value
  try {
    localStorage.setItem(key, reduceMotion.value ? '1' : '0')
  } catch {
    return
  }
}

export function useMotionAllowed() {
  const allowed = useMediaQuery('(prefers-reduced-motion: no-preference)')
  return computed(() => allowed.value && !reduceMotion.value)
}
