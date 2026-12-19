<template>
  <nav class="dash-quick" :aria-label="t('dashboard.quickActions')">
    <RouterLink to="/keys" class="connect">
      <Icon name="key" size="sm" aria-hidden="true" />
      {{ t(keyCount === 0 ? 'dashboard.createApiKey' : 'dashboard.manageKeys') }}
      <Icon name="arrowRight" size="sm" aria-hidden="true" />
    </RouterLink>
    <RouterLink v-if="!isSimple" to="/redeem">
      <Icon name="gift" size="sm" aria-hidden="true" />{{ t('dashboard.redeemCode') }}
    </RouterLink>
    <RouterLink to="/usage">
      <Icon name="chart" size="sm" aria-hidden="true" />{{ t('dashboard.viewUsage') }}
    </RouterLink>
    <RouterLink v-if="canUseBatchImage" to="/batch-image">
      <Icon name="sparkles" size="sm" aria-hidden="true" />{{ t('dashboard.batchImageAgent') }}
    </RouterLink>
  </nav>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'

defineProps<{ isSimple: boolean; keyCount?: number }>()
const { t } = useI18n()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
onMounted(() => { void refreshBatchImageAccess() })
</script>

<style scoped>
nav { display: flex; flex-wrap: wrap; gap: .5rem; }
a {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: .5rem;
  min-height: 2.75rem;
  padding: .5rem .875rem;
  border-radius: var(--control-radius);
  color: var(--link);
  font-size: .875rem;
  font-weight: 600;
}
a:hover { background: var(--well); }
.connect { background: var(--ocean); color: white; padding-inline: 1.25rem; }
.connect:hover { background: #275582; }
@container (max-width: 36rem) {
  nav { justify-content: center; gap: .125rem; }
  a { padding-inline: .5rem; }
  .connect { width: 100%; margin-bottom: .25rem; }
}
</style>
