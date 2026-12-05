<template>
  <ATag :color="color" size="small">{{ statusLabel(displayStatus) }}</ATag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import { useInvoicePresentation } from './presentation'

const props = defineProps<{ status: string; redFlushStatus?: string }>()
const { status: statusLabel } = useInvoicePresentation()
const displayStatus = computed(() => props.redFlushStatus === 'COMPLETED' ? 'RED_FLUSHED' : props.status)
const colors: Record<string, string> = {
  PENDING_REVIEW: 'orange', SUBMITTING: 'arcoblue', QUEUED: 'arcoblue', PENDING: 'arcoblue',
  UNKNOWN: 'gold', COMPLETED: 'green', REJECTED: 'red', CANCELLED: 'gray', RED_FLUSHED: 'red',
}
const color = computed(() => colors[displayStatus.value] ?? 'gray')
</script>
