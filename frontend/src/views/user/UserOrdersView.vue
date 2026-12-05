<template>
  <AppLayout>
    <div class="space-y-6">
      <PageHeader :title="t('nav.myOrders')">
        <template #actions>
          <button
            type="button"
            class="btn btn-primary h-9 px-3.5 text-sm"
            @click="router.push('/purchase')"
          >
            {{ t('payment.result.backToRecharge') }}
          </button>
        </template>
      </PageHeader>

      <ATabs v-if="invoiceEnabled" :active-key="activeTab" type="rounded" @change="switchTab">
        <ATabPane key="orders" :title="t('invoice.orders')" />
        <ATabPane key="invoices" :title="t('invoice.myInvoices')" />
      </ATabs>

      <InvoiceList v-if="invoiceEnabled && activeTab === 'invoices'" :focus-id="invoiceFocusId"
        @detail-closed="invoiceFocusId = undefined" @disabled="disableInvoices" @changed="fetchOrders" />

      <template v-else>
        <!-- Filters -->
        <div class="rounded-2xl border border-border/80 bg-card p-4 shadow-sm">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <Select v-model="currentFilter" :options="statusFilters" class="w-40" @change="handlePageChange(1)" />
            <div class="flex items-center gap-2">
              <button
                type="button"
                @click="refreshOrders"
                :disabled="loading"
                class="inline-flex h-9 items-center gap-1.5 rounded-full border border-border bg-card px-3.5 text-xs font-medium text-foreground transition-colors hover:bg-muted/60 disabled:pointer-events-none disabled:opacity-50"
                :title="t('common.refresh')"
              >
                <Icon name="refresh" size="xs" :stroke-width="1.75" :class="loading ? 'animate-spin' : ''" />
                <span>{{ t('common.refresh') }}</span>
              </button>
            </div>
          </div>
        </div>

        <!-- Table -->
        <AAlert v-if="invoiceEnabled && eligibilityError" type="warning">{{ eligibilityError }}</AAlert>

        <OrderTable :orders="orders" :loading="loading" :show-invoice="invoiceEnabled">
          <template v-if="invoiceEnabled" #invoice="{ row }">
            <button v-if="eligibility[row.id]?.invoice" type="button" class="rounded focus-visible:outline-primary-500"
              @click="openInvoice(eligibility[row.id].invoice)">
              <InvoiceStatusBadge :status="eligibility[row.id].invoice?.status ?? ''"
                :red-flush-status="eligibility[row.id].invoice?.red_flush_status" />
            </button>
            <ACheckbox v-else-if="eligibility[row.id]?.eligible" :model-value="selectedOrders.has(row.id)"
              :disabled="!selectedOrders.has(row.id) && selectedOrders.size >= 100"
              :aria-label="t('invoice.selectOrder', { id: row.id })"
              @change="value => toggleInvoiceOrder(row, Boolean(value))">
              {{ t('invoice.eligible') }}
            </ACheckbox>
            <span v-else class="text-xs text-muted-foreground">{{ eligibilityLoading ? '—' : t('invoice.ineligible') }}</span>
          </template>
          <template #actions="{ row }">
            <div class="flex items-center gap-2">
              <button
                v-if="row.status === 'PENDING'"
                type="button"
                @click="handleCancel(row.id)"
                class="inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium text-amber-600 transition-colors hover:bg-amber-500/10 dark:text-amber-400"
              >
                <Icon name="x" size="xs" />
                <span>{{ t('payment.orders.cancel') }}</span>
              </button>
              <button
                v-if="canRequestRefund(row)"
                type="button"
                @click="openRefundDialog(row)"
                class="inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium text-violet-600 transition-colors hover:bg-violet-500/10 dark:text-violet-400"
              >
                <Icon name="dollar" size="xs" />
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
        <div v-if="invoiceEnabled && selectedOrders.size"
          class="sticky bottom-3 z-10 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card p-3 shadow-md">
          <div class="text-sm">
            <span class="text-muted-foreground">{{ t('invoice.selection', { count: selectedOrders.size }) }}</span>
            <strong class="ml-2 tabular-nums">{{ formatPaymentAmount(selectedInvoiceCents / 100, 'CNY', locale) }}</strong>
            <p v-if="selectedOrders.size === 100" class="text-xs text-muted-foreground">{{ t('invoice.maximumOrders') }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <AButton size="small" @click="selectedOrders.clear()">{{ t('invoice.clear') }}</AButton>
            <AButton type="primary" size="small" :disabled="eligibilityLoading || !!eligibilityError" @click="invoiceApplyOpen = true">{{ t('invoice.apply') }}</AButton>
          </div>
        </div>
      </template>
    </div>

    <InvoiceApplyDialog v-if="invoiceEnabled" :show="invoiceApplyOpen" :order-ids="selectedOrderIds"
      :selected-amount-cny="selectedInvoiceCents / 100"
      :user-id="authStore.user?.id" @close="invoiceApplyOpen = false" @disabled="disableInvoices" @submitted="afterInvoiceSubmit" />

    <!-- Cancel Confirm Dialog -->
    <BaseDialog :show="!!cancelTargetId" :title="t('payment.orders.cancel')" width="narrow" @close="cancelTargetId = null">
      <p class="text-sm text-muted-foreground">{{ t('payment.confirmCancel') }}</p>
      <template #footer>
        <div class="flex justify-end gap-2.5">
          <button type="button" class="btn btn-secondary h-9 px-3.5 text-sm" @click="cancelTargetId = null">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-danger h-9 px-3.5 text-sm" :disabled="actionLoading" @click="confirmCancel">{{ actionLoading ? t('common.processing') : t('payment.orders.cancel') }}</button>
        </div>
      </template>
    </BaseDialog>

    <!-- Refund Dialog -->
    <BaseDialog :show="!!refundTarget" :title="t('payment.orders.requestRefund')" @close="closeRefundDialog">
      <div v-if="refundTarget" class="space-y-4">
        <div class="divide-y divide-border/70 rounded-xl border border-border/80 bg-muted/40 px-4">
          <div class="flex justify-between py-3 text-sm">
            <span class="text-muted-foreground">{{ t('payment.orders.orderId') }}</span>
            <span class="font-mono font-medium tabular-nums text-foreground">#{{ refundTarget.id }}</span>
          </div>
          <div class="flex justify-between py-3 text-sm">
            <span class="text-muted-foreground">{{ t('payment.orders.amount') }}</span>
            <span class="font-semibold tabular-nums text-foreground">${{ refundTarget.amount.toFixed(2) }}</span>
          </div>
          <template v-if="refundQuote">
            <div class="flex justify-between py-3 text-sm">
              <span class="text-muted-foreground">{{ t('payment.refundQuoteCredits') }}</span>
              <span class="font-semibold tabular-nums text-foreground">{{ formatPaymentAmount(refundQuote.credit_amount, 'USD', locale) }}</span>
            </div>
            <div class="flex justify-between py-3 text-sm">
              <span class="text-muted-foreground">{{ t('payment.refundQuotePayment') }}</span>
              <span class="font-semibold tabular-nums text-foreground">{{ formatPaymentAmount(refundQuote.pay_amount, refundQuote.currency, locale) }}</span>
            </div>
          </template>
        </div>
        <p v-if="refundQuoteLoading" class="text-sm text-muted-foreground" role="status">{{ t('common.loading') }}</p>
        <AAlert v-else-if="refundQuoteError" type="error" :show-icon="true" role="alert">
          {{ refundQuoteError }}
        </AAlert>
        <div>
          <label class="mb-1.5 block text-sm font-medium text-foreground">{{ t('payment.refundReason') }}</label>
          <textarea
            v-model="refundReason"
            rows="3"
            class="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground placeholder:text-muted-foreground focus:border-ring focus:outline-none focus:ring-2 focus:ring-ring/20"
            :placeholder="t('payment.refundReasonPlaceholder')"
          />
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-2.5">
          <button type="button" class="btn btn-secondary h-9 px-3.5 text-sm" :disabled="actionLoading" @click="closeRefundDialog">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary h-9 px-3.5 text-sm" :disabled="actionLoading || !refundQuote || !refundReason.trim()" @click="confirmRefund">{{ actionLoading ? t('common.processing') : t('payment.orders.requestRefund') }}</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore, useAuthStore } from '@/stores'
import { paymentAPI, type RefundQuote } from '@/api/payment'
import { invoiceAPI } from '@/api/invoice'
import { useInvoiceAvailability } from '@/composables/useInvoiceAvailability'
import type { InvoiceEligibility, OrderInvoiceSummary } from '@/types/invoice'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import type { PaymentOrder } from '@/types/payment'
import AAlert from '@arco-design/web-vue/es/alert'
import AButton from '@arco-design/web-vue/es/button'
import ACheckbox from '@arco-design/web-vue/es/checkbox'
import ATabs from '@arco-design/web-vue/es/tabs'
import '@arco-design/web-vue/es/checkbox/style/css.js'
import '@arco-design/web-vue/es/tabs/style/css.js'
import InvoiceApplyDialog from '@/components/invoice/InvoiceApplyDialog.vue'
import InvoiceList from '@/components/invoice/InvoiceList.vue'
import InvoiceStatusBadge from '@/components/invoice/InvoiceStatusBadge.vue'
import '@arco-design/web-vue/es/alert/style/css.js'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import { formatPaymentAmount } from '@/components/payment/currency'

const { t, locale } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const ATabPane = ATabs.TabPane

const loading = ref(false)
const actionLoading = ref(false)
const orders = ref<PaymentOrder[]>([])
const refundEligibleProviders = ref<Set<string>>(new Set())
const currentFilter = ref('')
const cancelTargetId = ref<number | null>(null)
const refundTarget = ref<PaymentOrder | null>(null)
const refundReason = ref('')
const refundQuote = ref<RefundQuote | null>(null)
const refundQuoteLoading = ref(false)
const refundQuoteError = ref('')
let refundQuoteRequest = 0
let orderRequest = 0
let eligibilityRequest: AbortController | undefined
const { invoiceEnabled, refreshInvoiceAvailability, disableInvoices } = useInvoiceAvailability()
const eligibility = ref<InvoiceEligibility>({})
const eligibilityLoading = ref(false)
const eligibilityError = ref('')
const invoiceApplyOpen = ref(false)
const invoiceFocusId = ref<number>()
const activeTab = ref<'orders' | 'invoices'>('orders')
const selectedOrders = ref(new Map<number, number>())
const selectedOrderIds = computed(() => [...selectedOrders.value.keys()])
const selectedInvoiceCents = computed(() => [...selectedOrders.value.values()].reduce((total, cents) => total + cents, 0))
const pagination = reactive({ page: 1, page_size: 20, total: 0 })

const statusFilters = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'PENDING', label: t('payment.status.pending') },
  { value: 'COMPLETED', label: t('payment.status.completed') },
  { value: 'FAILED', label: t('payment.status.failed') },
  { value: 'REFUNDED', label: t('payment.status.refunded') },
])

