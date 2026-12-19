<template>
  <div class="access-page">
    <section class="access-atlas">
      <OrbitalScene variant="tunnel" />
      <div v-if="settingsLoaded" class="access-brand tide-enter">
        <img v-if="!wideBrand" :src="siteLogo || '/logo.svg'" alt="" width="52" height="52" />
        <div>
          <h1 v-if="wideBrand"><BrandWordmark :name="siteName" inverse style="--brand-width: 22rem" /></h1>
          <h1 v-else>{{ siteName }}</h1>
          <p>{{ siteSubtitle }}</p>
        </div>
      </div>
    </section>
    <main class="access-content">
      <header class="access-tools">
        <RouterLink to="/home" class="access-return">
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none" aria-hidden="true">
            <path d="M7.5 3.75 2.25 9l5.25 5.25M2.25 9h13.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
          {{ t('accessPanel.home') }}
        </RouterLink>
        <div class="flex items-center gap-1">
          <LocaleSwitcher />
          <PublicThemeButton />
        </div>
      </header>
      <div class="access-body tide-enter">
        <slot />
        <div v-if="$slots.footer" class="access-links">
          <slot name="footer" />
        </div>
      </div>
      <footer>&copy; {{ currentYear }} {{ siteName }}</footer>
    </main>
  </div>
</template>

<script setup lang="ts">
import PublicThemeButton from '@/components/publicPages/PublicThemeButton.vue'
import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { usesWordmark } from '@/utils/branding'
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import OrbitalScene from '@/components/publicPages/OrbitalScene.vue'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'

const { t } = useI18n()
const appStore = useAppStore()

const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const wideBrand = computed(() => usesWordmark(siteName.value, siteLogo.value))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || t('accessPanel.subtitle'))
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)

const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
.access-page.entry-reveal { position: relative; z-index: 1; }
.access-page {
  display: grid;
  grid-template-columns: minmax(0, 47fr) minmax(30rem, 53fr);
  min-height: 100vh;
  min-height: 100svh;
  background: var(--panel);
}
.access-atlas {
  position: sticky;
  top: 0;
  height: 100vh;
  height: 100svh;
  padding: clamp(2rem, 5vw, 6rem);
  background: radial-gradient(ellipse at 55% 59%, #020819 0 5%, #113269 20%, transparent 57%), linear-gradient(145deg, #102c56, #050e21 67%);
  color: white;
}
.access-brand { position: relative; max-width: 92%; overflow-wrap: anywhere; }
.access-brand img {
  background: var(--sand);
  border-radius: 28%;
  padding: .38rem;
  object-fit: contain;
  aspect-ratio: 1;
  margin-bottom: clamp(2rem, 8vh, 6rem);
}
.access-brand h1 { font-size: clamp(2rem, 3.65vw, 4rem); font-weight: 640; letter-spacing: -.045em; line-height: 1.12; }
.access-brand p { margin-top: .8rem; font-size: clamp(.92rem, 1.25vw, 1.15rem); line-height: 1.65; }
.access-content {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: space-between;
  min-width: 0;
  padding: 1.5rem clamp(2rem, 5vw, 5rem);
  gap: 2.5rem;
}
.access-tools, .access-return { display: flex; align-items: center; }
.access-tools { width: 100%; justify-content: space-between; }
.access-return { gap: .5rem; color: var(--muted); min-height: 44px; font-size: .875rem; }
.access-return svg { transition: translate .25s var(--ease-tide); }
.access-return:hover { color: var(--link); }
.access-return:hover svg { translate: -3px 0; }
.access-body { width: min(100%, 25rem); }
.access-body :deep(.access-heading h2) {
  font-size: clamp(1.625rem, 2.3vw, 2.05rem);
  line-height: 1.22;
  letter-spacing: -.035em;
  color: var(--ink);
  font-weight: 650;
}
.access-body :deep(.access-heading p) { color: var(--muted); }
.access-body :deep(.access-error) {
  @apply rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 dark:bg-status-danger-bg dark:text-status-danger;
  overflow-wrap: anywhere;
}
.access-body :deep(form > .btn-primary), .access-body :deep(input.input) { min-height: 46px; }
.access-links { margin-top: 1.65rem; border-top: 1px solid var(--line); padding-top: 1.35rem; font-size: .875rem; text-align: center; }
.access-content footer { color: var(--muted); font-size: .75rem; overflow-wrap: anywhere; max-width: 100%; }
@media (max-width: 800px) {
  .access-page { display: flex; flex-direction: column; }
  .access-atlas { position: relative; height: auto; min-height: 7rem; padding: 1.65rem 1.25rem; }
  .access-atlas { overflow: hidden; }
  .access-brand { display: flex; align-items: center; gap: .85rem; max-width: 75%; }
  .access-brand img { margin: 0; width: 2.625rem; flex-shrink: 0; }
  .access-brand > div { min-width: 0; }
  .access-brand h1 { font-size: 1.4rem; }
  .access-brand p { font-size: .78rem; margin-top: .25rem; line-height: 1.4; }
  .access-content { flex: 1; padding: .625rem 1.25rem 1.25rem; gap: 1.75rem; }
  .access-tools { max-width: 25rem; }
  .access-body :deep(input.input) { font-size: 1rem; }
}
@media (max-height: 560px) and (min-width: 801px) {
  .access-atlas { position: relative; height: auto; }
  .access-brand img { margin-bottom: 1.5rem; }
}
</style>
