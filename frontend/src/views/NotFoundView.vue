<template>
  <main class="grid min-h-screen place-items-center bg-[var(--paper)] p-4 text-[var(--ink)]">
    <section class="tide-enter w-full max-w-2xl overflow-hidden rounded-[var(--panel-radius)] border border-[var(--line)] bg-[var(--panel)]">
      <div class="relative overflow-hidden bg-[var(--ocean)] px-6 py-10 sm:px-10">
        <TideArtwork />
        <BrandWordmark v-if="usesWordmark(siteName, siteLogo)" :name="siteName" inverse class="relative mb-6" />
        <p v-else class="relative mb-6 break-words text-lg font-semibold text-white">{{ siteName }}</p>
        <p class="tide-number relative text-7xl font-semibold tracking-tight text-white sm:text-8xl">404</p>
      </div>
      <div class="p-6 sm:p-10">
        <h1 class="text-2xl font-semibold">{{ t('errors.pageNotFound') }}</h1>
        <p class="mt-2 text-[var(--muted)]">{{ t('home.notFound') }}</p>
        <div class="mt-7 flex flex-wrap items-center gap-3">
          <RouterLink :to="destination" class="btn btn-primary">
            {{ authStore.isAuthenticated ? t('home.goToDashboard') : t('home.returnHome') }}
          </RouterLink>
          <button v-if="canGoBack" type="button" class="btn btn-secondary" @click="router.back()">
            <Icon name="arrowLeft" size="md" class="mr-2" />{{ t('common.back') }}
          </button>
          <RouterLink v-else class="btn btn-secondary" :to="authStore.isAuthenticated ? '/home' : '/login'">
            {{ authStore.isAuthenticated ? t('home.returnHome') : t('home.login') }}
          </RouterLink>
        </div>
      </div>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import TideArtwork from '@/components/common/TideArtwork.vue'
import { useAuthStore } from '@/stores/auth'

import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { usesWordmark } from '@/utils/branding'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const router = useRouter()
const authStore = useAuthStore()
const site = useAppStore()
const siteName = computed(() => site.siteName || 'Sub2API')
const siteLogo = computed(() => site.siteLogo || '')
const previous = router.options.history.state.back
const canGoBack = typeof previous === 'string' && previous.startsWith('/') && !previous.startsWith('//') &&
  router.resolve(previous).name !== router.currentRoute.value.name
const destination = computed(() => {
  if (!authStore.isAuthenticated) return '/home'
  return authStore.isAdmin ? '/admin/dashboard' : '/dashboard'
})
</script>
