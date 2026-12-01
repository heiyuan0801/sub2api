<script setup lang="ts">
import { computed, useAttrs, type HTMLAttributes } from 'vue'
import AInput from '@arco-design/web-vue/es/input'
import { cn } from '@/lib/utils'

defineOptions({ inheritAttrs: false })

const props = defineProps<{
  defaultValue?: string | number
  modelValue?: string | number
  disabled?: boolean
  readonly?: boolean
  placeholder?: string
  class?: HTMLAttributes['class']
}>()

const emits = defineEmits<{
  (e: 'update:modelValue', payload: string | number): void
}>()

const attrs = useAttrs()

const stringValue = computed(() => props.modelValue == null ? undefined : String(props.modelValue))
const showError = computed(() =>
  attrs['aria-invalid'] === true ||
  attrs['aria-invalid'] === 'true' ||
  cn(props.class).split(/\s+/).includes('input-error'),
)

const NATIVE_INPUT_ATTRS = new Set([
  'id',
  'name',
  'type',
  'required',
  'autocomplete',
  'autofocus',
  'min',
  'max',
  'step',
  'minlength',
  'maxlength',
  'pattern',
  'inputmode',
  'spellcheck',
  'aria-label',
  'aria-labelledby',
  'aria-describedby',
  'aria-invalid',
  'data-testid',
])

const forwardedInputAttrs = computed<Record<string, unknown>>(() => {
  const result: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(attrs)) {
    if (NATIVE_INPUT_ATTRS.has(key)) {
      result[key] = value
    }
  }
  return result
})

const wrapperAttrs = computed<Record<string, unknown>>(() => {
  const result: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(attrs)) {
    if (!NATIVE_INPUT_ATTRS.has(key)) {
      result[key] = value
    }
  }
  return result
})

function handleUpdate(value: string) {
  emits('update:modelValue', value)
}
</script>

<template>
  <AInput
    data-slot="input"
    v-bind="wrapperAttrs"
    :model-value="stringValue"
    :default-value="defaultValue == null ? undefined : String(defaultValue)"
    :disabled="disabled"
    :readonly="readonly"
    :placeholder="placeholder"
    :error="showError"
    :input-attrs="forwardedInputAttrs"
    :class="cn('arco-ui-input w-full', props.class)"
    @update:model-value="handleUpdate"
  />
</template>
