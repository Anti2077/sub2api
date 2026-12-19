<template>
  <AppLayout>
    <div class="reward-page tide-enter">
      <RewardsNav current="bag" />
      <div class="bag-status">
        <header class="bag-heading">
          <div>
            <h2>{{ t(tab === 'records' ? 'rewards.records' : 'rewards.bag') }}</h2>
            <p class="rw-caption">{{ t(tab === 'records' ? 'rewards.reconciliation' : 'rewards.cardNote') }}</p>
          </div>
          <div class="bag-actions">
            <RouterLink v-if="tab === 'bag'" class="rw-link" to="/cards?tab=records">
              <RewardIcon name="clock" />{{ t('rewards.records') }}
            </RouterLink>
            <RouterLink v-else class="rw-link" to="/cards?tab=bag">
              <RewardIcon name="bag" />{{ t('rewards.viewBag') }}
            </RouterLink>
            <button type="button" class="rw-link" :disabled="busy || loading" @click="load">
              <RewardIcon name="refresh" />{{ t('rewards.refresh') }}
            </button>
          </div>
        </header>
        <p v-if="notice" role="status" class="rw-success"><RewardIcon name="check" />{{ notice }}</p>
        <p v-if="error" role="alert" class="rw-alert">
          {{ error }}
          <button type="button" class="rw-link" :disabled="busy || loading" @click="load">{{ t('dashboard.retry') }}</button>
        </p>
        <p v-if="loading" role="status" class="rw-caption">{{ t('rewards.loading') }}</p>
      </div>
      <template v-if="tab === 'bag'">
        <div v-if="cards.length" class="bag-options">
          <nav class="cards-filter" :aria-label="t('rewards.bag')">
            <button v-for="state in filters" :key="state" type="button" :aria-pressed="filter === state" @click="filter = state">
              {{ t(`rewards.${state === 'history' ? 'historyCards' : state}`) }}<span>{{ filterCount(state) }}</span>
            </button>
          </nav>
          <span v-if="activeTokens > 0" class="token-balance tide-number">
            <RewardIcon name="crystal" />{{ t('rewards.activeTokens') }} <strong>{{ activeTokens.toLocaleString() }}</strong>
          </span>
        </div>
        <div v-if="!loading && !error && !cards.length" class="rw-panel rw-empty">
          <RewardIcon name="ticket" />
          <h3>{{ t('rewards.bagWaiting') }}</h3>
          <p>{{ t('rewards.empty') }}</p>
          <RouterLink class="btn btn-primary" to="/incentives">{{ t('rewards.claimBenefits') }}</RouterLink>
        </div>
        <p v-if="!loading && !error && cards.length && !filteredCards.length" class="rw-empty">
          {{ t('rewards.noFilteredCards') }}
          <button type="button" class="rw-link" @click="filter = 'all'">{{ t('common.reset') }}</button>
        </p>
        <div v-if="loading && !cards.length" class="cards-skeleton" aria-hidden="true"><span/><span/><span/></div>
        <div class="cards-grid">
          <article v-for="card in filteredCards"
                   :key="card.id"
                   class="reward-ticket"
                   :class="[`ticket-${card.template.kind}`,{'ticket-ended':!['unused','active'].includes(card.status)}]">
            <div class="ticket-top">
              <span class="ticket-symbol">
                <RewardIcon :name="cardIcon(card)" />
              </span><span class="ticket-status"
                           :class="`status-${card.status}`">
                <i />{{ t(`rewards.${card.status}`) }}
              </span>
            </div><p class="rw-eyebrow">
              {{ t(`rewards.${card.template.kind}`) }}
            </p><h2>
              {{ card.template.name }}
            </h2><p class="ticket-scope">
              {{ card.template.kind !== 'group_rate' ? templateModels(card.template).join(', ') : `${t('rewards.groups')} #${card.template.group_ids.join(', #')}` }}
            </p><div class="ticket-value">
              <template v-if="card.template.kind==='model_tokens'">
                <strong>
                  {{ card.remaining_tokens.toLocaleString() }}
                </strong><span>
                  / {{ card.template.tokens.toLocaleString() }} Token
                </span><div class="rw-progress">
                  <span :style="{width:`${tokenPercent(card)}%`}" />
                </div>
              </template><template v-else-if="card.template.kind==='group_rate'">
                <strong>
                  {{ card.template.rate }}<small>
                    ×
                  </small>
                </strong><span>
                  {{ t('rewards.rate') }} · {{ card.template.hours }} {{ t('rewards.hours') }}
                </span>
              </template><template v-else>
                <strong>
                  {{ card.template.hours }}<small>
                    h
                  </small>
                </strong><span>
                  {{ t('rewards.freeText') }}
                </span>
              </template>
            </div><div class="ticket-perforation" /><div class="ticket-bottom">
              <div class="ticket-meta">
                <span>
                  {{ t(`rewards.source_${card.source}`) }}
                </span><span>
                  #{{ card.id.toString().padStart(5,'0') }}
                </span>
              </div><p class="ticket-expiry">
                <RewardIcon name="clock" /><span>
                  {{ t(card.expires_at?'rewards.expires':'rewards.claim') }}<time>
                    {{ date(card.expires_at || card.claim_expires_at) }}
                  </time>
                </span>
              </p><button v-if="card.status==='unused'"
                          class="btn btn-primary"
                          :disabled="busy || loading || !!error"
                          @click="pendingCard=card">
                {{ t('rewards.activate') }}<RewardIcon class="rw-button-icon"
                                                       name="arrow" />
              </button><p v-else-if="card.status==='active'"
                          class="ticket-active-note">
                <RewardIcon name="check" />{{ t('rewards.keyReady') }}
              </p><p v-else
                     class="rw-caption">
                {{ t(`rewards.${card.status}`) }}
              </p>
            </div>
          </article>
        </div>
        <p v-if="cards.length"
           class="rw-note mt-6">
          <RewardIcon name="shield" />{{ t('rewards.typeNote') }}
        </p>
      </template>
      <section v-else-if="tab === 'records' && !loading && !error" class="rw-panel cards-records">
        <p v-if="!records.length" class="rw-empty">{{ t('rewards.noRecords') }}</p>
        <article v-for="row in records"
                     :key="row.id"
                     class="usage-row">
          <div class="usage-heading">
            <strong>
              {{ row.model }}
            </strong><time>
              {{ date(row.created_at) }}
            </time>
          </div><p class="usage-request">
            {{ t('rewards.request') }} · {{ row.request_id }}
          </p><dl class="usage-amounts">
            <div>
              <dt>
                {{ t('rewards.original') }}
              </dt><dd>
                ${{ money(row.original_cost) }}
              </dd>
            </div><span aria-hidden="true">
              −
            </span><div>
              <dt>
                {{ t('rewards.discount') }}
              </dt><dd class="discount-amount">
                ${{ money(row.discount) }}
              </dd>
            </div><span aria-hidden="true">
              =
            </span><div>
              <dt>
                {{ t('rewards.paid') }}
              </dt><dd>
                ${{ money(row.paid_cost) }}
              </dd>
            </div>
          </dl><div class="usage-tokens">
            <span>
              Token
            </span><div class="rw-progress">
              <span :style="{width:`${row.tokens>0?Math.min(100,row.covered_tokens/row.tokens*100):0}%`}" />
            </div><span>
              {{ row.covered_tokens.toLocaleString() }} / {{ row.tokens.toLocaleString() }}
            </span>
          </div>
        </article>
      </section>
      <ConfirmDialog :show="!!pendingCard"
                     :title="t('rewards.activate')"
                     :message="`${pendingCard?.template.name || ''} — ${t('rewards.activateConfirm')}`"
                     @cancel="pendingCard=undefined"
                     @confirm="confirmActivate">
        <section v-if="pendingCard" class="card-activation-preview">
          <p>{{ t('rewards.activationPreview') }}</p><h3>{{ pendingCard.template.name }}</h3>
          <RewardTerms :template="pendingCard.template" :remaining-tokens="pendingCard.remaining_tokens" /><p>{{ t('rewards.typeNote') }}</p>
        </section>
      </ConfirmDialog>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { templateModels } from '@/components/rewards/templateValidation'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import RewardsNav from '@/components/rewards/RewardsNav.vue'
