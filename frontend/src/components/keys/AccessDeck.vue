<template>
  <section class="access-deck" :aria-label="title" :aria-busy="busy">
    <div class="deck-rail">
      <div class="deck-heading">
        <svg aria-hidden="true" viewBox="0 0 64 48" fill="none" stroke="currentColor" class="tide-enter">
          <path d="M0 36Q16 48 34 28T64 13M0 29Q16 41 31 22T64 7M0 22Q14 35 28 16T64 1" opacity=".32" />
          <path class="route" d="M9 31L28 27 45 13" stroke-dasharray="3 3" stroke-width="1.5" />
          <circle cx="9" cy="31" r="3" fill="var(--panel)" stroke-width="2" />
          <path class="pointer" d="M51 4L48 22 44 14 35 13Z" fill="currentColor" stroke-linejoin="round" />
        </svg>
        <h2>{{ title }}</h2>
        <span v-if="count !== undefined" class="tide-number" role="status" aria-atomic="true"><span :key="count" class="tide-reading">{{ count }}</span></span>
      </div>
      <div v-if="$slots.actions" class="deck-actions"><slot name="actions" /></div>
    </div>
    <div v-if="$slots.default" class="deck-body"><slot /></div>
  </section>
</template>

<script setup lang="ts">
defineProps<{ title: string; count?: string | number; busy?: boolean }>()
</script>

<style scoped>
.access-deck {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: var(--panel-radius);
  color: var(--ink);
  background: var(--panel);
  box-shadow: var(--panel-shadow);
}
.deck-rail, .deck-heading, .deck-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: .6rem;
  min-width: 0;
}
.deck-rail {
  position: relative;
  justify-content: space-between;
  padding: 1rem var(--panel-space);
  border-radius: var(--panel-radius) var(--panel-radius) 0 0;
  background: radial-gradient(ellipse at 0% 0%, color-mix(in srgb, var(--swell) 13%, transparent), transparent 72%), var(--panel);
}
.deck-rail::after {
  content: ''; position: absolute; inset: auto 0 -1px; height: 2px; pointer-events: none;
  background: linear-gradient(90deg, var(--swell), var(--solar) 25%, transparent 72%);
  transform-origin: left; transform: scaleX(.22);
}
.access-deck:focus-within .deck-rail::after, .access-deck[aria-busy='true'] .deck-rail::after { transform: scaleX(1); }
.deck-heading .pointer { color: var(--solar-ink); }
.deck-actions :deep(button:focus-visible), .deck-body :deep(:is(input, button, select):focus-visible) { outline: 2px solid var(--focus); outline-offset: 3px; }
.deck-heading svg { width: 3.25rem; color: var(--link); }
.deck-heading h2 { font-size: 1.125rem; font-weight: 650; overflow-wrap: anywhere; }
.tide-number {
  min-width: 2.25rem;
  text-align: center;
  border-radius: 2rem;
  padding: .15rem .625rem;
  background: var(--panel);
  color: var(--link);
  border: 1px solid var(--line);
  font-size: .8125rem;
}
.deck-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: .85rem;
  padding: 1rem var(--panel-space);
  border-top: 1px solid var(--line);
}
@media (prefers-reduced-motion: no-preference) and (forced-colors: none) {
  .deck-rail::after, .pointer { transition: transform .46s var(--ease-tide); }
  .access-deck:focus-within .pointer { transform: translate(5px, -2px); }
  .access-deck[aria-busy='true'] .route { animation: route-sweep 1s linear 3; }
  @keyframes route-sweep { to { stroke-dashoffset: -18; } }
}
@media (pointer: coarse) {
  .deck-actions :deep(button), .deck-body :deep(.key-filters :is(input, button, select)) { min-height: 2.75rem; }
}
@media (max-width: 40rem) {
  .deck-rail { padding-block: .75rem; }
  .deck-actions:not(:has(> :only-child)) { width: 100%; }
  .deck-heading svg { width: 2.25rem; }
}
</style>
