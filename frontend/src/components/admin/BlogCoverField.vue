<template>
  <div
    data-testid="blog-editor-cover-section"
    :class="[
      'rounded-xl border bg-[var(--app-surface-subtle)] p-3.5 transition-colors',
      dragging
        ? 'border-[rgb(var(--primary-6))] bg-[rgb(var(--primary-1))]/20'
        : 'border-[var(--app-border-subtle)]',
    ]"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div class="flex flex-col gap-3.5 sm:flex-row sm:items-center">
      <!-- 16:9 Cover preview frame -->
      <div
        data-testid="blog-editor-cover-preview"
        :aria-busy="uploading || loading"
        class="relative aspect-[16/9] w-full shrink-0 overflow-hidden rounded-lg border border-[var(--app-border-subtle)] bg-[var(--app-surface-card)] sm:w-52"
      >
        <img
          v-if="previewUrl && !loadFailed"
          :src="previewUrl"
          :alt="coverAlt"
          data-testid="blog-editor-cover-image"
          class="h-full w-full object-cover"
        />

        <div
          v-else-if="loadFailed"
          data-testid="blog-editor-cover-load-failed"
          class="flex h-full w-full flex-col items-center justify-center gap-1.5 p-3 text-center text-xs text-[var(--app-text-secondary)]"
        >
          <ImageOff class="size-5 text-[var(--app-text-muted)]" aria-hidden="true" />
          <span>{{ t('blog.media.coverLoadFailed') }}</span>
          <AButton
            html-type="button"
            size="mini"
            type="outline"
            :disabled="disabled || uploading"
            data-testid="blog-editor-cover-retry"
            @click="retry"
          >
            <template #icon>
              <RefreshCw class="size-3" aria-hidden="true" />
            </template>
            {{ t('blog.retry') }}
          </AButton>
        </div>

        <div
          v-if="uploading || loading"
          data-testid="blog-editor-cover-loading"
          aria-live="polite"
          class="absolute inset-0 flex items-center justify-center bg-black/45 px-2 text-center text-xs font-medium text-white backdrop-blur-[1px]"
        >
          {{ uploading ? t('blog.media.uploadingCover') : t('blog.media.loadingCover') }}
        </div>
      </div>

      <!-- Cover controls & metadata -->
      <div class="min-w-0 flex-1 space-y-2">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-sm font-medium text-[var(--app-text-primary)]">
            {{ t('blog.media.coverLabel') }}
          </span>
          <ATag
            size="small"
            :color="isCustomCover ? 'arcoblue' : 'gray'"
            data-testid="blog-editor-cover-badge"
          >
            {{ t(isCustomCover ? 'blog.media.customCoverBadge' : 'blog.media.defaultCoverBadge') }}
          </ATag>
        </div>

        <p class="text-xs leading-5 text-[var(--app-text-muted)]">
          {{ t('blog.media.coverHint') }}
        </p>

        <div class="flex flex-wrap items-center gap-2">
          <AButton
            html-type="button"
            size="small"
            type="outline"
            :loading="uploading"
            :disabled="disabled || uploading"
            data-testid="blog-editor-cover-upload"
            @click="openFilePicker"
          >
            <template #icon>
              <Upload class="size-3.5" aria-hidden="true" />
            </template>
            {{ t(isCustomCover ? 'blog.media.replaceCover' : 'blog.media.uploadCover') }}
          </AButton>

          <AButton
            v-if="isCustomCover"
            html-type="button"
            size="small"
            type="outline"
            status="danger"
            :disabled="disabled || uploading"
            data-testid="blog-editor-cover-remove"
            @click="emit('remove')"
          >
            <template #icon>
              <Trash2 class="size-3.5" aria-hidden="true" />
            </template>
            {{ t('blog.media.removeCover') }}
          </AButton>

          <input
            ref="fileInput"
            type="file"
            tabindex="-1"
            class="hidden"
            :accept="BLOG_IMAGE_ACCEPT"
            :aria-label="t(isCustomCover ? 'blog.media.replaceCover' : 'blog.media.uploadCover')"
            data-testid="blog-editor-cover-input"
            @change="onFileChange"
          />
        </div>

        <p
          v-if="error"
          role="alert"
          data-testid="blog-editor-cover-error"
          class="text-xs font-medium text-red-500"
        >
          {{ error }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AButton from '@arco-design/web-vue/es/button'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import { ImageOff, RefreshCw, Trash2, Upload } from '@lucide/vue'
import {
  BLOG_IMAGE_ACCEPT,
  extractDroppedFiles,
  hasDraggedFiles,
  useBlogCoverPreview,
} from '@/composables/useBlogEditorMedia'

const props = withDefaults(
  defineProps<{
    postId: number
    coverImage?: string
    postTitle?: string
    disabled?: boolean
    uploading?: boolean
    error?: string
  }>(),
  {
    coverImage: '',
    postTitle: '',
    disabled: false,
    uploading: false,
    error: '',
  }
)

const emit = defineEmits<{
  'select-file': [file: File]
  remove: []
}>()

const { t } = useI18n()
const fileInput = ref<HTMLInputElement>()
const dragging = ref(false)
let dragDepth = 0

const { previewUrl, isCustomCover, loading, loadFailed, retry } = useBlogCoverPreview(
  () => props.postId,
  () => props.coverImage
)

const coverAlt = computed(() =>
  isCustomCover.value
    ? t('blog.media.customCoverAlt', { title: props.postTitle?.trim() || t('blog.title') })
    : t('blog.media.defaultCoverAlt')
)

function openFilePicker() {
  if (props.disabled || props.uploading) return
  fileInput.value?.click()
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || props.disabled || props.uploading) return
  emit('select-file', file)
}

function onDragEnter(event: DragEvent) {
  if (props.disabled || props.uploading || !hasDraggedFiles(event.dataTransfer)) return
  event.preventDefault()
  dragDepth += 1
  dragging.value = true
}

function onDragOver(event: DragEvent) {
  if (props.disabled || props.uploading || !hasDraggedFiles(event.dataTransfer)) return
  event.preventDefault()
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'copy'
  }
  dragging.value = true
}

function onDragLeave(event: DragEvent) {
  if (!dragging.value) return
  event.preventDefault()
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) {
    dragging.value = false
  }
}

function onDrop(event: DragEvent) {
  const hadFiles = hasDraggedFiles(event.dataTransfer)
  dragDepth = 0
  dragging.value = false
  if (!hadFiles) return
  event.preventDefault()
  if (props.disabled || props.uploading) return
  const files = extractDroppedFiles(event.dataTransfer)
  const first = files[0]
  if (first) {
    emit('select-file', first)
  }
}
</script>
