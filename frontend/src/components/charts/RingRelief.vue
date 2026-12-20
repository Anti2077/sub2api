<template>
  <div class="share-relief" :class="{ linked: linked && !reduceMotion, 'has-arcs': arcs.length > 0 }">
    <div class="source"><slot /></div>
    <svg v-if="arcs.length" class="relief" viewBox="0 0 120 120" aria-hidden="true">
      <g class="side" transform="translate(0 1.5)">
        <circle v-for="arc in arcs" :key="arc.index" cx="60" cy="60" r="46" pathLength="100"
          :stroke="arc.color" :stroke-dasharray="arc.dash" :transform="arc.turn" />
      </g>
      <g v-for="arc in arcs" :key="arc.index" class="face" :class="{ elevated: arc.index === active }">
        <circle cx="60" cy="60" r="46" pathLength="100" :stroke="arc.color" :stroke-dasharray="arc.dash" :transform="arc.turn" />
      </g>
    </svg>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { reduceMotion } from '@/components/common/motionPreference'

const props = defineProps<{
  parts: { amount: number; color: string }[]
  active: number
  linked: boolean
}>()

const arcs = computed(() => {
  const total = props.parts.reduce((sum, part) => sum + Math.max(0, part.amount), 0)
  if (!total) return []
  let offset = 0
  return props.parts.flatMap(({ amount, color }, index) => {
    if (!(amount > 0)) return []
    const percent = amount / total * 100
    const gap = percent === 100 || props.parts.length > 12 ? 0 : Math.min(.75, percent * .1)
    const sweep = percent - gap
    const turn = `rotate(${(offset + gap / 2) * 3.6 - 90} 60 60)`
    offset += percent
    return [{ index, color, turn, dash: `${sweep} ${100 - sweep}` }]
  })
})
</script>

<style scoped>
.share-relief { position: relative; width: 100%; min-width: 0; aspect-ratio: 1; }
.source { position: absolute; inset: 0; }
.relief { display: none; position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; pointer-events: none; fill: none; stroke-width: 13; }
@media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .source { transition: opacity .16s; }
  .relief { display: block; opacity: 0; transition: opacity .16s; filter: drop-shadow(0 4px 3px #08254730); }
  .prism-plane.lit .has-arcs .source, .has-arcs.linked .source { opacity: 0; }
  .prism-plane.lit .share-relief .relief, .linked .relief { opacity: 1; }
  .side { filter: brightness(.63); }
  .face { transition: transform .24s var(--ease-tide), stroke-width .24s var(--ease-tide); }
  .prism-plane.lit .face, .linked .face { transform: translateY(-2px); }
  .prism-plane.lit .face.elevated, .linked .face.elevated { transform: translateY(-4.5px); stroke-width: 15; }
}
</style>
