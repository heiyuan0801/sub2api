<template>
  <div class="min-w-0" :class="compact ? 'w-32' : 'w-44'">
    <APopover v-model:popup-visible="isOpen" trigger="click" position="bl">
      <AButton
        ref="triggerRef"
        type="outline"
        class="monitor-dimension-trigger w-full"
        :aria-label="label"
        :aria-expanded="isOpen"
        :aria-controls="isOpen ? panelId : undefined"
        @keydown.esc.stop.prevent="closeAndRestoreFocus"
      >
        <span class="min-w-0 truncate">
          {{ t('channelMonitorV2.filters.labelValue', { label, value: selectionLabel }) }}
        </span>
        <Icon name="chevronDown" size="sm" class="shrink-0 text-[var(--app-text-muted)]" aria-hidden="true" />
      </AButton>

      <template #content>
        <fieldset
          :id="panelId"
          ref="panelRef"
          class="monitor-dimension-options"
          @keydown.esc.stop.prevent="closeAndRestoreFocus"
        >
          <legend class="sr-only">{{ label }}</legend>
          <AButton
            type="text"
            size="small"
            class="w-full !justify-between"
            :aria-pressed="modelValue.length === 0"
            @click="emit('update:modelValue', [])"
          >
            <span class="truncate">{{ allLabel }}</span>
            <Icon v-if="modelValue.length === 0" name="check" size="sm" aria-hidden="true" />
          </AButton>

          <ACheckbox
            v-for="option in options"
            :key="option.value"
            :model-value="modelValue.includes(option.value)"
            class="w-full !m-0 px-2 py-1.5"
            @change="toggle(option.value)"
          >
            <span class="flex items-center justify-between gap-3">
              <span class="min-w-0 truncate">{{ option.label }}</span>
              <small v-if="option.count != null" class="shrink-0 text-[var(--app-text-muted)]">
                {{ formatCount(option.count) }}
              </small>
            </span>
          </ACheckbox>
          <p v-if="options.length === 0" class="px-2 py-3 text-center text-xs text-[var(--app-text-muted)]">
            {{ t('channelMonitorV2.filters.empty') }}
          </p>
        </fieldset>
      </template>
    </APopover>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AButton from '@arco-design/web-vue/es/button'
import ACheckbox from '@arco-design/web-vue/es/checkbox'
import APopover from '@arco-design/web-vue/es/popover'
import '@arco-design/web-vue/es/button/style/css.js'
import '@arco-design/web-vue/es/checkbox/style/css.js'
import '@arco-design/web-vue/es/popover/style/css.js'
import Icon from '@/components/icons/Icon.vue'
import { monitorIntlLocale } from '@/features/channel-monitor-v2/monitorFormat'

interface FilterOption {
  value: string
  label: string
  count?: number
}

const props = defineProps<{
  label: string
  allLabel: string
  modelValue: string[]
  options: FilterOption[]
  compact?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string[]] }>()
const { t, locale } = useI18n()

const panelId = useId()
const panelRef = ref<HTMLElement | null>(null)
const triggerRef = ref<InstanceType<typeof AButton> | null>(null)
const isOpen = ref(false)

const selectionLabel = computed(() => {
  if (props.modelValue.length === 0) return props.allLabel
  if (props.modelValue.length === 1) {
    return props.options.find((item) => item.value === props.modelValue[0])?.label || props.modelValue[0]
  }
  return t('channelMonitorV2.filters.selectedCount', { count: props.modelValue.length })
})

function toggle(value: string) {
  const selected = new Set(props.modelValue)
  if (selected.has(value)) selected.delete(value)
  else selected.add(value)
  emit('update:modelValue', [...selected])
}

function closeAndRestoreFocus() {
  if (!isOpen.value) return
  isOpen.value = false
  triggerRef.value?.$el.focus()
}

function formatCount(value: number) {
  return Intl.NumberFormat(locale.value || monitorIntlLocale(), {
    notation: value >= 10000 ? 'compact' : 'standard',
  }).format(value)
}

watch(isOpen, async (open) => {
  if (!open) return
  await nextTick()
  panelRef.value?.querySelector('button')?.focus()
}, { flush: 'post' })
</script>

<style scoped>
.monitor-dimension-trigger {
  justify-content: space-between;
  gap: .25rem;
  padding-inline: .5rem;
}

.monitor-dimension-options {
  width: min(15rem, calc(100vw - 3rem));
  max-height: min(45dvh, 22rem);
  overflow-y: auto;
}

.monitor-dimension-options :deep(.arco-checkbox-label) {
  flex: 1;
  min-width: 0;
}
</style>
