<template>
  <div class="machine">
    <div class="rail" aria-hidden="true">ANTI2077 API · RECEIPT <i /></div>
    <div v-if="slip" class="chute">
      <article ref="paper" tabindex="-1" role="status" :aria-label="t('redeem.redeemSuccess')">
        <img :src="logo" alt="Anti2077 API" width="148" height="21" />
        <h3>{{ t('redeem.slipTitle') }}</h3>
        <p>{{ t('redeem.beforeSlip') }} <b>${{ slip.before.toFixed(2) }}</b></p>
        <p class="credit">{{ t('redeem.added') }} <b>{{ slip.value > 0 ? '+' : '' }}${{ slip.value.toFixed(2) }}</b></p>
        <p class="total">{{ t('redeem.afterSlip') }} <strong>${{ slip.after.toFixed(2) }}</strong></p>
        <p v-if="stamp">{{ t('redeem.slipTime') }} <span>{{ stamp }}</span></p>
        <p v-if="slip.id">{{ t('redeem.slipId') }} <span>#{{ slip.id }}</span></p>
        <p>{{ t('redeem.redeemCodeLabel') }} <span>{{ slip.mask }}</span></p>
        <div class="bars" aria-hidden="true" />
      </article>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import logo from '@/assets/wordmark-light.svg'
const { t } = useI18n()
export interface Slip {
  before: number
  after: number
  value: number
  mask: string
  id?: number
  used_at?: string
}
const props = defineProps<{ slip: Slip | null }>()
const emit = defineEmits<{ dismiss: [] }>()
const paper = ref<HTMLElement>()
const stamp = computed(() => {
  const at = Date.parse(props.slip?.used_at || '')
  return Number.isFinite(at) ? new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'short',
  }).format(at) : ''
})
watch(paper, (el, _, cleanup) => {
  if (!el) return
  el.focus({ preventScroll: true })
  function outside(event: MouseEvent) {
    if (event.target instanceof Element && !event.composedPath().includes(el!) &&
      !event.target.closest('button,a,input,select,textarea,summary,[role=button]')) emit('dismiss')
  }
  function escape(event: KeyboardEvent) {
    if (event.key === 'Escape') emit('dismiss')
  }
  document.addEventListener('click', outside)
  document.addEventListener('keydown', escape)
  cleanup(() => {
    document.removeEventListener('click', outside)
    document.removeEventListener('keydown', escape)
  })
}, { flush: 'post' })
</script>
<style scoped>
.machine { width:min(390px,100%); margin:auto; position:relative; z-index:5 }
.rail { padding:0 12px 10px; font-size:10px; letter-spacing:.18em }
i { float:right; margin-top:5px; width:6px; height:6px; border-radius:50%; background:#33caa4 }
.machine::after { content:''; display:block; position:relative; height:14px; border:1px solid #445673; border-radius:10px; background:linear-gradient(#202f45,#02060c 70%,#172135) }
.chute { position:absolute; top:calc(100% - 4px); inset-inline:4%; overflow:hidden; filter:drop-shadow(0 10px 12px #0003) }
article { background:linear-gradient(#d3cfc6,#f8f3e8 18px); color:#253349; padding:19px clamp(12px,3vw,23px) 26px; font-variant-numeric:tabular-nums; animation:feed 1s cubic-bezier(.32,.1,.28,1); mask:linear-gradient(black 0 0) top/100% calc(100% - 7px) no-repeat,conic-gradient(from 135deg at top,black 90deg,transparent 0) bottom/16px 8px repeat-x }
@keyframes feed { from { transform:translateY(-100%) } }
@media(prefers-reduced-motion:reduce){ article { animation:none } }
img,.bars { margin:auto }
h3 { text-align:center; font-size:18px; font-weight:650; margin:6px 0 12px; padding-bottom:10px; border-bottom:1px dashed #bbb6ab }
p { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:4px; margin:6px 0; font-size:13px; overflow-wrap:anywhere }
.credit { color:#14644e }
.total { border-block:1px dashed #bbb6ab; padding:8px 0; margin:12px 0 }
strong { font-size:25px }
.total ~ p { color:#555e66; font-size:11px }
.bars { margin-top:14px; width:112px; height:15px; background:repeating-linear-gradient(90deg,#505860 0 1px,transparent 1px 3px,#505860 3px 5px,transparent 5px 8px) }
</style>
