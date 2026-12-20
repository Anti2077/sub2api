<template>
  <button type="button" class="motion-switch" role="switch" :aria-checked="enabled"
    :aria-disabled="systemReduced || undefined" :aria-label="label" :title="hint"
    @click="!systemReduced && toggleReducedMotion()">
    <span class="full">{{ label }}</span>
    <span class="compact" aria-hidden="true">{{ t(systemReduced ? 'accessPanel.motionSystemShort' : 'accessPanel.reduceMotionShort') }}</span>
    <span class="track" aria-hidden="true"><span /></span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import { reduceMotion, toggleReducedMotion } from '@/components/common/motionPreference'

const { t } = useI18n()
const systemReduced = useMediaQuery('(prefers-reduced-motion: reduce)')
const enabled = computed(() => systemReduced.value || reduceMotion.value)
const label = computed(() => t(systemReduced.value ? 'accessPanel.motionSystem' : 'accessPanel.reduceMotion'))
const hint = computed(() => systemReduced.value ? label.value : t('accessPanel.motionHint'))
</script>

<style scoped>
.motion-switch {
  display: inline-flex; align-items: center; justify-content: center; gap: .625rem;
  min-width: 44px; min-height: 44px; padding: .375rem .625rem; border-radius: var(--control-radius);
  font-size: .875rem; font-weight: 500; white-space: nowrap; color: var(--muted);
}
.motion-switch:is(:hover, :focus-visible) { background: var(--well); }
.motion-switch:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.motion-switch[aria-checked=true] { color: var(--link); }
.motion-switch[aria-disabled=true] { cursor: default; }
.compact { display: none; }
.track {
  display: flex; align-items: center; width: 34px; height: 20px; padding: 3px;
  border-radius: 1rem; background: var(--muted); color: var(--panel);
}
.track span { width: 14px; height: 14px; border-radius: 50%; background: currentColor; }
[aria-checked=true] .track { background: var(--link); justify-content: flex-end; }
@media (max-width: 519.98px) {
  .motion-switch { flex-direction: column; gap: 3px; padding: 2px 0; font-size: .6875rem; line-height: 1.2; }
  .compact { display: inline; }
  .full { display: none; }
  .track { width: 28px; height: 16px; padding: 2px; }
  .track span { width: 12px; height: 12px; }
}
@media (forced-colors: active) {
  .track { outline: 1px solid ButtonText; }
  .track span { background: ButtonText; forced-color-adjust: none; }
}
</style>
