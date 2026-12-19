<template>
  <AppLayout>
    <AdminListLayout :title="t('nav.orderManagement')" :total="orderPagination.total" :loading="ordersLoading || pendingSearch"
      :failed="listFailed" :fields="[orderSearch, ...Object.values(orderFilters)]" @reset="resetFilters" @retry="loadOrders">
      <template #tools>
        <button v-for="status in quickStatuses" :key="status" type="button" class="btn btn-sm"
          :aria-pressed="status === orderFilters.status" :class="status === orderFilters.status ? 'btn-primary' : 'btn-secondary'"
          @click="quickFilter(status)">{{ t(`payment.status.${status.toLowerCase()}`) }}</button>
        <button @click="loadOrders" :disabled="ordersLoading" class="btn btn-secondary" :aria-label="t('common.refresh')">
          <Icon name="refresh" size="md" :class="ordersLoading ? 'motion-safe:animate-spin' : ''" />
        </button>
      </template>
      <template #filters>
        <div class="admin-fields">
          <input v-model="orderSearch" type="search" :aria-label="t('payment.admin.searchOrders')" :placeholder="t('payment.admin.searchOrders')" class="input" @input="debounceLoadOrders" @keydown.enter="applyFilters" />
          <Select v-model="orderFilters.status" :aria-label="t('payment.orders.status')" :options="statusFilterOptions" @change="applyFilters" />
          <Select v-model="orderFilters.payment_type" :aria-label="t('payment.orders.paymentMethod')" :options="paymentTypeFilterOptions" @change="applyFilters" />
          <Select v-model="orderFilters.order_type" :aria-label="t('payment.admin.allOrderTypes')" :options="orderTypeFilterOptions" @change="applyFilters" />
        </div>
      </template>
      <template #table>
      <div class="contents" :inert="ordersLoading || pendingSearch || listFailed || actionBusy">
      <OrderTable :orders="orders" :loading="ordersLoading" show-user>
        <template #actions="{ row }">
          <div class="flex items-center gap-1">
            <button @click="showOrderDetail(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-600">
              <Icon name="eye" size="sm" />
              {{ t('common.view') }}
            </button>
            <button v-if="row.status === 'PENDING'" @click="requestAction(row)" class="btn btn-secondary btn-sm gap-1">
              <Icon name="x" size="sm" />
              {{ t('payment.orders.cancel') }}
            </button>
            <button v-if="row.status === 'FAILED'" @click="requestAction(row)" class="btn btn-secondary btn-sm gap-1">
              <Icon name="refresh" size="sm" />
              {{ t('admin.workbench.retryCredit') }}
            </button>
            <template v-if="row.status === 'REFUND_REQUESTED'">
              <span v-if="row.refund_amount" class="rounded-full bg-purple-100 px-1.5 py-0.5 text-xs font-medium text-purple-700 dark:bg-purple-900/30 dark:text-purple-300">{{ creditedAmountSymbol }}{{ row.refund_amount.toFixed(2) }}</span>
              <button @click="openRefundDialog(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-purple-600 hover:bg-purple-50 dark:text-purple-400 dark:hover:bg-purple-900/20">
                <Icon name="check" size="sm" />
                {{ t('payment.admin.approveRefund') }}
              </button>
            </template>
            <button v-else-if="row.status === 'REFUND_FAILED'" @click="openRefundDialog(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-purple-600 hover:bg-purple-50 dark:text-purple-400 dark:hover:bg-purple-900/20">
              <Icon name="refresh" size="sm" />
              {{ t('payment.admin.retryRefund') }}
            </button>
            <button v-else-if="row.status === 'REFUND_PENDING'" :disabled="refundQueryingIds.has(row.id)" @click="handleQueryRefund(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-orange-600 hover:bg-orange-50 disabled:opacity-60 dark:text-orange-400 dark:hover:bg-orange-900/20">
              <Icon name="refresh" size="sm" :class="refundQueryingIds.has(row.id) ? 'animate-spin' : ''" />
              {{ t('payment.admin.queryRefundStatus') }}
            </button>
            <button v-else-if="row.status === 'COMPLETED' || row.status === 'PARTIALLY_REFUNDED'" @click="openRefundDialog(row)" class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20">
              <Icon name="dollar" size="sm" />
              {{ t('payment.admin.refund') }}
            </button>
          </div>
        </template>
      </OrderTable>
      </div>
      </template>
      <template #pagination>
      <Pagination v-if="orderPagination.total > 0" :page="orderPagination.page" :total="orderPagination.total" :page-size="orderPagination.page_size" @update:page="handleOrderPageChange" @update:pageSize="handleOrderPageSizeChange" />
      </template>
    </AdminListLayout>
    <ConfirmDialog :show="!!actionTarget" :title="actionLabel" :busy="actionBusy" :danger="true" :confirm-text="actionLabel"
      :message="t('admin.workbench.orderCheck', { id: actionTarget?.id, action: actionLabel })" @cancel="actionTarget = null" @confirm="confirmAction">
      <div v-if="actionTarget" class="space-y-2 rounded-xl bg-[var(--well)] p-3 text-sm">
        <div class="flex flex-wrap justify-between gap-2"><code class="break-all">{{ actionTarget.out_trade_no }}</code><OrderStatusBadge :status="actionTarget.status" /></div>
        <p>{{ t('payment.orders.payAmount') }} · <strong>{{ paymentAmount(actionTarget) }}</strong></p>
        <p>{{ t(actionTarget.order_type === 'subscription' ? 'checkoutUX.plan' : 'checkoutUX.credit') }} · ${{ actionTarget.amount.toFixed(2) }}</p>
      </div>
    </ConfirmDialog>

    <!-- Order Detail Dialog -->
    <BaseDialog :show="showDetailDialog" :title="t('payment.admin.orderDetail')" width="wide" @close="showDetailDialog = false">
      <div v-if="selectedOrder" class="space-y-4">
        <p v-if="detailLoading" role="status">{{ t('common.loading') }}</p>
        <div v-else-if="detailFailed" role="alert" class="flex flex-wrap items-center justify-between gap-2 text-sm">
          {{ t('admin.workbench.detailFailed') }}<button class="btn btn-secondary btn-sm" @click="showOrderDetail(selectedOrder)">{{ t('common.tryAgain') }}</button>
        </div>
        <div class="grid gap-4 break-words sm:grid-cols-2">
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</p><p class="font-mono text-sm font-medium text-gray-900 dark:text-white">#{{ selectedOrder.id }}</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderNo') }}</p><p class="text-sm font-medium text-gray-900 dark:text-white">{{ selectedOrder.out_trade_no }}</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.status') }}</p><OrderStatusBadge :status="selectedOrder.status" /></div>
          <div><p class="text-xs text-[var(--muted)]">{{ t(selectedOrder.order_type === 'subscription' ? 'checkoutUX.plan' : 'checkoutUX.credit') }}</p><p class="font-semibold">{{ creditedAmountSymbol }}{{ selectedOrder.amount.toFixed(2) }}</p></div>
          <div><p class="text-xs text-[var(--muted)]">{{ t('payment.orders.payAmount') }}</p><p class="font-semibold text-[var(--link)]">{{ paymentAmount(selectedOrder) }}</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.paymentMethod') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ t('payment.methods.' + selectedOrder.payment_type, selectedOrder.payment_type) }}</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.feeRate') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ selectedOrder.fee_rate }}%</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.createdAt') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ formatDateTime(selectedOrder.created_at) }}</p></div>
          <div><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.expiresAt') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ formatDateTime(selectedOrder.expires_at) }}</p></div>
          <div v-if="selectedOrder.paid_at"><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.paidAt') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ formatDateTime(selectedOrder.paid_at) }}</p></div>
          <div v-if="selectedOrder.refund_amount"><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.refundAmount') }}</p><p class="text-sm font-medium text-red-600 dark:text-red-400">{{ creditedAmountSymbol }}{{ selectedOrder.refund_amount.toFixed(2) }}</p></div>
          <div v-if="selectedOrder.refund_reason" class="sm:col-span-2"><p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.refundReason') }}</p><p class="text-sm text-gray-700 dark:text-gray-300">{{ selectedOrder.refund_reason }}</p></div>
          <!-- Refund request info -->
          <div v-if="selectedOrder.refund_requested_at" class="sm:col-span-2 border-t border-gray-200 pt-3 dark:border-dark-600">
            <p class="mb-2 text-xs font-medium text-purple-600 dark:text-purple-400">{{ t('payment.admin.refundRequestInfo') }}</p>
            <div class="grid grid-cols-2 gap-4">
              <div>
                <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.refundRequestedAt') }}</p>
                <p class="text-sm text-gray-700 dark:text-gray-300">{{ formatDateTime(selectedOrder.refund_requested_at) }}</p>
              </div>
              <div>
                <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.refundRequestedBy') }}</p>
                <p class="text-sm text-gray-700 dark:text-gray-300">#{{ selectedOrder.refund_requested_by }}</p>
              </div>
              <div class="col-span-2">
                <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.admin.refundRequestReason') }}</p>
                <p class="text-sm text-gray-700 dark:text-gray-300">{{ selectedOrder.refund_request_reason }}</p>
              </div>
            </div>
          </div>
        </div>
        <!-- Audit Logs -->
        <div v-if="orderAuditLogs.length > 0" class="border-t border-gray-200 pt-4 dark:border-dark-600">
          <p class="mb-2 text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('payment.admin.auditLogs') }}</p>
          <div class="max-h-48 space-y-2 overflow-y-auto">
            <div v-for="log in orderAuditLogs" :key="log.id" class="rounded-lg border border-gray-100 bg-gray-50 p-2.5 dark:border-dark-600 dark:bg-dark-800">
              <div class="flex items-center justify-between">
                <span class="text-xs font-medium text-gray-700 dark:text-gray-300">{{ log.action }}</span>
                <span class="text-xs text-gray-400">{{ formatDateTime(log.created_at) }}</span>
              </div>
              <div v-if="log.detail" class="mt-1 break-all text-xs text-gray-500 dark:text-gray-400">{{ log.detail }}</div>
              <div v-if="log.operator" class="mt-1 text-xs text-gray-400">{{ t('payment.admin.operator') }}: {{ log.operator }}</div>
            </div>
          </div>
        </div>
      </div>
    </BaseDialog>

    <AdminRefundDialog :show="showRefundDialog" :order="selectedOrder" :submitting="refundSubmitting" :require-force="refundRequireForce" :warning="refundWarning" @confirm="handleRefund" @cancel="closeRefundDialog" />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount } from 'vue'
