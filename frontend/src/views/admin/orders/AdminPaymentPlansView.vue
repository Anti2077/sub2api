<template>
  <AppLayout>
    <AdminListLayout :title="t('nav.paymentPlans')" :total="filteredPlans.length" :loading="plansLoading"
      :fields="[search.trim(), sale]" :failed="failed" :busy="saving" @retry="loadPlans" @reset="search = ''; sale = ''">
      <template #tools>
        <button type="button" class="btn btn-secondary" :disabled="plansLoading || saving" @click="loadPlans">
          <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': plansLoading }" />{{ t('common.refresh') }}
        </button>
        <button class="btn btn-primary" :disabled="saving" @click="openPlanEdit(null)">{{ t('payment.admin.createPlan') }}</button>
      </template>
      <template #filters>
        <input v-model="search" type="search" class="input sm:max-w-xs" :aria-label="t('payment.admin.planName')" :placeholder="t('payment.admin.planName')" />
        <select v-model="sale" class="input sm:max-w-48" :aria-label="t('payment.admin.forSale')">
          <option value="">{{ t('rewards.all') }}</option>
          <option value="on">{{ t('admin.workbench.onSale') }}</option>
          <option value="off">{{ t('admin.workbench.offSale') }}</option>
        </select>
      </template>
      <template #table>
      <DataTable :columns="planColumns" :data="filteredPlans" :loading="plansLoading">
        <template #cell-name="{ value, row }">
          <span class="text-sm font-medium" :class="getPlanNameClass(row.group_id)">{{ value }}</span>
        </template>
        <template #cell-group_id="{ value }">
          <span v-if="isGroupMissing(value)" class="text-sm">
            <span class="text-gray-400">#{{ value }}</span>
            <span class="ml-1 badge badge-danger">{{ t('payment.admin.groupMissing') }}</span>
          </span>
          <GroupBadge
            v-else-if="getGroup(value)"
            :name="getGroup(value)!.name"
            :platform="getGroup(value)!.platform"
            :rate-multiplier="getGroup(value)!.rate_multiplier"
          />
          <span v-else class="text-sm text-gray-400">-</span>
        </template>
        <template #cell-price="{ value, row }">
          <div class="text-sm">
            <span class="font-medium text-gray-900 dark:text-white">{{ planCurrencySymbol(row.currency) }}{{ (value ?? 0).toFixed(2) }}</span>
            <span v-if="row.currency" class="ml-1 text-xs text-gray-400">{{ row.currency }}</span>
            <span v-if="row.original_price" class="ml-1 text-xs text-gray-400 line-through">{{ planCurrencySymbol(row.currency) }}{{ row.original_price.toFixed(2) }}</span>
          </div>
        </template>
        <template #cell-validity_days="{ value, row }">
          <span class="text-sm">{{ value }} {{ t('payment.admin.' + (row.validity_unit || 'days')) }}</span>
        </template>
        <template #cell-for_sale="{ value }">
          <span class="badge" :class="value ? 'badge-success' : 'badge-gray'">{{ t(value ? 'admin.workbench.onSale' : 'admin.workbench.offSale') }}</span>
        </template>
        <template #cell-actions="{ row }">
          <div class="flex items-center gap-2">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="saving || plansLoading || failed" @click="openPlanEdit(row)">{{ t('common.edit') }}</button>
            <RowActions :label="`#${row.id} · ${row.name}`">
              <button type="button" class="btn" :disabled="saving || plansLoading || failed" @click="prepare(row, 'sale')">{{ t(row.for_sale ? 'admin.workbench.unlistPlan' : 'admin.workbench.listPlan') }}</button>
              <button type="button" class="btn text-red-600 dark:text-red-300" :disabled="saving || plansLoading || failed" @click="prepare(row, 'delete')"><Icon name="trash" size="sm" />{{ t('common.delete') }}</button>
            </RowActions>
          </div>
        </template>
      </DataTable>
      </template>
    </AdminListLayout>

    <!-- Plan Edit Dialog -->
    <PlanEditDialog :show="showPlanDialog" :plan="editingPlan" :groups="groups" :payment-config="paymentConfig" @close="showPlanDialog = false" @saved="loadPlans" />

    <ConfirmDialog :show="!!pending" :title="actionTitle" :message="actionHint" :confirm-text="actionTitle"
      :busy="saving" :danger="pending?.action === 'delete' || !!pending?.plan.for_sale" @confirm="applyAction" @cancel="pending = null">
      <p v-if="pending" class="break-words rounded-lg bg-[var(--well)] p-3 font-semibold tide-number">
        #{{ pending.plan.id }} · {{ pending.plan.name }} · {{ pending.plan.price.toFixed(2) }} {{ pending.plan.currency || 'USD' }}
      </p>
      <p v-if="actionError" role="alert" class="text-red-600 dark:text-red-300">{{ actionError }}</p>
    </ConfirmDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI } from '@/api/admin/payment'
