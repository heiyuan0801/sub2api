<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-2">
      <span class="break-all font-mono text-sm font-semibold">{{ invoice.invoice_no }}</span>
      <InvoiceStatusBadge :status="invoice.status" :red-flush-status="invoice.red_flush_status" />
      <ATag v-if="invoice.fee_refunded" color="green">{{ t('invoice.feeRefunded') }}</ATag>
      <ATag v-else-if="invoice.fee_deducted">{{ t('invoice.feeDeducted') }}</ATag>
    </div>
    <dl class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-3">
      <div v-for="[label, value] in rows" :key="label" class="min-w-0">
        <dt class="text-muted-foreground">{{ t(`invoice.${label}`) }}</dt>
        <dd class="break-words font-medium tabular-nums">{{ value }}</dd>
      </div>
    </dl>
    <div v-if="invoice.orders?.length" class="space-y-2">
      <h4 class="text-sm font-semibold">{{ t('invoice.linkedOrders') }}</h4>
      <ul class="divide-y divide-border rounded-lg border border-border px-3 text-sm">
        <li v-for="order in invoice.orders" :key="order.payment_order_id" class="flex items-start justify-between gap-2 py-2">
          <div class="min-w-0 break-all">
            <span class="font-mono">#{{ order.payment_order_id }}</span>
            <span class="ml-2 text-muted-foreground">{{ order.order_out_trade_no }}</span>
          </div>
          <span class="shrink-0 font-medium tabular-nums">{{ cny(order.order_pay_amount_cny) }}</span>
        </li>
      </ul>
    </div>
    <section v-if="admin && invoice.audits?.length" class="space-y-2">
      <h4 class="text-sm font-semibold">{{ t('invoice.auditTimeline') }}</h4>
      <ol class="divide-y divide-border rounded-lg border border-border px-3 text-sm">
        <li v-for="(event, index) in invoice.audits" :key="index" class="space-y-1 py-2">
          <div class="flex flex-wrap justify-between gap-2">
            <span class="font-medium">{{ t(`invoice.auditActions.${event.action}`, event.action) }}</span>
            <span class="text-xs text-muted-foreground">{{ date(event.created_at) }}<template v-if="event.actor_id"> · #{{ event.actor_id }}</template></span>
          </div>
          <p v-if="event.detail" class="break-words text-muted-foreground">{{ event.detail }}</p>
        </li>
      </ol>
    </section>
    <details v-if="admin && invoice.upstream_snapshot" class="rounded-lg border border-border p-3 text-sm">
      <summary class="cursor-pointer font-medium">{{ t('invoice.upstreamSnapshot') }}</summary>
      <pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all text-xs">{{ JSON.stringify(invoice.upstream_snapshot, null, 2) }}</pre>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import type { InvoiceRequest } from '@/types/invoice'
import InvoiceStatusBadge from './InvoiceStatusBadge.vue'
import { useInvoicePresentation } from './presentation'

const props = defineProps<{ invoice: InvoiceRequest; admin?: boolean }>()
const { t } = useI18n()
const { cny, balance, date, category, seller, upstreamStatus, taxRate } = useInvoicePresentation()
const rows = computed(() => {
  const invoice = props.invoice
  const values: [string, string | number | undefined][] = [
    ['buyer', invoice.buyer_name], ['taxId', invoice.buyer_tax_id],
    ['product', invoice.invoice_option_label || (props.admin ? invoice.invoice_option_id : undefined)],
    ['category', invoice.category_name || category(invoice.category)],
    ['seller', invoice.seller && seller(invoice.seller)], ['taxRate', taxRate(invoice.tax_rate)],
    ['item', invoice.item_name], ['specification', invoice.specification], ['unit', invoice.unit], ['remark', invoice.remark],
    ['amount', cny(invoice.invoice_amount_cny)], ['orderCount', invoice.order_count],
    ['userRate', `${invoice.user_fee_rate}%`], ['feeCny', cny(invoice.fee_amount_cny)],
    ['exchangeRate', invoice.cny_to_balance_rate], ['balanceFee', balance(invoice.fee_balance_amount)],
    ['createdAt', date(invoice.created_at)], ['reviewedAt', invoice.reviewed_at && date(invoice.reviewed_at)],
    ['submittedAt', invoice.submitted_at && date(invoice.submitted_at)],
    ['completedAt', invoice.completed_at && date(invoice.completed_at)],
    ['upstreamStatus', upstreamStatus(invoice)],
    ['applicationNo', invoice.application_no],
    ['cancelReviewStatus', invoice.cancel_review_status
      ? t(`invoice.cancelStatuses.${invoice.cancel_review_status.toUpperCase()}`, invoice.cancel_review_status)
      : invoice.cancel_pending ? t('invoice.cancelPending') : undefined],
    ['cancelReviewNote', invoice.cancel_review_note],
    ['cancelSyncTitle', invoice.cancel_sync_required ? t('invoice.errors.INVOICE_CANCEL_SYNC_REQUIRED') : undefined],
    ['rejectReason', invoice.reject_reason], ['refundReason', invoice.fee_refund_reason],
    ['feeRefundedAt', invoice.fee_refunded_at && date(invoice.fee_refunded_at)],
  ]
  if (props.admin) values.push(
    ['upstreamRate', invoice.upstream_fee_rate == null ? undefined : `${invoice.upstream_fee_rate}%`],
    ['surcharge', invoice.surcharge_fee_rate == null ? undefined : `${invoice.surcharge_fee_rate}%`],
    ['userId', invoice.user_email ? `${invoice.user_email} · #${invoice.user_id}` : invoice.user_id],
    ['reviewedBy', invoice.reviewed_by], ['upstreamId', invoice.upstream_invoice_id],
    ['providerUrl', invoice.upstream_origin],
    ['upstreamCharge', invoice.upstream_charge_cny == null ? undefined : cny(invoice.upstream_charge_cny)],
    ['feeLedger', invoice.fee_ledger_id], ['refundLedger', invoice.refund_ledger_id],
    ['lastSyncedAt', invoice.last_synced_at && date(invoice.last_synced_at)],
    ['webhookSequence', invoice.last_webhook_sequence || undefined], ['lastError', invoice.last_error],
  )
  return values.filter(([, value]) => value !== '' && value != null)
})
</script>
