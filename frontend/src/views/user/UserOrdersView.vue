<template>
  <AppLayout>
    <div class="tide-enter mx-auto max-w-7xl space-y-4">
      <!-- Filters -->
      <div class="card p-4">
        <div class="flex flex-wrap items-center gap-3">
          <label class="tide-kicker" for="orders-status">{{ t('payment.orders.status') }}</label>
          <Select id="orders-status" v-model="currentFilter" :aria-label="t('payment.orders.status')" :options="statusFilters" class="w-44" @change="handlePageChange(1)" />
          <div class="flex flex-1 items-center justify-end gap-2">
            <button @click="fetchOrders" :disabled="loading" class="btn btn-secondary" :title="t('common.refresh')" :aria-label="t('common.refresh')">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button class="btn btn-primary" @click="router.push('/purchase')">{{ t('payment.result.backToRecharge') }}</button>
          </div>
        </div>
      </div>

      <!-- Table -->
      <div v-if="loadFailed" role="alert" class="card flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
        {{ t(orders.length ? 'checkoutUX.keeping' : 'checkoutUX.failed') }}
        <button class="btn btn-secondary" @click="fetchOrders">{{ t('common.tryAgain') }}</button>
      </div>
      <OrderTable v-if="!loadFailed || orders.length" :orders="orders" :loading="loading">
        <template #actions="{ row }">
          <div class="flex items-center gap-2">
            <button v-if="row.status === 'PENDING'" :disabled="actionLoading || loadFailed" @click="cancelTarget = row" class="btn btn-secondary min-h-10 text-sm">
              <Icon name="x" size="sm" />
              <span>{{ t('payment.orders.cancel') }}</span>
            </button>
            <button v-if="canRequestRefund(row)" :disabled="actionLoading || loadFailed" @click="openRefundDialog(row)" class="btn btn-secondary min-h-10 text-sm">
              <Icon name="dollar" size="sm" />
              <span>{{ t('payment.orders.requestRefund') }}</span>
            </button>
          </div>
        </template>
      </OrderTable>

      <!-- Pagination -->
      <Pagination
        v-if="pagination.total > 0"
        :page="pagination.page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        @update:page="handlePageChange"
        @update:pageSize="handlePageSizeChange"
      />
    </div>

    <!-- Cancel Confirm Dialog -->
    <BaseDialog :show="!!cancelTarget" :title="t('payment.orders.cancel')" width="narrow" @close="!actionLoading && (cancelTarget = null)">
      <div v-if="cancelTarget" class="tide-number mb-4 grid gap-1 rounded-xl bg-[var(--well)] p-4">
        <strong>#{{ cancelTarget.id }} · {{ formatPaymentAmount(cancelTarget.pay_amount, cancelTarget.currency) }} {{ normalizePaymentCurrency(cancelTarget.currency) }}</strong>
        <span class="break-all font-mono text-sm">{{ cancelTarget.out_trade_no }}</span>
      </div>
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.confirmCancel') }}</p>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" :disabled="actionLoading" @click="cancelTarget = null">{{ t('checkoutUX.keep') }}</button>
          <button class="btn btn-danger" :disabled="actionLoading" @click="confirmCancel">{{ actionLoading ? t('common.processing') : t('payment.orders.cancel') }}</button>
        </div>
      </template>
    </BaseDialog>

    <!-- Refund Dialog -->
    <BaseDialog :show="!!refundTarget" :title="t('payment.orders.requestRefund')" @close="!actionLoading && (refundTarget = null)">
      <div v-if="refundTarget" class="space-y-4">
        <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-800">
          <div class="flex justify-between text-sm">
            <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</span>
            <span class="font-mono text-gray-900 dark:text-white">#{{ refundTarget.id }}</span>
          </div>
          <div class="mt-2 flex justify-between text-sm">
            <span class="text-gray-500 dark:text-gray-400">{{ t('checkoutUX.credit') }}</span>
            <span class="text-gray-900 dark:text-white">${{ refundTarget.amount.toFixed(2) }}</span>
          </div>
        </div>
        <div>
          <p class="mb-4 text-sm text-[var(--muted)]">{{ t('checkoutUX.refund') }}</p>
          <label class="input-label" for="refund-reason">{{ t('payment.refundReason') }}</label>
          <textarea id="refund-reason" v-model="refundReason" :disabled="actionLoading" rows="3" class="input mt-1 w-full" :placeholder="t('payment.refundReasonPlaceholder')" />
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" :disabled="actionLoading" @click="refundTarget = null">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" :disabled="actionLoading || !refundReason.trim()" @click="confirmRefund">{{ actionLoading ? t('common.processing') : t('payment.orders.requestRefund') }}</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { PaymentOrder } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()

