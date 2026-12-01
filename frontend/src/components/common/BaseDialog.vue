<template>
  <AModal
    :visible="show"
    :mask-closable="closeOnClickOutside"
    :esc-to-close="false"
    :closable="false"
    :footer="false"
    hide-title
    unmount-on-close
    width="calc(100vw - 1.5rem)"
    :modal-class="['shared-arco-dialog', widthClasses, panelClass]"
    :modal-style="show ? undefined : { visibility: 'hidden' }"
    body-class="shared-arco-dialog-body"
    :style="zIndexStyle"
    @cancel="emit('close')"
  >
    <div v-if="show" ref="dialogRef" class="shared-arco-dialog-content" :aria-labelledby="dialogId" role="dialog" aria-modal="true">
      <div class="modal-header">
        <h3 :id="dialogId" class="modal-title min-w-0 break-words">{{ title }}</h3>
        <AButton
          v-if="showCloseButton"
          type="text"
          size="small"
          html-type="button"
          class="!size-8 shrink-0 !p-0"
          :aria-label="closeLabel"
          @click="emit('close')"
        >
          <X :size="16" aria-hidden="true" />
        </AButton>
      </div>
      <div ref="modalBodyRef" class="modal-body min-h-0">
        <slot />
      </div>
      <div v-if="$slots.footer" class="modal-footer flex-wrap">
        <slot name="footer" />
      </div>
    </div>
  </AModal>
</template>

<script lang="ts">
let dialogIdCounter = 0
const openDialogs = new Set<string>()
</script>

<script setup lang="ts">
import { computed, watch, onMounted, onBeforeUnmount, ref, nextTick } from 'vue'
import AModal from '@arco-design/web-vue/es/modal'
import AButton from '@arco-design/web-vue/es/button'
import '@arco-design/web-vue/es/modal/style/css.js'
import { X } from '@lucide/vue'

// 生成唯一ID以避免多个对话框时ID冲突
const dialogId = `modal-title-${++dialogIdCounter}`

// 焦点管理
const dialogRef = ref<HTMLElement | null>(null)
const modalBodyRef = ref<HTMLElement | null>(null)
let previousActiveElement: HTMLElement | null = null

type DialogWidth = 'narrow' | 'normal' | 'wide' | 'extra-wide' | 'full'

interface Props {
  show: boolean
  title: string
  width?: DialogWidth
  panelClass?: string
  closeOnEscape?: boolean
  closeOnClickOutside?: boolean
  showCloseButton?: boolean
  closeLabel?: string
  zIndex?: number
}

interface Emits {
  (e: 'close'): void
}

const props = withDefaults(defineProps<Props>(), {
  width: 'normal',
  closeOnEscape: true,
  closeOnClickOutside: false,
  showCloseButton: true,
  closeLabel: 'Close modal',
  zIndex: 50
})

const emit = defineEmits<Emits>()

// Blocking compliance dialogs sit above ordinary dialogs. Other dialogs use Arco's
// shared stack so select menus opened from them stay above the modal and its mask.
const zIndexStyle = computed(() => {
  return props.zIndex >= 80 ? { zIndex: 1000 + props.zIndex } : undefined
})

const widthClasses = computed(() => {
  // Width guidance: narrow=confirm/short prompts, normal=standard forms,
  // wide=multi-section forms or rich content, extra-wide=analytics/tables,
  // full=full-screen or very dense layouts.
  const widths: Record<DialogWidth, string> = {
    narrow: 'max-w-md',
    normal: 'max-w-lg',
    wide: 'sm:max-w-2xl md:max-w-3xl lg:max-w-4xl',
    'extra-wide': 'sm:max-w-3xl md:max-w-4xl lg:max-w-5xl xl:max-w-6xl',
    full: 'sm:max-w-4xl md:max-w-5xl lg:max-w-6xl xl:max-w-7xl'
  }
  return widths[props.width]
})

const handleEscape = (event: KeyboardEvent) => {
  if (!props.show || !props.closeOnEscape || event.defaultPrevented || event.key !== 'Escape') return
  if ([...openDialogs].at(-1) !== dialogId) return
  const target = event.target
  if (target instanceof Element && target.closest('[aria-haspopup][aria-expanded="true"], .arco-trigger-popup')) return
  emit('close')
}

const updateScrollLock = (isOpen: boolean) => {
  if (isOpen) openDialogs.add(dialogId)
  else openDialogs.delete(dialogId)
  document.body.classList.toggle('modal-open', openDialogs.size > 0)
}

// Prevent body scroll when modal is open and manage focus
watch(
  () => props.show,
  async (isOpen) => {
    if (isOpen) {
      // 保存当前焦点元素
      previousActiveElement = document.activeElement as HTMLElement
      // 使用CSS类而不是直接操作style,更易于管理多个对话框
      updateScrollLock(true)

      // 等待DOM更新后设置焦点到对话框
      await nextTick()
      if (modalBodyRef.value) {
        modalBodyRef.value.scrollTop = 0
      }
      if (dialogRef.value) {
        const firstFocusable = dialogRef.value.querySelector<HTMLElement>(
          'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
        )
        firstFocusable?.focus()
      }
    } else {
      updateScrollLock(false)
      if (previousActiveElement?.isConnected) {
        previousActiveElement.focus()
      }
      previousActiveElement = null
    }
  },
  { immediate: true }
)

onMounted(() => {
  document.addEventListener('keydown', handleEscape, true)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', handleEscape, true)
  updateScrollLock(false)
})
</script>

<style>
.shared-arco-dialog > .shared-arco-dialog-body {
  padding: 0;
  overflow: hidden;
  border-radius: inherit;
  color: var(--app-text-primary);
}

.shared-arco-dialog-content {
  display: flex;
  max-height: min(90dvh, calc(100dvh - 1.5rem));
  flex-direction: column;
}
</style>
