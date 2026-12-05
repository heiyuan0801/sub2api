<template>
  <div class="min-w-0 space-y-4">
    <div class="rounded-xl border border-border bg-card p-3">
      <div class="flex flex-wrap items-end gap-3">
        <label class="min-w-32 flex-1 text-sm sm:flex-none">
          <span class="mb-1 block">{{ t('invoice.statusTitle') }}</span>
          <ASelect v-model="filters.status" :options="statusOptions" class="w-full sm:w-44" @change="resetPage" />
        </label>
        <template v-if="admin">
          <label class="min-w-44 flex-1 text-sm">
            <span class="mb-1 block">{{ t('common.search') }}</span>
            <AInput v-model="filters.search" :placeholder="t('invoice.search')" allow-clear @press-enter="resetPage" />
          </label>
          <label class="min-w-32 flex-1 text-sm sm:flex-none">
            <span class="mb-1 block">{{ t('invoice.orderNo') }}</span>
            <AInput v-model="filters.order_no" class="w-full sm:w-40" allow-clear @press-enter="resetPage" />
          </label>
        </template>
        <AButton :loading="loading" @click="admin ? resetPage() : load()">
          {{ admin ? t('common.search') : t('common.refresh') }}
        </AButton>
      </div>
      <div v-if="admin" class="mt-3 grid grid-cols-1 gap-3 min-[480px]:grid-cols-2 xl:grid-cols-6">
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.userId') }}</span>
          <AInput v-model="filters.user_id" inputmode="numeric" allow-clear @press-enter="resetPage" />
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.upstreamStatus') }}</span>
          <ASelect v-model="filters.upstream_status" :options="statusOptions" @change="resetPage" />
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.category') }}</span>
          <ASelect v-model="filters.category" :options="categoryOptions" @change="resetPage" />
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.downloadAvailable') }}</span>
          <ASelect v-model="filters.downloadable" :options="downloadOptions" @change="resetPage" />
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.fromDate') }}</span>
          <input v-model="filters.from" class="input" type="date" @change="resetPage" />
        </label>
        <label class="space-y-1 text-sm">
          <span>{{ t('invoice.toDate') }}</span>
          <input v-model="filters.to" class="input" type="date" @change="resetPage" />
        </label>
      </div>
    </div>
    <AAlert v-if="error" type="error">{{ error }}</AAlert>
    <DataTable :columns="columns" :data="items" :loading="loading">
      <template #empty><AEmpty :description="t('invoice.empty')" /></template>
      <template #cell-invoice_no="{ row }">
        <AButton type="text" size="small" @click="openDetail(row.id)">{{ row.invoice_no }}</AButton>
      </template>
      <template #cell-user_email="{ row }">
        <span class="break-all">{{ row.user_email || '#' + row.user_id }}</span>
      </template>
      <template #cell-buyer_name="{ row }">
        <span class="break-words">{{ row.buyer_name }}</span>
        <div class="text-xs text-muted-foreground">{{ row.category_name || category(row.category) }} · {{ taxRate(row.tax_rate) }}</div>
      </template>
      <template #cell-invoice_amount_cny="{ row }">
        <span class="font-semibold tabular-nums">{{ cny(row.invoice_amount_cny) }}</span>
        <div class="text-xs text-muted-foreground">{{ t('invoice.selection', { count: row.order_count }) }}</div>
      </template>
      <template #cell-fee_balance_amount="{ row }">
        <span class="tabular-nums">{{ balance(row.fee_balance_amount) }}</span>
        <div v-if="admin && row.upstream_fee_rate != null && row.surcharge_fee_rate != null" class="text-xs text-muted-foreground">
          {{ row.upstream_fee_rate }}% + {{ row.surcharge_fee_rate }}% = {{ row.user_fee_rate }}%
        </div>
      </template>
      <template #cell-status="{ row }">
        <InvoiceStatusBadge :status="row.status" :red-flush-status="row.red_flush_status" />
        <div v-if="row.cancel_pending" class="mt-1 text-xs text-muted-foreground">{{ t('invoice.cancelPending') }}</div>
        <div v-else-if="row.cancel_sync_required" class="mt-1 text-xs text-muted-foreground">{{ t('invoice.cancelSyncTitle') }}</div>
        <div v-if="row.fee_refunded" class="mt-1 text-xs text-muted-foreground">{{ t('invoice.feeRefunded') }}</div>
      </template>
      <template #cell-upstream_status="{ row }">{{ upstreamStatus(row) ?? '—' }}</template>
      <template #cell-created_at="{ value }">{{ date(value) }}</template>
      <template #cell-reviewed_at="{ value }">{{ date(value) }}</template>
      <template #cell-completed_at="{ value }">{{ date(value) }}</template>
      <template #cell-actions="{ row }">
        <div class="flex flex-wrap gap-1">
          <AButton size="mini" type="text" @click="openDetail(row.id)">{{ t('invoice.details') }}</AButton>
          <AButton v-if="canDownloadInvoice(row)" size="mini" type="text" :disabled="busy"
            @click="download(row, row.invoice_option_id ? 'original' : 'pdf')">
            {{ t(row.invoice_option_id ? 'invoice.downloadOriginal' : 'invoice.downloadPdf') }}
          </AButton>
        </div>
      </template>
    </DataTable>
    <Pagination v-if="total" :page="filters.page" :page-size="filters.page_size" :total="total"
      @update:page="setPage" @update:pageSize="setPageSize" />

    <BaseDialog :show="detailId != null" :title="t('invoice.details')" :close-label="t('common.close')" width="wide" @close="closeDetail">
      <p v-if="detailLoading" class="text-sm text-muted-foreground" role="status">{{ t('common.loading') }}</p>
      <AAlert v-if="detailError" type="error" class="mb-3">{{ detailError }}</AAlert>
      <InvoiceDetail v-if="detail" :invoice="detail" :admin="admin" />
      <template v-if="detail" #footer>
        <template v-if="admin && detail.status === 'PENDING_REVIEW'">
          <AButton status="danger" :disabled="busy" @click="askConfirm('reject')">{{ t('invoice.reject') }}</AButton>
          <AButton type="primary" :disabled="busy" @click="askConfirm('approve')">{{ t('invoice.approve') }}</AButton>
        </template>
        <AButton v-if="admin && canCancel(detail)"
          status="danger" :disabled="busy" @click="askConfirm('cancel')">{{ t('invoice.cancel') }}</AButton>
        <AButton v-if="admin && canRetrySubmission(detail)" type="primary" :disabled="busy"
          @click="askConfirm('retry-submission')">{{ t('invoice.retryAdminSubmission') }}</AButton>
        <AButton v-if="canSync(detail)"
          :loading="busy" @click="sync(detail.id)">{{ t('invoice.sync') }}</AButton>
        <template v-if="canDownloadInvoice(detail)">
          <AButton :disabled="busy" @click="download(detail, 'original')">{{ t('invoice.downloadOriginal') }}</AButton>
          <AButton v-if="!detail.invoice_option_id" :disabled="busy" @click="download(detail, 'pdf')">{{ t('invoice.downloadPdf') }}</AButton>
        </template>
      </template>
    </BaseDialog>

    <BaseDialog v-if="admin" :show="confirmation != null" :title="confirmation ? t(`invoice.${confirmationKey}`) : ''"
      :close-label="t('common.close')" @close="confirmation = null">
      <p v-if="confirmation" class="text-sm">{{ t(`invoice.${confirmationKey}Hint`) }}</p>
      <label v-if="requiresReason" class="mt-3 block space-y-1 text-sm">
        <span>{{ t(confirmation === 'reject' ? 'invoice.rejectReason' : 'invoice.remark') }}</span>
        <ATextarea v-model="actionReason" :max-length="500" :auto-size="{ minRows: 3, maxRows: 5 }" />
      </label>
      <template #footer>
        <AButton @click="confirmation = null">{{ t('common.cancel') }}</AButton>
        <AButton type="primary" :status="requiresReason ? 'danger' : 'normal'"
          :disabled="requiresReason && !actionReason.trim()" @click="confirmAction">{{ t('common.confirm') }}</AButton>
      </template>
    </BaseDialog>
    <Teleport v-if="admin" to="body">
      <TotpStepUpDialog class="!z-[3000]" :controller="stepUp" />
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AAlert from '@arco-design/web-vue/es/alert'
import AButton from '@arco-design/web-vue/es/button'
import AEmpty from '@arco-design/web-vue/es/empty'
import AInput from '@arco-design/web-vue/es/input'
import ASelect from '@arco-design/web-vue/es/select'
import ATextarea from '@arco-design/web-vue/es/textarea'
import '@arco-design/web-vue/es/alert/style/css.js'
import '@arco-design/web-vue/es/empty/style/css.js'
import '@arco-design/web-vue/es/select/style/css.js'
import '@arco-design/web-vue/es/textarea/style/css.js'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import type { Column } from '@/components/common/types'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { useAppStore } from '@/stores'
import { adminInvoiceAPI, invoiceAPI } from '@/api/invoice'
import { invoiceStatuses, type InvoiceAdminAction, type InvoiceDownloadFormat, type InvoiceListParams, type InvoiceRequest } from '@/types/invoice'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import InvoiceDetail from './InvoiceDetail.vue'
import InvoiceStatusBadge from './InvoiceStatusBadge.vue'
import { canDownloadInvoice, useInvoicePresentation } from './presentation'