const loading = ref(false)
const actionLoading = ref(false)
const orders = ref<PaymentOrder[]>([])
const refundEligibleProviders = ref<Set<string>>(new Set())
const currentFilter = ref('')
const cancelTarget = ref<PaymentOrder | null>(null)
const loadFailed = ref(false)
let requestVersion = 0
let displayedQuery = ''
const refundTarget = ref<PaymentOrder | null>(null)
const refundReason = ref('')
const pagination = reactive({ page: 1, page_size: 20, total: 0 })

const statusFilters = computed(() => [
  { value: '', label: t('common.all') },
  ...['PENDING', 'PAID', 'RECHARGING', 'COMPLETED', 'EXPIRED', 'CANCELLED', 'FAILED',
    'REFUND_REQUESTED', 'REFUNDING', 'REFUND_PENDING', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REFUND_FAILED']
    .map(value => ({ value, label: t(`payment.status.${value.toLowerCase()}`) })),
])

async function fetchOrders(): Promise<void> {
  const version = ++requestVersion
  const query = `${pagination.page}:${pagination.page_size}:${currentFilter.value}`
  if (query !== displayedQuery) {
    orders.value = []
    pagination.total = 0
  }
  loadFailed.value = false
  loading.value = true
  try {
    const res = await paymentAPI.getMyOrders({
      page: pagination.page,
      page_size: pagination.page_size,
      status: currentFilter.value || undefined,
    })
    if (version !== requestVersion) return
    if (!res.data.items?.length && pagination.page > 1 && res.data.total < (pagination.page - 1) * pagination.page_size + 1) {
      pagination.page = Math.max(1, Math.ceil(res.data.total / pagination.page_size))
      return fetchOrders()
    }
    displayedQuery = query
    orders.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch {
    if (version === requestVersion) loadFailed.value = true
  } finally {
    if (version === requestVersion) loading.value = false
  }
}

function handlePageChange(page: number) { pagination.page = page; fetchOrders() }
function handlePageSizeChange(size: number) { pagination.page_size = size; pagination.page = 1; fetchOrders() }

async function confirmCancel() {
  if (!cancelTarget.value || actionLoading.value) return
  actionLoading.value = true
  try {
    const response = await paymentAPI.cancelOrder(cancelTarget.value.id)
    if (response.data.message === 'already_paid') appStore.showInfo(t('checkoutUX.paid'))
    else appStore.showSuccess(t('checkoutUX.cancelled'))
    cancelTarget.value = null
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

function openRefundDialog(order: PaymentOrder) { refundTarget.value = order; refundReason.value = '' }

async function confirmRefund() {
  if (!refundTarget.value || !refundReason.value.trim() || actionLoading.value) return
  actionLoading.value = true
  try {
    await paymentAPI.requestRefund(refundTarget.value.id, { reason: refundReason.value.trim() })
    appStore.showSuccess(t('checkoutUX.requested'))
    refundTarget.value = null
    refundReason.value = ''
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

function canRequestRefund(order: PaymentOrder): boolean {
  if (order.order_type !== 'balance' || order.status !== 'COMPLETED') return false
  if (!order.provider_instance_id) return false
  return refundEligibleProviders.value.has(order.provider_instance_id)
}

async function loadRefundEligibility() {
  try {
    const res = await paymentAPI.getRefundEligibleProviders()
    refundEligibleProviders.value = new Set(res.data.provider_instance_ids || [])
  } catch { /* ignore — default to hiding refund button */ }
}

onMounted(() => { fetchOrders(); loadRefundEligibility() })
</script>
