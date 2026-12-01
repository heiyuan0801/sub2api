<script setup lang="ts">
import { computed, type HTMLAttributes } from 'vue'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import { cn } from '@/lib/utils'
import type { BadgeVariant } from '.'

const props = withDefaults(
  defineProps<{
    variant?: BadgeVariant
    class?: HTMLAttributes['class']
  }>(),
  {
    variant: 'default',
  },
)

const tagColor = computed(() => {
  switch (props.variant) {
    case 'default':
      return 'arcoblue'
    case 'destructive':
      return 'red'
    default:
      return undefined
  }
})

const variantClass = computed(() => {
  switch (props.variant) {
    case 'secondary':
      return '!bg-secondary !text-secondary-foreground !border-border/70'
    case 'outline':
      return '!bg-transparent !text-foreground !border-border'
    default:
      return ''
  }
})
</script>

<template>
  <ATag
    data-slot="badge"
    :color="tagColor"
    :bordered="variant === 'outline' || variant === 'secondary'"
    size="small"
    :class="cn('inline-flex items-center gap-1 rounded-md font-medium', variantClass, props.class)"
  >
    <slot />
  </ATag>
</template>