import type { AdminPaymentConfig } from '@/api/admin/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import adminAPI from '@/api/admin'
import type { SubscriptionPlan } from '@/types/payment'
import type { AdminGroup } from '@/types'
import type { Column } from '@/components/common/types'
import AdminListLayout from '@/components/admin/AdminListLayout.vue'
import RowActions from '@/components/admin/RowActions.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import PlanEditDialog from './PlanEditDialog.vue'
import { currencySymbol } from '@/components/payment/currency'
import { platformTextClass } from '@/utils/platformColors'

const { t } = useI18n()
const appStore = useAppStore()

function planCurrencySymbol(currency?: string): string {
  return currencySymbol(currency || 'USD')
}

// ==================== Groups ====================

const groups = ref<AdminGroup[]>([])
const paymentConfig = ref<AdminPaymentConfig | null>(null)

async function loadGroups() {
  try {
    groups.value = await adminAPI.groups.getAll()
  } catch { /* ignore */ }
}

async function loadPaymentConfig() {
  try {
    const res = await adminPaymentAPI.getConfig()
    paymentConfig.value = res.data
  } catch { /* preview only */ }
}

function getGroup(id: number): AdminGroup | undefined {
  return groups.value.find(g => g.id === id)
}

function isGroupMissing(id: number): boolean {
  return id > 0 && !groups.value.find(g => g.id === id)
}

function getPlanNameClass(groupId: number): string {
  const group = getGroup(groupId)
  return group ? platformTextClass(group.platform) : 'text-gray-900 dark:text-white'
}


// ==================== Plans ====================

const plansLoading = ref(false)
const plans = ref<SubscriptionPlan[]>([])
const showPlanDialog = ref(false)
const search = ref('')
const sale = ref('')
const failed = ref(false)
const saving = ref(false)
const actionError = ref('')
const filteredPlans = computed(() => plans.value.filter(plan =>
  (!sale.value || plan.for_sale === (sale.value === 'on')) &&
  plan.name.toLowerCase().includes(search.value.trim().toLowerCase())
))
const editingPlan = ref<SubscriptionPlan | null>(null)
type PlanAction = 'delete' | 'sale'
const pending = ref<{ plan: SubscriptionPlan; action: PlanAction } | null>(null)
const actionTitle = computed(() => pending.value?.action === 'delete' ? t('payment.admin.deletePlan')
  : t(pending.value?.plan.for_sale ? 'admin.workbench.unlistPlan' : 'admin.workbench.listPlan'))
const actionHint = computed(() => pending.value?.action === 'delete' ? t('payment.admin.deletePlanConfirm')
  : t(pending.value?.plan.for_sale ? 'admin.workbench.unlistingHint' : 'admin.workbench.listingHint'))

const planColumns = computed((): Column[] => [
  { key: 'id', label: 'ID' },
  { key: 'name', label: t('payment.admin.planName') },
  { key: 'group_id', label: t('payment.admin.group') },
  { key: 'price', label: t('payment.admin.price') },
  { key: 'validity_days', label: t('payment.admin.validity') },
  { key: 'for_sale', label: t('payment.admin.forSale') },
  { key: 'sort_order', label: t('payment.admin.sortOrder') },
  { key: 'actions', label: t('common.actions') },
])

async function loadPlans() {
  if (plansLoading.value) return
  plansLoading.value = true
  failed.value = false
  try {
    const res = await adminPaymentAPI.getPlans()
    // Backend returns features as newline-separated string; parse to array
    plans.value = (res.data || []).map((p: Omit<SubscriptionPlan, 'features'> & { features: string | string[] }) => ({
      ...p,
      features: typeof p.features === 'string'
        ? p.features.split('\n').map((f: string) => f.trim()).filter(Boolean)
        : (p.features || []),
    }))
  }
  catch (err: unknown) { failed.value = true; appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))) }
  finally { plansLoading.value = false }
}

function openPlanEdit(plan: SubscriptionPlan | null) {
  editingPlan.value = plan
  showPlanDialog.value = true
}


function prepare(plan: SubscriptionPlan, action: PlanAction) {
  if (saving.value || failed.value || plansLoading.value) return
  pending.value = { plan: { ...plan }, action }
  actionError.value = ''
}

async function applyAction() {
  if (!pending.value || saving.value) return
  const { plan, action } = pending.value
  saving.value = true
  actionError.value = ''
  try {
    if (action === 'delete') await adminPaymentAPI.deletePlan(plan.id)
    else await adminPaymentAPI.updatePlan(plan.id, { for_sale: !plan.for_sale })
    pending.value = null
    appStore.showSuccess(t(action === 'delete' ? 'common.deleted' : 'rewards.success'))
    await loadPlans()
  } catch (error) {
    actionError.value = extractI18nErrorMessage(error, t, 'payment.errors', t('common.error'))
  } finally {
    saving.value = false
  }
}

// ==================== Lifecycle ====================

onMounted(() => {
  loadGroups()
  loadPaymentConfig()
  loadPlans()
})
</script>