const props = defineProps<{ admin?: boolean; focusId?: number }>()
const emit = defineEmits<{ changed: []; 'detail-closed': []; disabled: [] }>()
const appStore = useAppStore()
const stepUp = useStepUp()
const { t } = useI18n()
const { cny, balance, date, category, status, upstreamStatus, taxRate } = useInvoicePresentation()
const filters = reactive({
  page: 1, page_size: 20, status: '', upstream_status: '', category: '',
  search: '', user_id: '', downloadable: '', order_no: '', from: '', to: '',
})
const items = ref<InvoiceRequest[]>([])
const total = ref(0)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const detail = ref<InvoiceRequest | null>(null)
const detailId = ref<number | null>(null)
const detailLoading = ref(false)
const detailError = ref('')
const confirmation = ref<Exclude<InvoiceAdminAction, 'sync'> | null>(null)
const requiresReason = computed(() => confirmation.value === 'reject' || confirmation.value === 'cancel')
const confirmationKey = computed(() => confirmation.value === 'retry-submission' ? 'retryAdminSubmission' : confirmation.value)
const actionReason = ref('')
const lifetime = new AbortController()
let listRequest: AbortController | undefined
let detailRequest = 0

const api = computed(() => props.admin ? adminInvoiceAPI : invoiceAPI)
const statusOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...invoiceStatuses.map(value => ({ value, label: status(value) })),
])
const categoryOptions = computed(() => [{ value: '', label: t('common.all') },
  ...['normal', 'special'].map(value => ({ value, label: category(value) }))])
