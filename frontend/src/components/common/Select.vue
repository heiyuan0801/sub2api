<template>
  <div
    ref="containerRef"
    class="s2a-select-root relative"
    @keydown.capture="handleKeydownCapture"
  >
    <ASelect
      ref="selectRef"
      class="s2a-select select-trigger w-full"
      :model-value="arcoModelValue"
      :input-value="searchQuery"
      :popup-visible="isOpen"
      :options="arcoOptions"
      :placeholder="effectivePlaceholder"
      :disabled="disabled"
      :error="error"
      :allow-clear="allowClear"
      :allow-search="isSearchable"
      :filter-option="false"
      :fallback-option="fallbackOption"
      :default-active-first-option="true"
      :unmount-on-close="true"
      :popup-container="popupContainer"
      :trigger-props="triggerProps"
      @update:popup-visible="handlePopupVisibleChange"
      @input-value-change="handleInputValueChange"
      @change="handleArcoChange"
      @clear="handleArcoClear"
    >
      <template #label="{ data }">
        <slot name="selected" :option="selectedOption">
          {{ selectedDisplayText || data?.label || '' }}
        </slot>
      </template>

      <template #option="{ data }">
        <div
          role="option"
          :aria-selected="!data.groupHeader && !data.creatableOption && isSameValue(data.rawValue, props.modelValue)"
          :aria-disabled="data.disabled || undefined"
        >
          <slot
            name="option"
            :option="data.raw"
            :selected="!data.groupHeader && !data.creatableOption && isSameValue(data.rawValue, props.modelValue)"
          >
          <span
            class="s2a-select-option-inner"
            :class="[
              data.groupHeader && 'select-option-group',
              data.creatableOption && 'select-option-creatable'
            ]"
          >
            <Icon
              v-if="data.creatableOption"
              name="search"
              size="sm"
              class="flex-shrink-0 text-[var(--app-text-muted)]"
            />
            <span
              class="select-option-label"
              :class="data.creatableOption && 'italic text-[var(--app-text-muted)]'"
            >
              {{ data.label }}
            </span>
            <Icon
              v-if="!data.groupHeader && !data.creatableOption && isSameValue(data.rawValue, props.modelValue)"
              name="check"
              size="sm"
              class="shrink-0 text-[rgb(var(--primary-6))]"
              :stroke-width="2"
            />
          </span>
          </slot>
        </div>
      </template>

      <template #arrow-icon>
        <Icon
          v-if="loading"
          name="refresh"
          size="sm"
          class="animate-spin text-[var(--app-text-muted)]"
        />
        <Icon
          v-else
          name="chevronDown"
          size="sm"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </template>

      <template #empty>
        <div class="select-empty">
          {{ props.loading ? t('common.loading') : emptyTextDisplay }}
        </div>
      </template>
    </ASelect>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import ASelect from '@arco-design/web-vue/es/select'
import type { SelectOptionData } from '@arco-design/web-vue/es/select/interface'
import '@arco-design/web-vue/es/select/style/css.js'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()

// Instance ID for distinguishing dropdown popups in tests and DOM queries
const instanceId = `select-${Math.random().toString(36).substring(2, 9)}`

export type SelectRawValue = string | number | boolean | null

export interface SelectOption {
  value: SelectRawValue
  label: string
  disabled?: boolean
  [key: string]: unknown
}

interface ArcoAdaptedOption extends SelectOptionData {
  value: string
  label: string
  disabled: boolean
  rawValue: SelectRawValue
  groupHeader: boolean
  creatableOption: boolean
  raw: SelectOption
}

