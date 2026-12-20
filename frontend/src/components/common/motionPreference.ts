import { computed, ref } from 'vue'

const key = 'anti2077:reduce-motion'
const media = typeof window !== 'undefined' ? window.matchMedia?.('(prefers-reduced-motion: no-preference)') : undefined
const systemReduced = ref(media?.matches === false)

function updateSystem() {
  systemReduced.value = media?.matches === false
}

media?.addEventListener?.('change', updateSystem)
import.meta.hot?.dispose(() => media?.removeEventListener?.('change', updateSystem))

function readOverride() {
  try {
    const stored = localStorage.getItem(key)
    if (stored === '1') return true
    if (stored === 'full') return false
    return null
  } catch {
    return null
  }
}

export const motionOverride = ref<boolean | null>(readOverride())
export const reduceMotion = computed(() => motionOverride.value ?? systemReduced.value)
export const followingReducedSystem = computed(() => motionOverride.value === null && systemReduced.value)

export function toggleReducedMotion() {
  const next = !reduceMotion.value
  const followSystem = next === systemReduced.value
  motionOverride.value = followSystem ? null : next
  try {
    localStorage.setItem(key, followSystem ? '0' : next ? '1' : 'full')
  } catch {
    return
  }
}

export function useMotionAllowed() {
  return computed(() => !reduceMotion.value)
}