import AdminListLayout from '@/components/admin/AdminListLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI } from '@/api/admin/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatOrderDateTime } from '@/components/payment/orderUtils'
import type { PaymentOrder } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import AdminRefundDialog from '@/components/admin/payment/AdminRefundDialog.vue'
import OrderStatusBadge from '@/components/payment/OrderStatusBadge.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import { currencySymbol, formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'

interface AuditLog {
  id: number
  action: string
  detail: string | null
  operator: string | null
  created_at: string
}

const { t } = useI18n()
const appStore = useAppStore()

const ordersLoading = ref(false)
const orders = ref<PaymentOrder[]>([])
const orderSearch = ref('')
const orderFilters = reactive({ status: '', payment_type: '', order_type: '' })
const orderPagination = reactive({ page: 1, page_size: 20, total: 0 })
const selectedOrder = ref<PaymentOrder | null>(null)
const showDetailDialog = ref(false)
const showRefundDialog = ref(false)
const refundSubmitting = ref(false)
const refundRequireForce = ref(false)
const refundWarning = ref('')
const refundQueryingIds = ref(new Set<number>())
const orderAuditLogs = ref<AuditLog[]>([])
const creditedAmountSymbol = currencySymbol('USD')

function paymentAmount(order: PaymentOrder): string {
  return `${formatPaymentAmount(order.pay_amount, order.currency)} ${normalizePaymentCurrency(order.currency)}`
}

