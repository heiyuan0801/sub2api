<template>
  <UBadge variant="subtle" :color="color" size="sm">{{ statusLabel(displayStatus) }}</UBadge>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useInvoicePresentation } from './presentation'

const props = defineProps<{ status: string; redFlushStatus?: string }>()
const { status: statusLabel } = useInvoicePresentation()
const displayStatus = computed(() => props.redFlushStatus === 'COMPLETED' ? 'RED_FLUSHED' : props.status)
const colors: Record<string, 'success' | 'primary' | 'warning' | 'error' | 'neutral'> = {
  PENDING_REVIEW: 'warning', SUBMITTING: 'primary', QUEUED: 'primary', PENDING: 'primary',
  UNKNOWN: 'warning', COMPLETED: 'success', REJECTED: 'error', CANCELLED: 'neutral', RED_FLUSHED: 'error',
}
const color = computed(() => colors[displayStatus.value] ?? 'neutral')
</script>
