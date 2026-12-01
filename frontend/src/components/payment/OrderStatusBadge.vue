<template>
  <ATag size="small" :color="statusColor" bordered class="font-medium">
    {{ statusLabel }}
  </ATag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import type { OrderStatus } from '@/types/payment'

const props = defineProps<{
  status: OrderStatus
}>()

const { t } = useI18n()

const statusMap: Record<OrderStatus, { key: string; color: string }> = {
  PENDING: { key: 'payment.status.pending', color: 'gold' },
  PAID: { key: 'payment.status.paid', color: 'arcoblue' },
  RECHARGING: { key: 'payment.status.recharging', color: 'arcoblue' },
  COMPLETED: { key: 'payment.status.completed', color: 'green' },
  EXPIRED: { key: 'payment.status.expired', color: 'gray' },
  CANCELLED: { key: 'payment.status.cancelled', color: 'gray' },
  FAILED: { key: 'payment.status.failed', color: 'red' },
  REFUND_REQUESTED: { key: 'payment.status.refund_requested', color: 'orange' },
  REFUNDING: { key: 'payment.status.refunding', color: 'orange' },
  REFUND_PENDING: { key: 'payment.status.refund_pending', color: 'orange' },
  REFUNDED: { key: 'payment.status.refunded', color: 'purple' },
  PARTIALLY_REFUNDED: { key: 'payment.status.partially_refunded', color: 'purple' },
  REFUND_FAILED: { key: 'payment.status.refund_failed', color: 'red' },
}

const statusLabel = computed(() => {
  const entry = statusMap[props.status]
  return entry ? t(entry.key) : props.status
})

const statusColor = computed(() => {
  const entry = statusMap[props.status]
  return entry?.color ?? 'gray'
})
</script>