import RewardIcon from '@/components/rewards/RewardIcon.vue'
import RewardTerms from '@/components/rewards/RewardTerms.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { rewardsAPI,rewardError,type RewardCard,type RewardUsage } from '@/api/rewards'
const { t } = useI18n()
const route = useRoute()
const tab = computed(() => route.query.tab === 'records' ? 'records' : 'bag')
const cards = ref<RewardCard[]>([])
const records = ref<RewardUsage[]>([])
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const pendingCard = ref<RewardCard>()
const filters = ['all', 'active', 'unused', 'history'] as const
type Filter = typeof filters[number]
const filter = ref<Filter>('all')
const matchesFilter = (card: RewardCard, state: Filter) => state === 'all' ||
  (state === 'history' ? !['unused', 'active'].includes(card.status) : card.status === state)
const filterCount = (state: Filter) => cards.value.filter(card => matchesFilter(card, state)).length
const rank = (card: RewardCard) => card.status === 'active' ? 0 : card.status === 'unused' ? 1 : 2
const filteredCards = computed(() => cards.value.filter(card => matchesFilter(card, filter.value))
  .sort((left, right) => rank(left) - rank(right) || right.id - left.id))
const activeTokens = computed(() => cards.value
  .filter(card => card.status === 'active' && card.template.kind === 'model_tokens')
  .reduce((total, card) => total + card.remaining_tokens, 0))
