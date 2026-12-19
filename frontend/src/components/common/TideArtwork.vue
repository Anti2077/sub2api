<template>
  <div aria-hidden="true" class="tide-art" :class="{ 'tide-art--cover': cover }">
    <svg viewBox="0 0 760 490" preserveAspectRatio="none" fill="none" focusable="false">
      <g class="tide-grid" stroke="currentColor" stroke-width=".65">
        <path v-for="index in 9" :key="index" :d="`M${index * 80} 0v490`" />
        <path v-for="index in 6" :key="`row-${index}`" :d="`M0 ${index * 80}h760`" />
      </g>
      <g class="tide-bank tide-bank--far">
        <path fill="var(--swell)" d="M-60 446C160 409 321 464 475 311S685 84 820 121V530H-60Z" />
        <path v-for="index in 11" :key="index" :transform="`translate(0 ${-index * 8})`"
          stroke="var(--foam)" stroke-width=".85" opacity=".38" vector-effect="non-scaling-stroke"
          d="M-60 446C160 409 321 464 475 311S685 84 820 121" />
      </g>
      <g class="tide-bank tide-bank--near">
        <path fill="var(--foam)" d="M-60 495C175 440 375 521 518 355S701 221 820 184V530H-60Z" />
        <path v-for="index in 6" :key="index" :transform="`translate(0 ${-index * 9})`"
          stroke="var(--sand)" stroke-width=".8" opacity=".57" vector-effect="non-scaling-stroke"
          d="M-60 495C175 440 375 521 518 355S701 221 820 184" />
      </g>
      <path class="tide-bank tide-bank--beach" fill="var(--sand)" d="M210 529C357 474 492 502 583 397S757 272 820 275V540H210Z" />
      <path class="tide-course" d="M335 525Q617 395 611 44" stroke="var(--sand)" stroke-width="1.4" stroke-dasharray="4 7" vector-effect="non-scaling-stroke" />
    </svg>
    <span class="tide-beacon" />
  </div>
</template>

<script setup lang="ts">
defineProps<{ cover?: boolean }>()
</script>

<style scoped>
.tide-art {
  position: absolute;
  inset: 0;
  pointer-events: none;
  overflow: hidden;
  background: var(--ocean);
  color: var(--foam);
}
.tide-art svg {
  position: absolute;
  right: 0;
  bottom: 0;
  width: 74%;
  height: 100%;
  mask-image: linear-gradient(to right, transparent, black 42%);
}
.tide-grid { opacity: .16; }
.tide-art--cover svg {
  width: 138%;
  height: 72%;
  mask-image: linear-gradient(to bottom, transparent, black 20%);
}
.tide-beacon {
  position: absolute;
  right: 14.5%;
  top: 9%;
  width: .58rem;
  aspect-ratio: 1;
  border-radius: 50%;
  translate: 50% -50%;
  background: var(--sand);
  box-shadow: 0 0 0 5px rgb(242 239 230 / 16%);
}
.tide-art--cover .tide-beacon { top: 34.48%; right: 27.05%; }
.tide-beacon::after {
  content: '';
  position: absolute;
  inset: -.55rem;
  border: 1px solid currentColor;
  border-radius: inherit;
}
@media (prefers-reduced-motion: no-preference) {
  .tide-bank { animation: tide-fold 1.15s var(--ease-tide) backwards; }
  .tide-bank--near { animation-delay: 90ms; }
  .tide-bank--beach { animation-delay: 180ms; }
  .tide-beacon::after { animation: tide-ping 2s ease-out 2; }
  .tide-course { animation: tide-trace 3.2s ease-out; }
}
@keyframes tide-fold { from { transform: translate(32px, 42px); opacity: .08; } }
@keyframes tide-ping { from { scale: .45; } to { scale: 2.1; opacity: 0; } }
@keyframes tide-trace { from { stroke-dashoffset: 99; } }
</style>