async function fetchOrders() {
  const request = ++orderRequest
  loading.value = true
  try {
    const res = await paymentAPI.getMyOrders({
      page: pagination.page,
      page_size: pagination.page_size,
      status: currentFilter.value || undefined,
    })
    if (request !== orderRequest) return
    orders.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch (err: unknown) {
    if (request === orderRequest) appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    if (request === orderRequest) loading.value = false
  }
}

function handlePageChange(page: number) { pagination.page = page; fetchOrders() }
function handlePageSizeChange(size: number) { pagination.page_size = size; pagination.page = 1; fetchOrders() }

function refreshOrders() {
  void refreshInvoiceAvailability()
  void fetchOrders()
}

function handleCancel(orderId: number) { cancelTargetId.value = orderId }

async function confirmCancel() {
  if (!cancelTargetId.value) return
  actionLoading.value = true
  try {
    await paymentAPI.cancelOrder(cancelTargetId.value)
    appStore.showSuccess(t('common.success'))
    cancelTargetId.value = null
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

function openRefundDialog(order: PaymentOrder) {
  refundTarget.value = order
  refundReason.value = ''
  void loadRefundQuote(order.id)
}

function closeRefundDialog() {
  if (actionLoading.value) return
  refundQuoteRequest++
  refundTarget.value = null
}

async function loadRefundQuote(orderId: number) {
  const request = ++refundQuoteRequest
  refundQuote.value = null
  refundQuoteLoading.value = true
  refundQuoteError.value = ''
  try {
    const { data } = await paymentAPI.getRefundQuote(orderId)
    if (request === refundQuoteRequest) refundQuote.value = data
  } catch (err: unknown) {
    if (request === refundQuoteRequest) {
      refundQuoteError.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))
    }
  } finally {
    if (request === refundQuoteRequest) refundQuoteLoading.value = false
  }
}

async function confirmRefund() {
  if (!refundTarget.value || !refundQuote.value || !refundReason.value.trim() || actionLoading.value) return
  const orderId = refundTarget.value.id
  actionLoading.value = true
  try {
    await paymentAPI.requestRefund(orderId, { reason: refundReason.value.trim(), quoted_amount: refundQuote.value.credit_amount })
    appStore.showSuccess(t('common.success'))
    refundTarget.value = null
    refundReason.value = ''
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
    const code = extractApiErrorCode(err)
    if (code === 'REFUND_QUOTE_CHANGED' || code === 'BALANCE_NOT_ENOUGH') {
      await loadRefundQuote(orderId)
    }
  } finally {
    actionLoading.value = false
  }
}

function canRequestRefund(order: PaymentOrder): boolean {
  if (order.status !== 'COMPLETED' || order.order_type !== 'balance') return false
  if (!order.provider_instance_id || eligibility.value[order.id]?.invoice) return false
  return refundEligibleProviders.value.has(order.provider_instance_id)
}

async function loadRefundEligibility() {
  try {
    const res = await paymentAPI.getRefundEligibleProviders()
    refundEligibleProviders.value = new Set(res.data.provider_instance_ids || [])
  } catch { /* ignore — default to hiding refund button */ }
}

function switchTab(key: string | number) {
  activeTab.value = invoiceEnabled.value && key === 'invoices' ? 'invoices' : 'orders'
}

function openInvoice(invoice: OrderInvoiceSummary | undefined) {
  if (!invoice || !invoiceEnabled.value) return
  invoiceFocusId.value = invoice.invoice_request_id
  switchTab('invoices')
}

function toggleInvoiceOrder(order: PaymentOrder, select: boolean) {
  if (!invoiceEnabled.value) return
  if (!select) {
    selectedOrders.value.delete(order.id)
    return
  }
  if (eligibility.value[order.id]?.eligible && selectedOrders.value.size < 100) {
    selectedOrders.value.set(order.id, Math.round(order.pay_amount * 100))
  }
}

async function loadInvoiceEligibility() {
  eligibilityRequest?.abort()
  eligibility.value = {}
  eligibilityError.value = ''
  const ids = orders.value.map(order => order.id)
  if (!invoiceEnabled.value || !ids.length) {
    eligibilityLoading.value = false
    return
  }

  const request = new AbortController()
  eligibilityRequest = request
  eligibilityLoading.value = true
  try {
    const batches = Array.from({ length: Math.ceil(ids.length / 100) }, (_, index) => ids.slice(index * 100, (index + 1) * 100))
    const results = await Promise.all(batches.map(batch => invoiceAPI.eligibility(batch, request.signal)))
    const result: InvoiceEligibility = Object.assign({}, ...results)
    if (request.signal.aborted) return
    eligibility.value = result
    for (const id of ids) {
      if (!result[id]?.eligible) selectedOrders.value.delete(id)
    }
  } catch (error) {
    if (request.signal.aborted) return
    if (extractApiErrorCode(error) === 'INVOICE_DISABLED') disableInvoices()
    else eligibilityError.value = extractI18nErrorMessage(error, t, 'invoice.errors', t('common.error'))
  } finally {
    if (!request.signal.aborted) eligibilityLoading.value = false
  }
}

function afterInvoiceSubmit() {
  if (!invoiceEnabled.value) return
  invoiceApplyOpen.value = false
  selectedOrders.value.clear()
  appStore.showSuccess(t('invoice.submitted'))
  switchTab('invoices')
  void fetchOrders()
}

watch(invoiceEnabled, enabled => {
  if (enabled) return
  eligibilityRequest?.abort()
  selectedOrders.value.clear()
  activeTab.value = 'orders'
  invoiceFocusId.value = undefined
  invoiceApplyOpen.value = false
}, { flush: 'sync' })
watch([invoiceEnabled, orders], loadInvoiceEligibility)
onMounted(() => { void fetchOrders(); void loadRefundEligibility() })
onBeforeUnmount(() => { eligibilityRequest?.abort(); orderRequest++ })
</script>
