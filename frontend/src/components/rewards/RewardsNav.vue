<template>
  <nav class="reward-switch" :aria-label="t('rewards.hub')">
    <RouterLink
      v-for="link in links"
      :key="link.id"
      :to="link.path"
      :aria-current="current === link.id ? 'page' : undefined"
      :class="{ selected: current === link.id }"
    >
      <RewardIcon :name="link.icon" aria-hidden="true" />
      {{ t(`rewards.${link.label}`) }}
    </RouterLink>
  </nav>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import RewardIcon from './RewardIcon.vue'

defineProps<{ current: 'benefits' | 'bag' }>()
const { t } = useI18n()
const links = [
  { id: 'bag', path: '/cards?tab=bag', icon: 'bag', label: 'bag' },
  { id: 'benefits', path: '/incentives', icon: 'gift', label: 'claimBenefits' },
]
</script>

<style scoped>
.reward-switch { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); max-width: 24rem; padding: .3rem; margin-bottom: 1.25rem; border: 1px solid var(--line); background: var(--panel); border-radius: 1rem; box-shadow: var(--panel-shadow); }
.reward-switch a { display: flex; align-items: center; justify-content: center; gap: .5rem; min-height: 2.875rem; color: var(--muted); font-size: .875rem; font-weight: 600; border-radius: .75rem; transition: background .2s, color .2s; text-align: center; }
.reward-switch svg { width: 1.125rem; height: 1.125rem; }
.reward-switch a:hover { background: var(--well); color: var(--link); }
.reward-switch .selected { background: var(--ocean); color: white; }
@media (max-width: 540px) { .reward-switch a { flex-direction: column; gap: .25rem; padding: .5rem .125rem; font-size: .8rem; } }
</style>