interface Props {
  modelValue: SelectRawValue | undefined
  options: SelectOption[] | Array<Record<string, unknown>>
  placeholder?: string
  disabled?: boolean
  error?: boolean
  searchable?: boolean | 'auto'
  searchPlaceholder?: string
  emptyText?: string
  valueKey?: string
  labelKey?: string
  creatable?: boolean
  creatablePrefix?: string
  clearable?: boolean
  id?: string
  ariaLabel?: string
  ariaDescribedby?: string
  popupContainer?: string | HTMLElement
  /** 远程搜索模式：输入不在本地过滤 options，而是防抖后 emit('search', query)，由父组件请求数据更新 options */
  remote?: boolean
  /** 远程搜索模式下的加载态：options 为空时下拉显示 loading 文案 */
  loading?: boolean
}

interface Emits {
  (e: 'update:modelValue', value: SelectRawValue): void
  (e: 'change', value: SelectRawValue, option: SelectOption | null): void
  (e: 'search', query: string): void
}

const props = withDefaults(defineProps<Props>(), {
  disabled: false,
  error: false,
  searchable: 'auto',
  creatable: false,
  creatablePrefix: '',
  clearable: false,
  valueKey: 'value',
  labelKey: 'label',
  remote: false,
  loading: false
})

const emit = defineEmits<Emits>()

const NULL_TOKEN = '__s2a_null__'
const BOOL_PREFIX = '__s2a_bool__:'
const NUM_PREFIX = '__s2a_num__:'
const STR_PREFIX = '__s2a_str__:'

function encodeSelectValue(value: SelectRawValue): string {
  if (value === null) return NULL_TOKEN
  if (typeof value === 'boolean') return `${BOOL_PREFIX}${value}`
  if (typeof value === 'number') {
    return `${NUM_PREFIX}${Object.is(value, -0) ? '-0' : String(value)}`
  }
  return `${STR_PREFIX}${value}`
}

function decodeSelectValue(encoded: unknown): SelectRawValue {
  if (encoded === null || encoded === undefined) return null
  if (typeof encoded === 'string') {
    if (encoded === NULL_TOKEN) return null
    if (encoded.startsWith(BOOL_PREFIX)) return encoded.slice(BOOL_PREFIX.length) === 'true'
    if (encoded.startsWith(NUM_PREFIX)) return Number(encoded.slice(NUM_PREFIX.length))
    if (encoded.startsWith(STR_PREFIX)) return encoded.slice(STR_PREFIX.length)
    return encoded
  }
  if (typeof encoded === 'number' || typeof encoded === 'boolean') {
    return encoded
  }
  return String(encoded)
}

const containerRef = ref<HTMLElement | null>(null)
const selectRef = ref<InstanceType<typeof ASelect> | null>(null)
const isOpen = ref(false)
const searchQuery = ref('')
const restoreFocusOnClose = ref(false)

const dropdownViewportPadding = 8
const dropdownMinimumWidth = 200
const popupViewportStyle = ref<Record<string, string>>({})

// i18n placeholders
const placeholderText = computed(() => props.placeholder ?? t('common.selectOption'))
const searchPlaceholderText = computed(() => props.searchPlaceholder ?? t('common.searchPlaceholder'))
const emptyTextDisplay = computed(() => props.emptyText ?? t('common.noOptionsFound'))

// 远程搜索防抖间隔（对齐 OpenAIFastPolicyUserSelector 300ms 惯例）
const REMOTE_SEARCH_DEBOUNCE_MS = 300
let remoteSearchTimer: ReturnType<typeof setTimeout> | null = null

const isSearchable = computed(() => {
  if (props.remote) return true
  if (props.searchable === 'auto') return props.options.length > 5
  return props.searchable
})

const getOptionValue = (option: unknown): SelectRawValue => {
  if (typeof option === 'object' && option !== null) {
    const raw = (option as Record<string, unknown>)[props.valueKey]
    if (raw === undefined || raw === null) return null
    if (typeof raw === 'string' || typeof raw === 'number' || typeof raw === 'boolean') return raw
    return String(raw)
  }
  if (option === undefined || option === null) return null
  if (typeof option === 'string' || typeof option === 'number' || typeof option === 'boolean') return option
  return String(option)
}