const downloadOptions = computed(() => [
  { value: '', label: t('invoice.allDownloadStates') },
  { value: 'yes', label: t('invoice.downloadAvailable') },
  { value: 'no', label: t('invoice.downloadUnavailable') },
])

const columns = computed<Column[]>(() => {
  const values: Column[] = [
    { key: 'invoice_no', label: t('invoice.number') },
    { key: 'buyer_name', label: t('invoice.buyer') },
    { key: 'invoice_amount_cny', label: t('invoice.amount') },
    { key: 'fee_balance_amount', label: t('invoice.balanceFee') },
    { key: 'status', label: t('invoice.statusTitle') },
    { key: 'created_at', label: t('invoice.createdAt') },
  ]
  if (props.admin) {
    values.splice(1, 0, { key: 'user_email', label: t('payment.admin.colUser') })
    values.push({ key: 'reviewed_at', label: t('invoice.reviewedAt') })
  } else {
    values.push({ key: 'completed_at', label: t('invoice.completedAt') })
  }
  values.push({ key: 'upstream_status', label: t('invoice.upstreamStatus') })
  values.push({ key: 'actions', label: t('common.actions') })
  return values
})

function message(cause: unknown, fallback = t('common.error')) {
  return extractI18nErrorMessage(cause, t, 'invoice.errors', fallback)
}

function dismissDisabled(cause: unknown) {
  if (props.admin || extractApiErrorCode(cause) !== 'INVOICE_DISABLED') return false
  lifetime.abort()
  listRequest?.abort()
  emit('disabled')
  return true
}

