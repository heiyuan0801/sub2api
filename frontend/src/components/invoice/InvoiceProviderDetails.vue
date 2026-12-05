<template>
  <dl class="grid gap-3 text-sm sm:grid-cols-3">
    <div v-if="result.balance && result.options" class="sm:col-span-3">
      <ATag color="green">{{ t('invoice.connected') }}</ATag>
    </div>
    <div v-for="[label, amount] in quotaRows" :key="label">
      <dt class="text-muted-foreground">{{ t(`invoice.${label}`) }}</dt>
      <dd class="font-semibold tabular-nums">{{ amount }}</dd>
    </div>
    <div v-if="result.options?.processing_days">
      <dt class="text-muted-foreground">{{ t('invoice.processingDays') }}</dt>
      <dd class="font-semibold">{{ result.options.processing_days }}</dd>
    </div>
    <div v-if="result.protocol !== 'open_v1' && (result.webhook_enabled != null || result.webhook)">
      <dt class="text-muted-foreground">{{ t('invoice.webhook') }}</dt>
      <dd class="font-semibold">{{ t((result.webhook_enabled ?? result.webhook?.enabled) ? 'invoice.webhookEnabled' : 'invoice.webhookDisabled') }}</dd>
    </div>
    <div v-if="result.options?.rates && Object.keys(result.options.rates).length" class="sm:col-span-3">
      <dt class="text-muted-foreground">{{ t('invoice.upstreamRate') }}</dt>
      <dd class="mt-1 flex flex-wrap gap-2">
        <ATag v-for="(rate, tax) in result.options.rates" :key="tax">{{ taxRate(tax) }} · {{ rate }}%</ATag>
      </dd>
    </div>
    <div v-if="result.options?.products?.length" class="sm:col-span-3">
      <dt class="text-muted-foreground">{{ t('invoice.productRates') }}</dt>
      <dd class="mt-1 flex flex-wrap gap-2">
        <ATag v-for="product in result.options.products" :key="product.id">
          {{ product.label }} · {{ product.customer_fee_rate_bps / 100 }}%
        </ATag>
      </dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import type { InvoiceNumber, InvoiceProviderStatus } from '@/types/invoice'
import { formatPaymentAmount } from '@/components/payment/currency'
import { useInvoicePresentation } from './presentation'

const props = defineProps<{ result: InvoiceProviderStatus }>()
const { t, locale } = useI18n()
const { taxRate } = useInvoicePresentation()

const quotaRows = computed(() => {
  const quota = props.result.balance
  if (!quota) return []
  const rows: [string, InvoiceNumber | undefined][] = [
    [quota.reserved != null || props.result.protocol === 'open_v1' ? 'upstreamAvailable' : 'upstreamBalance', quota.balance],
    ['upstreamReserved', quota.reserved],
    ['upstreamConsumed', quota.consumed],
    ['upstreamTotalReceived', quota.total_received],
  ]
  return rows.flatMap(([label, amount]) => amount == null ? [] : [[label, formatPaymentAmount(Number(amount), quota.currency, locale.value)]])
})
</script>