const getOptionLabel = (option: unknown): string => {
  if (typeof option === 'object' && option !== null) {
    return String((option as Record<string, unknown>)[props.labelKey] ?? '')
  }
  return String(option ?? '')
}

const isOptionDisabled = (option: unknown): boolean => {
  if (typeof option === 'object' && option !== null) {
    return Boolean((option as Record<string, unknown>).disabled)
  }
  return false
}

const isGroupHeaderOption = (option: unknown): boolean => {
  if (typeof option === 'object' && option !== null) {
    return (option as Record<string, unknown>).kind === 'group'
  }
  return false
}

const isSameValue = (a: SelectRawValue | undefined, b: SelectRawValue | undefined): boolean => {
  return Object.is(a, b)
}

const selectedOption = computed<SelectOption | null>(() => {
  if (props.modelValue === undefined) return null
  const found = (props.options as unknown[]).find((opt) =>
    isSameValue(getOptionValue(opt), props.modelValue)
  )
  return (found as SelectOption | undefined) ?? null
})

const hasValue = computed(
  () => props.modelValue !== null && props.modelValue !== undefined && props.modelValue !== ''
)

const allowClear = computed(() => props.clearable && hasValue.value && !props.disabled)

const selectedDisplayText = computed(() => {
  if (selectedOption.value) {
    return getOptionLabel(selectedOption.value)
  }
  if (props.creatable && hasValue.value) {
    return String(props.modelValue)
  }
  return ''
})

const effectivePlaceholder = computed(() => {
  if (isOpen.value && isSearchable.value && !selectedDisplayText.value && props.searchPlaceholder) {
    return searchPlaceholderText.value
  }
  return placeholderText.value
})

const arcoModelValue = computed<string | undefined>(() => {
  if (props.modelValue === undefined) return undefined
  if (selectedOption.value) {
    return encodeSelectValue(getOptionValue(selectedOption.value))
  }
  if (props.creatable && hasValue.value) {
    return encodeSelectValue(props.modelValue)
  }
  return undefined
})

const fallbackOption = computed(() => {
  if (!props.creatable) return false
  return (value: string | number | boolean | Record<string, unknown>) => ({
    value,
    label: String(decodeSelectValue(value) ?? '')
  })
})

const filteredOptions = computed(() => {
  let opts = props.options as Record<string, unknown>[]
  // 远程搜索模式不在本地过滤（选项即服务端搜索结果的一页）
  if (isSearchable.value && searchQuery.value && !props.remote) {
    const query = searchQuery.value.toLowerCase()
    opts = opts.filter((opt) => {
      if (getOptionLabel(opt).toLowerCase().includes(query)) return true
      if (opt && typeof opt === 'object' && opt.description && String(opt.description).toLowerCase().includes(query)) {
        return true
      }
      return false
    })
    if (props.creatable && searchQuery.value.trim()) {
      const trimmed = searchQuery.value.trim()
      const prefix = props.creatablePrefix || t('common.search')
      opts = [
        { [props.valueKey]: trimmed, [props.labelKey]: `${prefix} "${trimmed}"`, _creatable: true },
        ...opts
      ]
    }
  }
  return opts
})

const arcoOptions = computed<ArcoAdaptedOption[]>(() => {
  return filteredOptions.value.map((opt, idx) => {
    const rawValue = getOptionValue(opt)
    const groupHeader = isGroupHeaderOption(opt)
    const creatableOption = Boolean(opt && typeof opt === 'object' && opt._creatable)
    const encodedValue = groupHeader
      ? `__s2a_group__:${idx}:${encodeSelectValue(rawValue)}`
      : encodeSelectValue(rawValue)
    return {
      value: encodedValue,
      label: getOptionLabel(opt),
      disabled: groupHeader || isOptionDisabled(opt),
      rawValue,
      groupHeader,
      creatableOption,
      raw: opt as SelectOption
    }
  })
})

