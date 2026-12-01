<template>
  <ABadge :status="arcoStatus" :text="label" class="arco-status-badge" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import ABadge from '@arco-design/web-vue/es/badge'
import '@arco-design/web-vue/es/badge/style/css.js'

const props = defineProps<{
  status: string
  label: string
}>()

const arcoStatus = computed<'success' | 'warning' | 'danger' | 'normal' | 'processing'>(() => {
  switch (props.status) {
    case 'active':
    case 'success':
      return 'success'
    case 'disabled':
    case 'inactive':
    case 'warning':
      return 'warning'
    case 'error':
    case 'danger':
      return 'danger'
    case 'processing':
      return 'processing'
    default:
      return 'normal'
  }
})
</script>
