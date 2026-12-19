<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      :title="siteName"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <div v-else class="landing" :data-testid="compactHomeEnabled ? 'compact-home' : 'default-home'">
    <PublicMasthead :hide-brand="hasWordmark" :site-name="siteName" :site-logo="siteLogo" :doc-url="docUrl">
      <RouterLink to="/wiki">{{ t('nav.wiki') }}</RouterLink>
      <RouterLink v-if="showModelPlazaEntry" to="/model-plaza">{{ t('nav.modelPlaza') }}</RouterLink>
      <RouterLink to="/key-usage">{{ t('home.lookup') }}</RouterLink>
      <template #account>
        <RouterLink :to="accountPath" class="account" @click.capture="openEntry($event, accountPath)" :data-testid="compactHomeEnabled ? 'compact-account-link' : 'account-link'">
          <span v-if="userInitial && isAuthenticated && !compactHomeEnabled" class="hidden sm:inline" aria-hidden="true">{{ userInitial }} ·</span>
          {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
        </RouterLink>
      </template>
    </PublicMasthead>

    <OrbitalScene variant="saturn" />
    <main class="mx-auto flex w-full flex-1 items-center">
      <section class="chart tide-enter">
        <div class="relative">
          <h1 v-if="hasWordmark" class="hero-mark"><BrandWordmark :name="siteName" inverse /></h1>
          <h1 v-else>{{ siteName }}</h1>
          <p class="subtitle whitespace-pre-wrap">{{ siteSubtitle }}</p>
          <div class="mt-8 flex flex-wrap gap-3">
            <RouterLink :to="accountPath" class="launch orbit-action" @click.capture="openEntry($event, accountPath)">
              <span>{{ isAuthenticated ? t('home.goToDashboard') : t(compactHomeEnabled ? 'home.login' : 'home.getStarted') }}</span>
              <Icon name="arrowRight" size="md" aria-hidden="true" />
            </RouterLink>
            <RouterLink v-if="canRegister" to="/register" class="guide" @click.capture="openEntry($event, '/register')">{{ t('auth.signUp') }}</RouterLink>
            <RouterLink v-else-if="!compactHomeEnabled && isAuthenticated" to="/keys" class="guide">{{ t('nav.apiKeys') }}</RouterLink>
          </div>
        </div>
      </section>
    </main>
    <footer class="flex flex-wrap items-center gap-5 text-xs">
      <span>© {{ currentYear }}<template v-if="!hasWordmark"> {{ siteName }}</template></span>
      <a v-if="!compactHomeEnabled" :href="githubUrl" target="_blank" rel="noopener noreferrer" class="hover:underline">GitHub ↗</a>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import PublicMasthead from '@/components/publicPages/PublicMasthead.vue'
import OrbitalScene from '@/components/publicPages/OrbitalScene.vue'
import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { useEntryReveal } from '@/components/publicPages/useEntryReveal'
import { usesWordmark } from '@/utils/branding'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()
const openEntry = useEntryReveal()

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const hasWordmark = computed(() => usesWordmark(siteName.value, ''))
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const userInitial = computed(() => {
  const user = authStore.user
  if (!user || !user.email) return ''
  return user.email.charAt(0).toUpperCase()
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

const accountPath = computed(() => isAuthenticated.value ? dashboardPath.value : '/login')
const canRegister = computed(() => !compactHomeEnabled.value && !isAuthenticated.value &&
  appStore.cachedPublicSettings?.registration_enabled === true && !appStore.cachedPublicSettings.backend_mode_enabled)

onMounted(() => {
  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.landing {
  --ink: #f5f8ff;
  --muted: #ccdaef;
  --link: white;
  --well: #ffffff14;
  --line: #a7c8ff29;
  --gutter: clamp(1.5rem, 5vw, 6rem);
  isolation: isolate;
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  min-height: 100svh;
  color: var(--ink);
  overflow-wrap: anywhere;
  background: radial-gradient(ellipse at 6% 62%, #102852 0%, transparent 48%),
    radial-gradient(ellipse at 77% 53%, #090d1d, transparent 60%), #030916;
}
html.dark .landing { background: radial-gradient(ellipse at 13% 58%, #081731, transparent 55%), #010309; }
.landing :deep(.masthead) { border: 0; }
.landing :deep(.masthead nav) { max-width: none; padding: 1.25rem var(--gutter); }
.landing :deep(.masthead .links:first-child) { margin-right: auto; }
.chart .hero-mark { --brand-width: 100%; width: min(36vw, 36rem); margin: 0 0 1.55rem; }
.landing :deep(.masthead nav > .relative > button) { color: var(--muted); }
.landing :deep(.masthead nav > .relative > button:hover) { background: var(--well); }
.landing :deep(.masthead .account) { border: 1px solid #a8c8ff55; background: #14294e7a; border-radius: 2rem; }
.landing :deep(.masthead .account:hover) { background: #254778; text-decoration: none; }
.landing :deep(:is(button, a):focus-visible) { outline: 2px solid var(--solar-light); outline-offset: 4px; }
.chart { width: 49%; padding: 4rem 0 4rem calc(var(--gutter) * 1.45); }
.chart h1 {
  font-size: clamp(2rem, 5.65vw, 7rem);
  line-height: 1.08;
  font-weight: 650;
  letter-spacing: -.045em;
  margin: 0 0 1.1rem;
}
.subtitle { color: var(--muted); font-size: clamp(1rem, 1.45vw, 1.4rem); line-height: 1.65; }
.launch, .guide {
  display: inline-flex;
  gap: 1.5rem;
  align-items: center;
  min-height: 3rem;
  padding: .65rem 1.25rem;
  border-radius: 2rem;
  font-weight: 600;
}
.launch { background: #f4f8ff; color: var(--midnight); }
.launch::before {
  background: linear-gradient(105deg, var(--solar-light), var(--solar));
  clip-path: circle(.27rem at 1.5rem 50%);
}
.launch > span { padding-inline-start: 1.05rem; transition: translate .36s var(--ease-tide); }
.launch > svg { flex-shrink: 0; transition: translate .36s var(--ease-tide); }
@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) {
  .launch:hover > span { translate: -.5rem 0; }
  .launch:hover > svg { translate: .25rem 0; }
}
.guide { border: 1px solid #aecaff62; color: var(--ink); }
.chart .guide:hover { background: #ffffff14; }
footer { position: relative; width: fit-content; max-width: calc(100% - 5rem); padding: 1.75rem 0 1.75rem var(--gutter); color: #98acc9; }
footer a:hover { color: white; }
@media (max-width: 52rem) {
  .landing :deep(.masthead .links:first-child) { order: 0; width: auto; padding: 0; border: 0; }
}
@media (max-width: 44rem) {
  .landing { --gutter: 1rem; }
  .landing :deep(.masthead nav) { padding-block: .65rem; }
  .landing :deep(.masthead .links) { justify-content: center; border: 0; }
  main { padding: 1.75rem 0 min(82vw, 43svh); }
  .chart { width: 100%; text-align: center; padding: 0 1.25rem 1rem; }
  .chart h1 { font-size: clamp(2rem, 11vw, 4rem); margin-bottom: .7rem; }
  .chart .hero-mark { width: min(80vw, 25rem); margin: 0 auto 1.15rem; }
  .chart .flex { justify-content: center; margin-top: 1.4rem; }
  .chart .launch, .chart .guide { justify-content: center; padding-inline: 1rem; gap: .65rem; }
  footer { padding-block: 1.25rem; }
}
@media (max-width: 35rem) {
  .landing :deep(.masthead .links:first-child) { order: 1; width: 100%; padding-top: .25rem; }
  .landing :deep(.masthead .account) { margin-left: auto; }
}
</style>