const encodedOptionMap = computed(() => {
  const map = new Map<string, ArcoAdaptedOption>()
  for (const item of arcoOptions.value) {
    if (!map.has(item.value)) {
      map.set(item.value, item)
    }
  }
  return map
})

const updatePopupViewportBounds = () => {
  if (typeof window === 'undefined') return
  const rect = containerRef.value?.getBoundingClientRect()
  const viewportWidth = window.innerWidth
  const maxAvailableWidth = Math.max(0, viewportWidth - dropdownViewportPadding * 2)
  if (!rect) {
    popupViewportStyle.value = {
      maxWidth: `${maxAvailableWidth}px`
    }
    return
  }

  const clampedLeft = Math.min(
    Math.max(dropdownViewportPadding, rect.left),
    Math.max(dropdownViewportPadding, viewportWidth - dropdownViewportPadding)
  )
  const availableFromLeft = Math.max(0, viewportWidth - dropdownViewportPadding - clampedLeft)
  const preferredMinWidth = Math.max(dropdownMinimumWidth, rect.width)
  const minWidth = Math.min(preferredMinWidth, availableFromLeft)

  popupViewportStyle.value = {
    minWidth: `${minWidth}px`,
    maxWidth: `${availableFromLeft}px`
  }
}

const triggerProps = computed(() => ({
  autoFitPopupWidth: false,
  autoFitPopupMinWidth: false,
  autoFitPosition: true,
  updateAtScroll: true,
  contentClass: ['s2a-select-dropdown', instanceId],
  contentStyle: popupViewportStyle.value
}))

const getInnerInput = (): HTMLInputElement | null => {
  return containerRef.value?.querySelector<HTMLInputElement>('.arco-select-view-input') ?? null
}

const syncTriggerAccessibility = () => {
  const input = getInnerInput()
  if (!input) return

  if (props.id) {
    input.setAttribute('id', props.id)
  } else {
    input.removeAttribute('id')
  }

  input.setAttribute('role', 'combobox')
  input.setAttribute('aria-haspopup', 'listbox')
  input.setAttribute('aria-expanded', String(isOpen.value))
  if (props.ariaLabel || !props.id) {
    input.setAttribute('aria-label', props.ariaLabel ?? placeholderText.value)
  } else {
    input.removeAttribute('aria-label')
  }

  if (props.ariaDescribedby) {
    input.setAttribute('aria-describedby', props.ariaDescribedby)
  } else {
    input.removeAttribute('aria-describedby')
  }

  if (isOpen.value) {
    const dropdownRoot =
      containerRef.value?.querySelector<HTMLElement>(`.${instanceId}`) ??
      document.querySelector<HTMLElement>(`.${instanceId}`)
    const list = dropdownRoot?.querySelector<HTMLElement>('.arco-select-dropdown-list')
    if (list) {
      list.id = `${instanceId}-options`
      list.setAttribute('role', 'listbox')
      input.setAttribute('aria-controls', list.id)
    }
  } else {
    input.removeAttribute('aria-controls')
  }
}

const cancelRemoteSearch = () => {
  if (remoteSearchTimer) {
    clearTimeout(remoteSearchTimer)
    remoteSearchTimer = null
  }
}

const handlePopupVisibleChange = (visible: boolean) => {
  if (props.disabled && visible) return
  if (visible) {
    updatePopupViewportBounds()
  } else {
    cancelRemoteSearch()
    searchQuery.value = ''
  }
  isOpen.value = visible
}

const handleInputValueChange = (val: string) => {
  if (!isOpen.value && val === '') {
    searchQuery.value = ''
    return
  }
  searchQuery.value = val
}

