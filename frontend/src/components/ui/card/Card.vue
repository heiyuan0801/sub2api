<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import ACard from '@arco-design/web-vue/es/card'
import '@arco-design/web-vue/es/card/style/css.js'
import { cn } from '@/lib/utils'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <ACard
    data-slot="card"
    :bordered="true"
    :body-style="{ padding: '0' }"
    :class="cn('arco-ui-card bg-card text-card-foreground rounded-xl border border-border shadow-card', props.class)"
  >
    <slot />
  </ACard>
</template>
