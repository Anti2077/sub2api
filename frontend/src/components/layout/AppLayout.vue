<template>
  <div class="chart-shell" :data-reduced-motion="reduceMotion || undefined"
    :style="{ '--rail-width': horizontal ? '0px' : sidebarCollapsed ? '72px' : '256px' }">
    <SmokeBackdrop :suspended="drawerOpen" />
    <a href="#workspace-content" class="skip-content" :inert="drawerOpen || undefined" @click.prevent="content?.focus()">
      {{ $t('nav.skipToContent') }}
    </a>
    <AppSidebar :mobile="!desktop" :horizontal="horizontal" />
    <div class="chart-page" :inert="drawerOpen || undefined">
      <AppHeader ref="header" :horizontal="horizontal" :can-switch-navigation="canSwitchNavigation" @toggle-navigation="toggleNavigation" />
      <main id="workspace-content" ref="content" tabindex="-1" class="p-4 md:p-6 lg:p-8">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import SmokeBackdrop from '@/components/common/SmokeBackdrop.vue'
import { reduceMotion } from '@/components/common/motionPreference'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const desktop = useMediaQuery('(min-width: 1024px)')
const canSwitchNavigation = computed(() => desktop.value && (authStore.isAdmin || !appStore.backendModeEnabled))
const navigationKey = computed(() => authStore.isAdmin ? 'admin-navigation' : 'user-navigation')
const sidebarMode = ref(false)
watch(navigationKey, (key) => {
  try { sidebarMode.value = localStorage.getItem(key) === 'rail' } catch { sidebarMode.value = false }
}, { immediate: true })
const horizontal = computed(() => canSwitchNavigation.value && !sidebarMode.value)
function toggleNavigation() {
  if (!canSwitchNavigation.value) return
  sidebarMode.value = !sidebarMode.value
  try { localStorage.setItem(navigationKey.value, sidebarMode.value ? 'rail' : 'bar') } catch { return }
}
const drawerOpen = computed(() => !desktop.value && appStore.mobileOpen)
const header = ref<InstanceType<typeof AppHeader> | null>(null)
const content = ref<HTMLElement | null>(null)

watch(desktop, (wide) => {
  if (wide && appStore.mobileOpen) appStore.setMobileOpen(false)
})

watch(drawerOpen, (open, wasOpen, onCleanup) => {
  if (open) {
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    onCleanup(() => { document.body.style.overflow = previous })
  } else if (wasOpen && !desktop.value) {
    header.value?.focusMenu()
  }
}, { immediate: true, flush: 'post' })

onBeforeUnmount(() => {
  if (drawerOpen.value) appStore.setMobileOpen(false)
})

const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>

<style scoped>
.chart-shell {
  min-height: 100vh;
  background: var(--paper);
  color: var(--ink);
}

.chart-page {
  position: relative;
  min-height: 100vh;
  transition: margin-left .24s var(--ease-tide);
}

@media (min-width: 1024px) {
  .chart-page { margin-left: var(--rail-width); }
}

.skip-content {
  position: fixed;
  z-index: 41;
  left: .75rem;
  top: .75rem;
  transform: translateY(-160%);
  padding: .5rem .875rem;
  border-radius: var(--control-radius);
  background: var(--panel);
  color: var(--link);
}

.skip-content:focus { transform: none; }
#workspace-content { scroll-margin-top: 64px; }
</style>
