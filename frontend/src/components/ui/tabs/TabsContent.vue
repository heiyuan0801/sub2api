<script setup lang="ts">
import { computed, inject, type HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { TABS_CONTEXT_KEY } from '.'

const props = defineProps<{
  value: string | number
  forceMount?: boolean
  class?: HTMLAttributes['class']
}>()

const ctx = inject(TABS_CONTEXT_KEY, null)
const isActive = computed(() => ctx?.activeValue.value === props.value)
const tabId = computed(() => `${ctx?.baseId ?? 'tabs'}-trigger-${String(props.value)}`)
const panelId = computed(() => `${ctx?.baseId ?? 'tabs'}-content-${String(props.value)}`)
</script>

<template>
  <div
    v-if="isActive || forceMount"
    :id="panelId"
    role="tabpanel"
    data-slot="tabs-content"
    :data-state="isActive ? 'active' : 'inactive'"
    :aria-labelledby="tabId"
    :hidden="!isActive"
    :class="cn('flex-1 outline-none', props.class)"
  >
    <slot />
  </div>
</template>