const quickStatuses = ['PENDING', 'FAILED', 'REFUND_REQUESTED']
const listFailed = ref(false)
const pendingSearch = ref(false)
const actionBusy = ref(false)
const actionTarget = ref<PaymentOrder | null>(null)
const actionLabel = computed(() => t(actionTarget.value?.status === 'FAILED' ? 'admin.workbench.retryCredit' : 'payment.orders.cancel'))
const detailFailed = ref(false)
const detailLoading = ref(false)
let detailVersion = 0
let listVersion = 0
let debounceTimer: ReturnType<typeof setTimeout> | null = null
function applyFilters() {
  orderPagination.page = 1
  void loadOrders()
}
function quickFilter(status: string) {
  orderFilters.status = orderFilters.status === status ? '' : status
  applyFilters()
}
function resetFilters() {
  orderSearch.value = ''
  Object.assign(orderFilters, { status: '', payment_type: '', order_type: '' })
  applyFilters()
}
function debounceLoadOrders() {
  if (debounceTimer) clearTimeout(debounceTimer)
  listVersion++
  pendingSearch.value = true
  orderPagination.page = 1
  debounceTimer = setTimeout(applyFilters, 300)
}

async function loadOrders() {
  if (debounceTimer) clearTimeout(debounceTimer)
  const version = ++listVersion
  pendingSearch.value = false
  ordersLoading.value = true
  try {
    const res = await adminPaymentAPI.getOrders({
      page: orderPagination.page, page_size: orderPagination.page_size,
      keyword: orderSearch.value.trim() || undefined, status: orderFilters.status || undefined,
      payment_type: orderFilters.payment_type || undefined, order_type: orderFilters.order_type || undefined,
    })
    if (version !== listVersion) return
    listFailed.value = false
    orders.value = res.data.items || []
    orderPagination.total = res.data.total || 0
  } catch (err: unknown) {
    if (version !== listVersion) return
    listFailed.value = true
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally { if (version === listVersion) ordersLoading.value = false }
}

function handleOrderPageChange(page: number) { orderPagination.page = page; loadOrders() }
function handleOrderPageSizeChange(size: number) { orderPagination.page_size = size; orderPagination.page = 1; loadOrders() }

const statusFilterOptions = computed(() => [
  { value: '', label: t('payment.admin.allStatuses') },
  { value: 'PENDING', label: t('payment.status.pending') },
  { value: 'PAID', label: t('payment.status.paid') },
  { value: 'RECHARGING', label: t('payment.status.recharging') },
  { value: 'COMPLETED', label: t('payment.status.completed') },
  { value: 'EXPIRED', label: t('payment.status.expired') },
  { value: 'CANCELLED', label: t('payment.status.cancelled') },
  { value: 'FAILED', label: t('payment.status.failed') },
  { value: 'REFUNDED', label: t('payment.status.refunded') },
  { value: 'REFUND_REQUESTED', label: t('payment.status.refund_requested') },
  { value: 'REFUNDING', label: t('payment.status.refunding') },
  { value: 'PARTIALLY_REFUNDED', label: t('payment.status.partially_refunded') },
  { value: 'REFUND_PENDING', label: t('payment.status.refund_pending') },
  { value: 'REFUND_FAILED', label: t('payment.status.refund_failed') },
])

const paymentTypeFilterOptions = computed(() => [
  { value: '', label: t('payment.admin.allPaymentTypes') },
  { value: 'alipay', label: t('payment.methods.alipay') },
  { value: 'wxpay', label: t('payment.methods.wxpay') },
  { value: 'stripe', label: t('payment.methods.stripe') },
  { value: 'airwallex', label: t('payment.methods.airwallex') },
])

const orderTypeFilterOptions = computed(() => [
  { value: '', label: t('payment.admin.allOrderTypes') },
  { value: 'balance', label: t('payment.admin.balanceOrder') },
  { value: 'subscription', label: t('payment.admin.subscriptionOrder') },
])

async function showOrderDetail(order: PaymentOrder) {
  const version = ++detailVersion
  detailLoading.value = true
  detailFailed.value = false
  selectedOrder.value = order
  orderAuditLogs.value = []
  showDetailDialog.value = true
  try {
    const res = await adminPaymentAPI.getOrder(order.id)
    if (version !== detailVersion || !showDetailDialog.value) return
    const data = res.data as unknown as Record<string, unknown>
    const detail = (data.order ?? data) as PaymentOrder
    if (detail.id !== order.id) throw new Error('Order mismatch')
    selectedOrder.value = detail
    orderAuditLogs.value = ((data.auditLogs || data.audit_logs || []) as unknown) as AuditLog[]
  } catch {
    if (version === detailVersion) detailFailed.value = true
  } finally {
    if (version === detailVersion) detailLoading.value = false
  }
}

function requestAction(order: PaymentOrder) {
  if (actionBusy.value || listFailed.value || ordersLoading.value || pendingSearch.value) return
  if (order.status === 'PENDING' || order.status === 'FAILED') actionTarget.value = { ...order }
}

async function confirmAction() {
  const order = actionTarget.value
  if (!order || actionBusy.value) return
  actionBusy.value = true
  try {
    if (order.status === 'PENDING') await adminPaymentAPI.cancelOrder(order.id)
    else if (order.status === 'FAILED') await adminPaymentAPI.retryRecharge(order.id)
    else return
    appStore.showSuccess(t(order.status === 'PENDING' ? 'payment.admin.orderCancelled' : 'payment.admin.retrySuccess'))
    if (orders.value.length === 1 && orderFilters.status && orderPagination.page > 1) orderPagination.page--
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionTarget.value = null
    actionBusy.value = false
    await loadOrders()
  }
}

function openRefundDialog(order: PaymentOrder) {
  detailVersion++
  selectedOrder.value = order
  refundRequireForce.value = false
  refundWarning.value = ''
  showRefundDialog.value = true
}

function closeRefundDialog() {
  showRefundDialog.value = false
  refundRequireForce.value = false
  refundWarning.value = ''
}

function isRefundPendingWarning(warning: string | undefined): boolean {
  return /pending|处理中|待/.test(String(warning || '').toLowerCase())
}

async function handleRefund(data: { amount: number; reason: string; deduct_balance: boolean; force: boolean }) {
  if (!selectedOrder.value || refundSubmitting.value || !showRefundDialog.value) return
  refundSubmitting.value = true
  try {
    const res = await adminPaymentAPI.refundOrder(selectedOrder.value.id, { amount: data.amount, reason: data.reason, deduct_balance: data.deduct_balance, force: data.force })
    if (res.data.success) {
      appStore.showSuccess(t('payment.admin.refundSuccess'))
      closeRefundDialog()
      loadOrders()
      return
    }
    if (!res.data.require_force && isRefundPendingWarning(res.data.warning)) {
      appStore.showInfo(t('payment.admin.refundPending'))
      closeRefundDialog()
      loadOrders()
      return
    }
    if (res.data.require_force) {
      // Backend needs an explicit force confirmation (e.g. the user spent their
      // balance after requesting the refund). Keep the dialog open and surface
      // the force checkbox instead of dropping the admin back to the list.
      refundRequireForce.value = true
      refundWarning.value = res.data.warning || ''
      return
    }
    appStore.showError(res.data.warning || t('common.error'))
  } catch (err: unknown) { appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))) }
  finally { refundSubmitting.value = false }
}

async function handleQueryRefund(order: PaymentOrder) {
  if (refundQueryingIds.value.has(order.id)) return
  refundQueryingIds.value = new Set(refundQueryingIds.value).add(order.id)
  try {
    const res = await adminPaymentAPI.queryRefund(order.id)
    if (res.data.success) {
      appStore.showSuccess(t('payment.admin.refundSuccess'))
    } else if (isRefundPendingWarning(res.data.warning)) {
      appStore.showInfo(t('payment.admin.refundPending'))
    } else {
      appStore.showError(res.data.warning || t('common.error'))
    }
    loadOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    const next = new Set(refundQueryingIds.value)
    next.delete(order.id)
    refundQueryingIds.value = next
  }
}

function formatDateTime(dateStr: string): string { return formatOrderDateTime(dateStr) }

onMounted(() => loadOrders())
onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
  listVersion++
  detailVersion++
})
</script>