const handleArcoChange = (encoded: string | number | boolean | Record<string, unknown> | Array<unknown>) => {
  const key = Array.isArray(encoded) ? encoded[0] : encoded
  // Arco emits change('')/change(undefined) right before @clear when clearing
  if (key === '' || key === undefined || key === null) {
    return
  }
  const matched = typeof key === 'string' ? encodedOptionMap.value.get(key) : undefined
  const value: SelectRawValue = matched ? matched.rawValue : decodeSelectValue(key)
  const option: SelectOption | null = matched ? matched.raw : null
  emit('update:modelValue', value)
  emit('change', value, option)
}

const handleArcoClear = () => {
  if (props.disabled) return
  emit('update:modelValue', null)
  emit('change', null, null)
}

const handleKeydownCapture = (e: KeyboardEvent) => {
  // 正在 IME 组合输入时，将按键完整交还给输入法，不触发 Arco 选中/关闭/上下移动
  if (e.isComposing && ['Enter', 'Escape', 'ArrowDown', 'ArrowUp'].includes(e.key)) {
    e.stopImmediatePropagation()
    return
  }

  if (props.disabled) return

  // 关闭状态下按上下方向键展开下拉，延续原控件的键盘直达体验
  if (!isOpen.value && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
    e.preventDefault()
    e.stopImmediatePropagation()
    handlePopupVisibleChange(true)
    return
  }

  if (isOpen.value && e.key === 'Tab') {
    handlePopupVisibleChange(false)
    return
  }

  if (isOpen.value && e.key === 'Escape') {
    e.preventDefault()
    e.stopImmediatePropagation()
    restoreFocusOnClose.value = true
    handlePopupVisibleChange(false)
    return
  }

  if (isOpen.value && e.key === 'Enter') {
    restoreFocusOnClose.value = true
  }
}

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) {
      handlePopupVisibleChange(false)
    }
  }
)

watch(
  isOpen,
  (open) => {
    if (open) {
      updatePopupViewportBounds()
      window.addEventListener('resize', updatePopupViewportBounds)
      syncTriggerAccessibility()
      getInnerInput()?.focus()
    } else {
      searchQuery.value = ''
      cancelRemoteSearch()
      window.removeEventListener('resize', updatePopupViewportBounds)
      const shouldRestoreFocus = restoreFocusOnClose.value
      restoreFocusOnClose.value = false
      syncTriggerAccessibility()
      if (shouldRestoreFocus) {
        nextTick(() => {
          getInnerInput()?.focus()
        })
      }
    }
  },
  { flush: 'post' }
)

// 远程搜索：输入防抖后交给父组件请求（!isOpen 抑制关闭重置 searchQuery 触发的空 query）
watch(searchQuery, (query) => {
  if (!props.remote || !isOpen.value) return
  cancelRemoteSearch()
  remoteSearchTimer = setTimeout(() => {
    remoteSearchTimer = null
    emit('search', query.trim())
  }, REMOTE_SEARCH_DEBOUNCE_MS)
})

onMounted(() => {
  syncTriggerAccessibility()
})

watchEffect(() => {
  void props.id
  void props.ariaLabel
  void props.ariaDescribedby
  void placeholderText.value
  void isOpen.value
  nextTick(syncTriggerAccessibility)
})

onUnmounted(() => {
  cancelRemoteSearch()
  window.removeEventListener('resize', updatePopupViewportBounds)
})
</script>

<style scoped>
.s2a-select-root :deep(.arco-select-view-single) {
  height: var(--app-control-height-md, 34px);
  min-height: var(--app-control-height-md, 34px);
  border-radius: var(--app-radius-md, 6px);
  border: 1px solid var(--app-border-subtle);
  background-color: var(--app-surface-card);
  color: var(--app-text-primary);
  font-size: 13px;
  padding-left: 10px;
  padding-right: 10px;
  transition: border-color 150ms ease, background-color 150ms ease, box-shadow 150ms ease;
}

.s2a-select-root :deep(.arco-select-view-single:hover:not(.arco-select-view-disabled)) {
  border-color: var(--app-border-strong);
  background-color: var(--app-surface-subtle);
}

