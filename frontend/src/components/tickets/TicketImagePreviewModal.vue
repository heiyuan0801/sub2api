<template>
  <AModal
    :visible="visible"
    :width="modalWidth"
    :footer="false"
    unmount-on-close
    modal-class="ticket-image-preview-modal"
    @cancel="handleClose"
  >
    <template #title>
      <div class="flex min-w-0 items-center gap-2 pr-4">
        <span class="truncate text-sm font-medium text-[var(--app-text-primary)]">
          {{ activeItem?.name || t('tickets.imagePreviewTitle') }}
        </span>
        <span
          v-if="metaLabel"
          class="shrink-0 text-xs font-normal text-[var(--app-text-muted)]"
        >
          {{ metaLabel }}
        </span>
        <span
          v-if="items.length > 1"
          class="shrink-0 text-xs font-normal tabular-nums text-[var(--app-text-muted)]"
        >
          ({{ currentIndex + 1 }}/{{ items.length }})
        </span>
      </div>
    </template>

    <div
      class="flex flex-col items-center gap-3"
      data-testid="ticket-image-preview-modal"
    >
      <div
        class="relative flex max-h-[75vh] w-full items-center justify-center overflow-auto rounded-xl bg-[var(--app-surface-subtle)] p-2 sm:p-4"
      >
        <img
          v-if="activeItem?.url"
          :src="activeItem.url"
          :alt="activeItem.name"
          class="max-h-[70vh] max-w-full rounded-lg object-contain"
          data-testid="ticket-image-preview-img"
        />
      </div>

      <div
        v-if="items.length > 1"
        class="flex items-center justify-center gap-2"
      >
        <AButton
          type="outline"
          size="small"
          :disabled="currentIndex <= 0"
          data-testid="ticket-image-preview-prev"
          @click="goTo(currentIndex - 1)"
        >
          <template #icon>
            <ChevronLeft :size="14" aria-hidden="true" />
          </template>
          {{ t('tickets.prevImage') }}
        </AButton>
        <AButton
          type="outline"
          size="small"
          :disabled="currentIndex >= items.length - 1"
          data-testid="ticket-image-preview-next"
          @click="goTo(currentIndex + 1)"
        >
          {{ t('tickets.nextImage') }}
          <template #icon>
            <ChevronRight :size="14" aria-hidden="true" />
          </template>
        </AButton>
      </div>
    </div>
  </AModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useWindowSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import AButton from '@arco-design/web-vue/es/button'
import AModal from '@arco-design/web-vue/es/modal'
import '@arco-design/web-vue/es/button/style/css.js'
import '@arco-design/web-vue/es/modal/style/css.js'
import { formatTicketFileSize } from '@/utils/ticketImages'

export interface TicketPreviewImageItem {
  url: string
  name: string
  size?: number
  width?: number
  height?: number
}

const props = withDefaults(
  defineProps<{
    visible: boolean
    items: TicketPreviewImageItem[]
    initialIndex?: number
  }>(),
  {
    initialIndex: 0,
  }
)

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'close'): void
}>()

const { t } = useI18n()
const { width: viewportWidth } = useWindowSize()

const currentIndex = ref(0)

watch(
  () => [props.visible, props.initialIndex, props.items.length],
  () => {
    if (!props.visible) return
    const clamped = Math.min(
      Math.max(0, props.initialIndex ?? 0),
      Math.max(0, props.items.length - 1)
    )
    currentIndex.value = clamped
  },
  { immediate: true }
)

const activeItem = computed(() => props.items[currentIndex.value] ?? null)

const modalWidth = computed(() =>
  viewportWidth.value < 640 ? 'calc(100vw - 24px)' : Math.min(viewportWidth.value - 64, 920)
)

const metaLabel = computed(() => {
  const item = activeItem.value
  if (!item) return ''
  const parts: string[] = []
  if (item.width && item.height) {
    parts.push(`${item.width}×${item.height}`)
  }
  if (item.size && item.size > 0) {
    parts.push(formatTicketFileSize(item.size))
  }
  return parts.join(' · ')
})

const goTo = (index: number) => {
  if (index >= 0 && index < props.items.length) {
    currentIndex.value = index
  }
}

const handleClose = () => {
  emit('update:visible', false)
  emit('close')
}
</script>
