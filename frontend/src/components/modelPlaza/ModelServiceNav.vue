<template>
  <section class="service-rail tide-enter" :aria-busy="busy">
    <nav v-if="links.length > 1" :aria-label="t('serviceRail.title')">
      <template v-for="link in links" :key="link.path">
        <span v-if="route.path === link.path" aria-current="page">
          <Icon :name="link.icon" size="sm" aria-hidden="true" />{{ t(link.label) }}
        </span>
        <RouterLink v-else :to="destination(link.path)">
          <Icon :name="link.icon" size="sm" aria-hidden="true" />{{ t(link.label) }}
        </RouterLink>
      </template>
    </nav>
    <div class="readout" role="status">
      <span v-if="model && links.length > 1" class="model" :title="model">{{ model }}</span>
      <span :key="stamp" class="beacon" :class="{ busy, failed }" aria-hidden="true"></span>
      {{ busy ? t('common.loading') : summary }}
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const props = defineProps<{ model?: string; summary: string; busy: boolean; failed?: boolean; stamp?: number }>()
const route = useRoute()
const auth = useAuthStore()
const app = useAppStore()
const { t } = useI18n()
const entries = [
  { path: '/model-plaza', label: 'nav.modelPlaza', icon: 'cube', flag: FeatureFlags.modelPlaza },
  { path: '/available-channels', label: 'nav.availableChannels', icon: 'server', flag: FeatureFlags.availableChannels },
  { path: '/monitor', label: 'nav.channelStatus', icon: 'chartBar', flag: FeatureFlags.channelMonitor },
] as const
const links = computed(() => {
  if (!auth.isAuthenticated || app.backendModeEnabled) return []
  return entries.filter(entry => isFeatureFlagEnabled(entry.flag) &&
    !(auth.isSimpleMode && entry.path === '/available-channels'))
})
function destination(path: string) {
  return { path, query: {
    embedded: path === '/model-plaza' ? '1' : undefined,
    model: props.model && !props.model.includes(',') ? props.model : undefined,
  } }
}
</script>

<style scoped>
.service-rail, nav, nav > *, .readout { display: flex; align-items: center; gap: .45rem; }
.service-rail { justify-content: space-between; flex-wrap: wrap; gap: .65rem; }
nav { flex-wrap: wrap; background: var(--well); padding: .23rem; border: 1px solid var(--line); border-radius: 15px; gap: .15rem; }
nav > * { color: var(--muted); font-size: .825rem; padding: .58rem .85rem; border-radius: 11px; font-weight: 600; transition: background .2s, color .2s; }
nav a:hover { color: var(--link); background: var(--panel); }
nav [aria-current] { background: var(--ocean); color: white; box-shadow: 0 3px 10px #3468a12b; }
.readout { flex-wrap: wrap; color: var(--muted); font-size: .8rem; font-variant-numeric: tabular-nums; }
.model { color: var(--link); font-weight: 600; max-width: min(55vw,18rem); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.beacon { width: .44rem; height: .44rem; border-radius: 50%; background: currentColor; color: var(--link); }
.failed { color: #c17931; }
@media (prefers-reduced-motion: no-preference) {
  .beacon:not(.failed) { animation: sounding .85s ease-out; }
  .beacon.busy { animation: sounding 1.1s infinite ease-out; }
  @keyframes sounding { from { box-shadow: 0 0 0 0 currentColor; } to { box-shadow: 0 0 0 .55rem transparent; } }
}
@media (max-width: 600px) {
  nav { width: 100%; }
  nav > * { flex: 1; justify-content: center; padding: .55rem .15rem; min-height: 42px; text-align: center; font-size: .75rem; }
  nav :deep(svg) { display: none; }
}
</style>