.s2a-select-root :deep(.arco-select-view-single.arco-select-view-focus),
.s2a-select-root :deep(.arco-select-view-single.arco-select-view-opened) {
  border-color: rgb(var(--primary-6));
  background-color: var(--app-surface-card);
  box-shadow: 0 0 0 2px rgb(var(--primary-6) / 14%);
}

.s2a-select-root :deep(.arco-select-view-single.arco-select-view-error) {
  border-color: rgb(var(--danger-6));
}

.s2a-select-root :deep(.arco-select-view-single.arco-select-view-error.arco-select-view-focus) {
  border-color: rgb(var(--danger-6));
  box-shadow: 0 0 0 2px rgb(var(--danger-6) / 16%);
}

.s2a-select-root :deep(.arco-select-view-single.arco-select-view-disabled) {
  background-color: var(--app-surface-subtle);
  border-color: var(--app-border-subtle);
  opacity: 0.6;
}

.s2a-select-root :deep(.arco-select-view-value),
.s2a-select-root :deep(.arco-select-view-input) {
  font-size: 13px;
  line-height: 20px;
  color: var(--app-text-primary);
}

.s2a-select-root :deep(.arco-select-view-input::placeholder) {
  color: var(--app-text-muted);
}

.s2a-select-root :deep(.arco-select-view-suffix) {
  color: var(--app-text-muted);
}
</style>

<style>
/* Forms can fill their column while toolbars can set their own width. */
:where(.s2a-select-root) {
  width: 100%;
  min-width: 0;
}

.s2a-select-dropdown .arco-select-dropdown {
  border-radius: var(--app-radius-lg, 8px);
  border: 1px solid var(--app-border-subtle);
  background-color: var(--app-surface-elevated);
  color: var(--app-text-primary);
  box-shadow: 0 6px 20px rgba(15, 23, 42, 0.12);
  padding: 4px;
}

.dark .s2a-select-dropdown .arco-select-dropdown {
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.36);
}

.s2a-select-dropdown .arco-select-dropdown-list {
  padding: 0;
}

.s2a-select-dropdown .arco-select-option {
  border-radius: var(--app-radius-md, 6px);
  padding: 6px 10px;
  font-size: 13px;
  line-height: 20px;
  color: var(--app-text-primary);
  transition: background-color 150ms ease, color 150ms ease;
}

.s2a-select-dropdown .arco-select-option:not(.arco-select-option-disabled):hover,
.s2a-select-dropdown .arco-select-option-active:not(.arco-select-option-disabled) {
  background-color: var(--app-surface-subtle);
}

.s2a-select-dropdown .arco-select-option-selected {
  background-color: rgb(var(--primary-6) / 10%);
  color: rgb(var(--primary-6));
  font-weight: 500;
}

.dark .s2a-select-dropdown .arco-select-option-selected {
  background-color: rgb(var(--primary-6) / 18%);
}

.s2a-select-dropdown .arco-select-option-selected.arco-select-option-active {
  background-color: rgb(var(--primary-6) / 14%);
  color: rgb(var(--primary-6));
}

.dark .s2a-select-dropdown .arco-select-option-selected.arco-select-option-active {
  background-color: rgb(var(--primary-6) / 24%);
}

.s2a-select-dropdown .arco-select-option:has(.select-option-group) {
  cursor: default;
  user-select: none;
  background-color: transparent !important;
  color: var(--app-text-muted) !important;
  font-size: 11px;
  font-weight: 600;
  padding-top: 6px;
  padding-bottom: 4px;
  opacity: 1;
}

.s2a-select-dropdown .arco-select-option-content {
  width: 100%;
  min-width: 0;
}

.s2a-select-option-inner {
  display: flex;
  width: 100%;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.s2a-select-dropdown .select-option-label {
  flex: 1 1 0%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
}

.s2a-select-dropdown .select-empty {
  padding: 20px 12px;
  text-align: center;
  font-size: 12px;
  color: var(--app-text-muted);
}
</style>