async function load() {
  if (lifetime.signal.aborted) return
  listRequest?.abort()
  const request = new AbortController()
  listRequest = request
  loading.value = true
  error.value = ''
  const params: InvoiceListParams = {
    page: filters.page, page_size: filters.page_size,
    status: (filters.status || undefined) as InvoiceListParams['status'],
  }
  const userId = Number(filters.user_id.trim())
  if (props.admin) Object.assign(params, {
    upstream_status: filters.upstream_status || undefined,
    category: filters.category || undefined,
    search: filters.search.trim() || undefined,
    user_id: Number.isSafeInteger(userId) && userId > 0 ? userId : undefined,
    downloadable: filters.downloadable ? filters.downloadable === 'yes' : undefined,
    order_no: filters.order_no.trim() || undefined,
    from: filters.from ? new Date(`${filters.from}T00:00:00`).toISOString() : undefined,
    to: filters.to ? dayAfter(filters.to) : undefined,
  })
  try {
    const result = await api.value.list(params, request.signal)
    if (!request.signal.aborted) {
      items.value = result.items ?? []
      total.value = result.total
    }
  } catch (cause) {
    if (!request.signal.aborted && !dismissDisabled(cause)) error.value = message(cause)
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

function dayAfter(value: string): string {
  const end = new Date(`${value}T00:00:00`)
  end.setDate(end.getDate() + 1)
  return end.toISOString()
}

function resetPage() { setPage(1) }
function setPage(page: number) { filters.page = page; void load() }
function setPageSize(size: number) { filters.page_size = size; resetPage() }

async function openDetail(id: number) {
  if (lifetime.signal.aborted) return
  const request = ++detailRequest
  detailId.value = id
  detail.value = null
  detailError.value = ''
  detailLoading.value = true
  try {
    const result = await api.value.detail(id, lifetime.signal)
    if (request === detailRequest) detail.value = result
  } catch (cause) {
    if (request === detailRequest && !lifetime.signal.aborted && !dismissDisabled(cause)) detailError.value = message(cause)
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

function closeDetail() {
  if (busy.value) return
  detailRequest++
  detailId.value = null
  emit('detail-closed')
}

function askConfirm(action: NonNullable<typeof confirmation.value>) {
  actionReason.value = ''
  confirmation.value = action
}

function canCancel(invoice: InvoiceRequest) {
  return (invoice.status === 'QUEUED' || invoice.status === 'PENDING') &&
    !invoice.cancel_pending && !invoice.cancel_sync_required &&
    !['PENDING', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'DENIED'].includes(invoice.cancel_review_status?.trim().toUpperCase() ?? '')
}

function canRetrySubmission(invoice: InvoiceRequest) {
  return Boolean(invoice.invoice_option_id && invoice.status === 'UNKNOWN' && invoice.reviewed_at &&
    (invoice.reviewed_by ?? 0) > 0 && !invoice.fee_refunded &&
    !invoice.upstream_invoice_id && !invoice.application_no && !invoice.submitted_at)
}

function canSync(invoice: InvoiceRequest) {
  if (invoice.red_flush_status === 'COMPLETED') return false
  return ['SUBMITTING', 'QUEUED', 'PENDING', 'UNKNOWN'].includes(invoice.status) ||
    (props.admin && invoice.status === 'COMPLETED')
}

async function update(id: number, action: () => Promise<InvoiceRequest>) {
  if (busy.value || lifetime.signal.aborted) return
  busy.value = true
  detailError.value = ''
  try {
    const result = await action()
    if (lifetime.signal.aborted) return
    if (detailId.value === id) detail.value = result
    appStore.showSuccess(t('common.success'))
  } catch (cause) {
    if (lifetime.signal.aborted || isStepUpCancelled(cause) || dismissDisabled(cause)) return
    if (detailId.value === id) {
      try {
        const result = await api.value.detail(id, lifetime.signal)
        if (!lifetime.signal.aborted) detail.value = result
      } catch (refreshError) {
        if (!lifetime.signal.aborted && dismissDisabled(refreshError)) return
      }
      if (!lifetime.signal.aborted) detailError.value = message(cause)
    } else {
      error.value = message(cause)
    }
  } finally {
    if (!lifetime.signal.aborted) {
      busy.value = false
      emit('changed')
      void load()
    }
  }
}

function confirmAction() {
  const action = confirmation.value
  const id = detail.value?.id
  const reason = requiresReason.value ? actionReason.value.trim() : undefined
  if (!action || id == null || reason === '') return
  confirmation.value = null
  void update(id, () => stepUp.run(() => adminInvoiceAPI.act(id, action, reason)))
}

function sync(id: number) {
  void update(id, () => props.admin ? adminInvoiceAPI.act(id, 'sync') : invoiceAPI.sync(id, lifetime.signal))
}

async function download(row: InvoiceRequest, format: InvoiceDownloadFormat) {
  if (busy.value || lifetime.signal.aborted || !canDownloadInvoice(row)) return
  busy.value = true
  try {
    await api.value.download(row.id, row.invoice_no, format, lifetime.signal)
  } catch (cause) {
    if (lifetime.signal.aborted || dismissDisabled(cause)) return
    const text = format === 'pdf' && extractApiErrorCode(cause) === 'PDF_UNAVAILABLE'
      ? t('invoice.pdfUnavailable') : message(cause)
    if (detailId.value === row.id) detailError.value = text
    else appStore.showError(text)
  } finally {
    busy.value = false
  }
}

watch(() => props.focusId, id => { if (id) void openDetail(id) }, { immediate: true })
onMounted(load)
onBeforeUnmount(() => { lifetime.abort(); listRequest?.abort(); detailRequest++; stepUp.onCancel() })
</script>