const cardIcon = (card: RewardCard) => card.template.kind === 'model_tokens' ? 'crystal' : card.template.kind === 'group_rate' ? 'spark' : 'sun'
const tokenPercent = (card: RewardCard) => card.template.tokens > 0 ? Math.max(0, Math.min(100, card.remaining_tokens / card.template.tokens * 100)) : 0
const date = (value?: string) => value ? new Date(value).toLocaleString() : '—'
const money = (value: number) => Number(value).toFixed(8)
let sequence = 0

async function load() {
  const request = ++sequence
  const current = tab.value
  loading.value = true
  error.value = ''
  try {
    if (current === 'records') {
      const rows = await rewardsAPI.records()
      if (request === sequence) records.value = rows
    } else {
      const rows = await rewardsAPI.cards()
      if (request === sequence) cards.value = rows
    }
  } catch (reason) {
    if (request === sequence) error.value = rewardError(reason)
  } finally {
    if (request === sequence) loading.value = false
  }
}

async function confirmActivate() {
  const card = pendingCard.value
  if (!card || busy.value || loading.value || error.value) return
  pendingCard.value = undefined
  busy.value = true
  notice.value = ''
  try {
    await rewardsAPI.activate(card.id)
    if (tab.value !== 'bag') return
    notice.value = t('rewards.activatedCard', { name: card.template.name })
    filter.value = 'active'
    await load()
  } catch (reason) {
    if (tab.value === 'bag') error.value = rewardError(reason)
  } finally {
    busy.value = false
  }
}

watch(tab, () => {
  ++sequence
  pendingCard.value = undefined
  loading.value = false
  notice.value = ''
  error.value = ''
  void load()
}, { immediate: true })
</script>

<style scoped>
.bag-heading, .bag-options, .bag-actions, .token-balance { display: flex; flex-wrap: wrap; align-items: center; gap: 1rem; }
.bag-heading, .bag-options { justify-content: space-between; margin-bottom: 1.125rem; }
.bag-heading h2 { font-size: 1.375rem; font-weight: 650; margin-bottom: .25rem; }
.bag-actions { gap: 1.25rem; }
.bag-actions .rw-link { font-size: .875rem; }
.bag-options .cards-filter { margin: 0; }
.token-balance { gap: .5rem; font-size: .8125rem; color: var(--muted); }
.token-balance svg { width: 1.125rem; height: 1.125rem; color: var(--link); }
.token-balance strong { font-size: 1.125rem; color: var(--ink); }
.rw-alert { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; }
.reward-ticket { min-width: 0; overflow-wrap: anywhere; }
@media (max-width: 540px) {
  .bag-options .cards-filter { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); width: 100%; }
  .cards-filter button { justify-content: space-between; }
  .bag-heading { gap: .25rem; }
}
</style>
