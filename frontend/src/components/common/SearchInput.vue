<template>
  <AInput v-model="searchValue" size="medium" class="search-input-control w-full" :placeholder="placeholder">
    <template #prefix>
      <Icon name="search" size="sm" class="text-[var(--app-text-muted)]" aria-hidden="true" />
    </template>
  </AInput>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import AInput from '@arco-design/web-vue/es/input'
import '@arco-design/web-vue/es/input/style/css.js'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  debounceMs?: number
}>(), {
  placeholder: 'Search...',
  debounceMs: 300
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'search', value: string): void
}>()

const debouncedEmitSearch = useDebounceFn((value: string) => {
  emit('search', value)
}, props.debounceMs)

const searchValue = computed({
  get: () => props.modelValue,
  set: (value: string) => {
    emit('update:modelValue', value)
    debouncedEmitSearch(value)
  }
})
</script>

<style scoped>
.search-input-control {
  height: 34px;
  border-radius: var(--app-radius-md, 6px);
  border: 1px solid var(--app-border-subtle);
  background-color: var(--app-surface-subtle);
  font-size: 13px;
  color: var(--app-text-primary);
  box-shadow: none;
  transition: border-color 150ms ease, background-color 150ms ease, box-shadow 150ms ease;
}

.search-input-control:hover {
  border-color: var(--app-border-strong);
}

.search-input-control:focus-within {
  border-color: rgb(var(--primary-6));
  background-color: var(--app-surface-card);
  box-shadow: 0 0 0 2px rgba(var(--primary-6), 0.14);
  outline: none;
}

.search-input-control :deep(input::placeholder) {
  color: var(--app-text-muted);
}
</style>
