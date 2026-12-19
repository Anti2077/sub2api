<template>
  <header class="masthead">
    <nav class="mx-auto flex max-w-7xl flex-wrap items-center gap-2 px-4 py-3 sm:px-6 lg:px-8">
      <RouterLink v-if="!hideBrand" to="/home" class="flex min-w-0 flex-1 items-center gap-2 font-semibold" :title="siteName">
        <BrandWordmark v-if="usesWordmark(siteName, siteLogo)" :name="siteName" />
        <template v-else>
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 shrink-0 rounded-lg object-contain" />
          <span class="truncate">{{ siteName }}</span>
        </template>
      </RouterLink>
      <div v-if="$slots.default || docUrl" class="links flex flex-wrap items-center">
        <slot />
        <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" :title="t('home.viewDocs')">
          {{ t('home.docs') }} <span aria-hidden="true">↗</span>
        </a>
      </div>
      <LocaleSwitcher />
      <PublicThemeButton />
      <slot name="account" />
    </nav>
  </header>
</template>

<script setup lang="ts">
import PublicThemeButton from './PublicThemeButton.vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { usesWordmark } from '@/utils/branding'

defineProps<{ siteName: string; siteLogo: string; docUrl?: string; hideBrand?: boolean }>()
const { t } = useI18n()
</script>

<style scoped>
.masthead {
  position: relative;
  z-index: 20;
  color: var(--ink);
  border-bottom: 1px solid var(--line);
}
.links :deep(a) {
  display: inline-flex;
  min-height: 2.5rem;
  align-items: center;
  gap: .35rem;
  padding-inline: .65rem;
  color: var(--muted);
  font-size: .875rem;
  font-weight: 500;
  border-radius: var(--control-radius);
}
.links :deep(a:hover) { color: var(--link); background: var(--well); }
.masthead :slotted(.account) {
  display: inline-flex;
  align-items: center;
  gap: .45rem;
  min-height: 2.5rem;
  padding: .4rem .85rem;
  background: var(--ocean);
  color: white;
  font-size: .875rem;
  font-weight: 600;
  border-radius: var(--control-radius);
}
.masthead :slotted(.account:hover) { text-decoration: underline; }
@media (max-width: 52rem) {
  .links { order: 1; width: 100%; border-top: 1px solid var(--line); padding-top: .35rem; }
  .links :deep(a) { padding-inline: .45rem; }
}
@media (max-width: 26rem) {
  .masthead nav { gap: .2rem; }
  .masthead nav > a:first-child { flex-basis: 100%; min-height: 2.5rem; }
  .masthead :slotted(.account) { margin-inline-start: auto; }
  .masthead :slotted(.account) { padding-inline: .55rem; }
}
</style>
