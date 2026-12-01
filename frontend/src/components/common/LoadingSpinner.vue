<template>
  <div
    class="inline-flex items-center justify-center"
    :class="colorClass"
    role="status"
    :aria-label="t('common.loading')"
  >
    <ASpin :size="spinSize" />
    <span class="sr-only">{{ t('common.loading') }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ASpin from '@arco-design/web-vue/es/spin'
import '@arco-design/web-vue/es/spin/style/css.js'

const { t } = useI18n()

type SpinnerSize = 'sm' | 'md' | 'lg' | 'xl'
type SpinnerColor = 'primary' | 'secondary' | 'white' | 'gray'

interface Props {
  size?: SpinnerSize
  color?: SpinnerColor
}

const props = withDefaults(defineProps<Props>(), {
  size: 'md',
  color: 'primary',
})

const spinSize = computed(() => {
  const sizes: Record<SpinnerSize, number> = {
    sm: 16,
    md: 24,
    lg: 36,
    xl: 48,
  }
  return sizes[props.size]
})

const colorClass = computed(() => {
  const colors: Record<SpinnerColor, string> = {
    primary: 'text-primary',
    secondary: 'text-muted-foreground',
    white: 'text-white',
    gray: 'text-muted-foreground',
  }
  return colors[props.color]
})
</script>
