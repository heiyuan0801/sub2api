<script setup lang="ts">
import { computed, useAttrs, type HTMLAttributes } from 'vue'
import ASwitch from '@arco-design/web-vue/es/switch'
import '@arco-design/web-vue/es/switch/style/css.js'
import { cn } from '@/lib/utils'

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  modelValue?: boolean
  defaultValue?: boolean
  disabled?: boolean
  class?: HTMLAttributes['class']
}>()

const emits = defineEmits<{
  (e: 'update:modelValue', payload: boolean): void
}>()

const attrs = useAttrs()

const isDisabled = computed(() => {
  if (props.disabled !== undefined) return props.disabled
  return Boolean(attrs.disabled) && attrs.disabled !== 'false'
})

const forwardedAttrs = computed<Record<string, unknown>>(() => {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(attrs)) {
    if (key !== 'disabled') out[key] = value
  }
  return out
})

function handleChange(value: string | number | boolean) {
  emits('update:modelValue', Boolean(value))
}
</script>

<template>
  <ASwitch
    data-slot="switch"
    v-bind="forwardedAttrs"
    :model-value="Boolean(modelValue)"
    :default-checked="Boolean(defaultValue)"
    :disabled="isDisabled"
    size="small"
    :class="cn('arco-ui-switch', props.class)"
    @update:model-value="handleChange"
  />
</template>
