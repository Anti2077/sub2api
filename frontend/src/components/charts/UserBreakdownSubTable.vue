<template>
  <div class="breakdown">
    <div v-if="loading" role="status" :aria-label="t('common.loading')"><LoadingSpinner /></div>
    <div v-else-if="!items.length" role="status">{{ t('admin.dashboard.noDataAvailable') }}</div>
    <table v-else :aria-label="t('admin.dashboard.chartUsers')">
      <thead>
        <tr>
          <th scope="col">{{ t('admin.dashboard.spendingRankingUser') }}</th>
          <th scope="col">{{ t('admin.dashboard.requests') }}</th>
          <th scope="col">{{ t('admin.dashboard.tokens') }}</th>
          <th scope="col">{{ t('admin.dashboard.actual') }}</th>
          <th v-if="showAccountCost" scope="col">{{ t('admin.dashboard.accountCost') }}</th>
          <th scope="col">{{ t('admin.dashboard.standard') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="user in items" :key="user.user_id">
          <th scope="row" :title="user.email">{{ user.email || t('admin.redeem.userPrefix', { id: user.user_id }) }}</th>
          <td>{{ user.requests.toLocaleString() }}</td>
          <td>{{ tokens(user.total_tokens) }}</td>
          <td class="actual">{{ money(user.actual_cost) }}</td>
          <td v-if="showAccountCost" class="cost">{{ money(user.account_cost) }}</td>
          <td>{{ money(user.cost) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { UserBreakdownItem } from '@/types'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { money, tokens } from './usageChart'

const { t } = useI18n()
withDefaults(defineProps<{ items: UserBreakdownItem[]; loading?: boolean; showAccountCost?: boolean }>(), {
  showAccountCost: true
})
</script>

<style scoped>
.breakdown { background: color-mix(in srgb, var(--well) 65%, var(--panel)); padding: .6rem; color: var(--muted); font-size: .74rem; text-align: center; border-radius: 0 0 .75rem .75rem; }
table { text-align: end; width: 100%; }
th, td { padding: .3rem .25rem; font-weight: 450; }
th:first-child { text-align: start; overflow-wrap: anywhere; }
th[scope=row] { color: var(--ink); font-weight: 550; }
.actual { color: var(--link); font-weight: 600; }
.cost { color: var(--solar-ink); }
@container (max-width: 480px) {
  table, tbody, thead { display: block; }
  tr { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); text-align: start; }
  th, td { overflow-wrap: anywhere; font-size: .68rem; padding-inline: .1rem; }
  th:first-child { grid-column: 1 / -1; }
  tbody tr { border-top: 1px solid var(--line); }
}
</style>
