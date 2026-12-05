<template>
  <AppLayout>
    <div class="space-y-4">
      <PageHeader :title="t('invoice.adminTitle')">
        <template #actions>
          <AButton :loading="loading" @click="loadSummary(true)">{{ t('invoice.refreshProvider') }}</AButton>
          <RouterLink class="btn btn-secondary btn-sm" :to="{ path: '/admin/settings', query: { tab: 'payment' } }">
            {{ t('invoice.configLink') }}
          </RouterLink>
        </template>
      </PageHeader>

      <AAlert v-if="error" type="error">{{ error }}</AAlert>
      <section v-if="summary" class="space-y-4 rounded-xl border border-border bg-card p-4">
        <dl class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
          <div v-for="[label, value] in summaryRows" :key="label">
            <dt class="text-muted-foreground">{{ t(`invoice.${label}`) }}</dt>
            <dd class="font-semibold tabular-nums">{{ value }}</dd>
          </div>
        </dl>
        <InvoiceProviderDetails v-if="provider" :result="provider" class="border-t border-border pt-4" />
        <p v-else-if="!summary.upstream_error" class="text-xs text-muted-foreground">{{ t('invoice.notChecked') }}</p>
        <AAlert v-if="summary.upstream_error || summary.last_error" type="warning">
          {{ summary.upstream_error ? t('invoice.errors.INVOICE_PROVIDER_UNAVAILABLE') : summary.last_error }}
        </AAlert>
      </section>
      <InvoiceList admin @changed="loadSummary()" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AAlert from '@arco-design/web-vue/es/alert'
import AButton from '@arco-design/web-vue/es/button'
import '@arco-design/web-vue/es/alert/style/css.js'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import InvoiceList from '@/components/invoice/InvoiceList.vue'
import InvoiceProviderDetails from '@/components/invoice/InvoiceProviderDetails.vue'
import { useInvoicePresentation } from '@/components/invoice/presentation'
import { adminInvoiceAPI } from '@/api/invoice'
import type { InvoiceProviderStatus, InvoiceSummary } from '@/types/invoice'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const { balance, date } = useInvoicePresentation()
const summary = ref<InvoiceSummary | null>(null)
const provider = ref<InvoiceProviderStatus | null>(null)
const loading = ref(false)
const error = ref('')
let summaryRequest = 0

const summaryRows = computed(() => {
  const value = summary.value
  if (!value) return []
  return [
    ['total', value.total_count], ['statuses.PENDING_REVIEW', value.pending_count],
    ['processing', value.approving_count], ['statuses.COMPLETED', value.completed_count],
    ['rejectedCancelled', value.rejected_cancelled_count], ['refundedCount', value.refunded_count],
    ['pendingTotal', balance(value.pending_fee_balance)], ['retainedTotal', balance(value.retained_fee_balance)],
    ['refundedTotal', balance(value.refunded_fee_balance)], ['lastSyncedAt', date(value.last_synced_at)],
  ]
})

async function loadSummary(refresh = false) {
  const request = ++summaryRequest
  loading.value = true
  error.value = ''
  try {
    const result = await adminInvoiceAPI.summary(refresh)
    if (request !== summaryRequest) return
    summary.value = result
    if (refresh) {
      provider.value = result.upstream_error ? null : {
        protocol: result.protocol,
        balance: result.upstream_balance,
        options: result.options,
        webhook_enabled: result.webhook_enabled,
      }
    }
  } catch (cause) {
    if (request === summaryRequest) error.value = extractI18nErrorMessage(cause, t, 'invoice.errors', t('common.error'))
  } finally {
    if (request === summaryRequest) loading.value = false
  }
}

onMounted(() => { void loadSummary() })
</script>
