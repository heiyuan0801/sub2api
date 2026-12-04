import { computed, onScopeDispose, ref, watch } from 'vue'
import {
  blogAPI,
  blogCoverUrl,
  blogImageId,
  isBlogConflictError,
  isBlogInvalidError,
  isBlogNotFoundError,
} from '@/api/blog'

export const MAX_BLOG_IMAGE_BYTES = 5 * 1024 * 1024
export const BLOG_IMAGE_ACCEPT = 'image/png,image/jpeg,image/webp,image/gif'

const ALLOWED_IMAGE_MIMES = new Set([
  'image/png',
  'image/jpeg',
  'image/jpg',
  'image/webp',
  'image/gif',
])

const ALLOWED_IMAGE_EXTENSIONS = /\.(png|jpe?g|webp|gif)$/i
const GENERIC_IMAGE_ALT_NAMES =
  /^(image|img|blob|file|paste|pasted image|clipboard|screenshot|untitled)(\s*\d*)?$/i

export type BlogImageValidationError = 'empty' | 'tooLarge' | 'unsupportedType'

export type BlogImageValidationResult =
  | { ok: true }
  | { ok: false; reason: BlogImageValidationError }

export interface TextSelectionRange {
  start: number
  end: number
}

function createSafeObjectUrl(blob: Blob): string {
  if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
    return URL.createObjectURL(blob)
  }
  return ''
}

function revokeSafeObjectUrl(url: string): void {
  if (url && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
    URL.revokeObjectURL(url)
  }
}

function isImageLikeFile(file: File): boolean {
  const mime = (file.type || '').trim().toLowerCase()
  if (mime.startsWith('image/')) return true
  if (!mime && ALLOWED_IMAGE_EXTENSIONS.test(file.name || '')) return true
  return false
}

export function validateBlogImageFile(file: File): BlogImageValidationResult {
  if (!file || file.size <= 0) {
    return { ok: false, reason: 'empty' }
  }
  if (file.size > MAX_BLOG_IMAGE_BYTES) {
    return { ok: false, reason: 'tooLarge' }
  }
  const mime = (file.type || '').trim().toLowerCase()
  if (mime) {
    return ALLOWED_IMAGE_MIMES.has(mime)
      ? { ok: true }
      : { ok: false, reason: 'unsupportedType' }
  }
  return ALLOWED_IMAGE_EXTENSIONS.test(file.name || '')
    ? { ok: true }
    : { ok: false, reason: 'unsupportedType' }
}

export function blogImageValidationErrorKey(reason: BlogImageValidationError): string {
  if (reason === 'empty') return 'blog.media.imageEmpty'
  if (reason === 'tooLarge') return 'blog.media.imageTooLarge'
  return 'blog.media.unsupportedType'
}

export function resolveBlogImageUploadErrorKey(err: unknown): string {
  if (err && typeof err === 'object') {
    const record = err as { status?: number; response?: { status?: number } }
    if (record.status === 413 || record.response?.status === 413) {
      return 'blog.media.imageTooLarge'
    }
  }
  if (isBlogInvalidError(err)) return 'blog.media.invalidImage'
  if (isBlogNotFoundError(err)) return 'blog.notFoundError'
  if (isBlogConflictError(err)) return 'blog.conflictError'
  return 'blog.media.uploadFailed'
}

export function extractClipboardImageFiles(clipboardData: DataTransfer | null | undefined): File[] {
  if (!clipboardData) return []
  const files: File[] = []

  if (clipboardData.items && clipboardData.items.length > 0) {
    for (let i = 0; i < clipboardData.items.length; i += 1) {
      const item = clipboardData.items[i]
      if (!item || item.kind !== 'file') continue
      const file = item.getAsFile()
      if (file && isImageLikeFile(file)) {
        files.push(file)
      }
    }
  }

  if (files.length === 0 && clipboardData.files && clipboardData.files.length > 0) {
    for (let i = 0; i < clipboardData.files.length; i += 1) {
      const file = clipboardData.files[i]
      if (file && isImageLikeFile(file)) {
        files.push(file)
      }
    }
  }

  return files
}

export function hasDraggedFiles(dataTransfer: DataTransfer | null | undefined): boolean {
  if (!dataTransfer) return false
  if (dataTransfer.types && Array.from(dataTransfer.types).includes('Files')) {
    return true
  }
  return Boolean(dataTransfer.files && dataTransfer.files.length > 0)
}

export function extractDroppedFiles(dataTransfer: DataTransfer | null | undefined): File[] {
  if (!dataTransfer) return []
  if (dataTransfer.files && dataTransfer.files.length > 0) {
    return Array.from(dataTransfer.files).filter((file): file is File => Boolean(file))
  }
  if (dataTransfer.items && dataTransfer.items.length > 0) {
    const files: File[] = []
    for (let i = 0; i < dataTransfer.items.length; i += 1) {
      const item = dataTransfer.items[i]
      if (!item || item.kind !== 'file') continue
      const file = item.getAsFile()
      if (file) files.push(file)
    }
    return files
  }
  return []
}

export function deriveBlogImageAlt(filename: string | undefined, fallbackAlt: string): string {
  const withoutExt = (filename || '').trim().replace(/\.[^./\\]+$/, '')
  const cleaned = withoutExt
    .replace(/[_-]+/g, ' ')
    .replace(/[\[\]()<>\r\n\t]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
  if (!cleaned || GENERIC_IMAGE_ALT_NAMES.test(cleaned)) {
    return fallbackAlt
  }
  return cleaned.slice(0, 80)
}

export function formatBlogImageMarkdown(
  images: Array<{ alt: string; path: string }>,
  beforeText: string,
  afterText: string
): string {
  if (images.length === 0) return ''
  const body = images.map(({ alt, path }) => `![${alt}](${path})`).join('\n\n')
  const leading =
    beforeText.length === 0 || beforeText.endsWith('\n\n')
      ? ''
      : beforeText.endsWith('\n')
        ? '\n'
        : '\n\n'
  const trailing =
    afterText.length === 0
      ? '\n'
      : afterText.startsWith('\n\n')
        ? ''
        : afterText.startsWith('\n')
          ? '\n'
          : '\n\n'
  return `${leading}${body}${trailing}`
}

function clampPosition(pos: number, length: number): number {
  if (!Number.isFinite(pos)) return length
  return Math.max(0, Math.min(pos, length))
}

export function rebaseTextRange(
  range: TextSelectionRange,
  prevText: string,
  nextText: string
): TextSelectionRange {
  const start = clampPosition(range.start, prevText.length)
  const end = clampPosition(Math.max(range.start, range.end), prevText.length)

  if (prevText === nextText) {
    return {
      start: clampPosition(start, nextText.length),
      end: clampPosition(end, nextText.length),
    }
  }

  const minLen = Math.min(prevText.length, nextText.length)
  let prefix = 0
  while (prefix < minLen && prevText.charCodeAt(prefix) === nextText.charCodeAt(prefix)) {
    prefix += 1
  }

  let suffix = 0
  const maxSuffix = minLen - prefix
  while (
    suffix < maxSuffix &&
    prevText.charCodeAt(prevText.length - 1 - suffix) ===
      nextText.charCodeAt(nextText.length - 1 - suffix)
  ) {
    suffix += 1
  }

  const editStart = prefix
  const editEnd = prevText.length - suffix
  const insertedEnd = nextText.length - suffix
  const delta = nextText.length - prevText.length

  if (start === end) {
    if (editEnd <= start) {
      const nextPos = clampPosition(start + delta, nextText.length)
      return { start: nextPos, end: nextPos }
    }
    if (editStart >= start) {
      const nextPos = clampPosition(start, nextText.length)
      return { start: nextPos, end: nextPos }
    }
    const nextPos = clampPosition(insertedEnd, nextText.length)
    return { start: nextPos, end: nextPos }
  }

  if (editEnd <= start) {
    return {
      start: clampPosition(start + delta, nextText.length),
      end: clampPosition(end + delta, nextText.length),
    }
  }
  if (editStart >= end) {
    return {
      start: clampPosition(start, nextText.length),
      end: clampPosition(end, nextText.length),
    }
  }

  const nextPos = clampPosition(insertedEnd, nextText.length)
  return { start: nextPos, end: nextPos }
}

export function useBlogCoverPreview(
  postId: () => number,
  coverPath: () => string | undefined
) {
  const previewUrl = ref<string>(blogCoverUrl(coverPath()))
  const isCustomCover = computed(() => Boolean(blogImageId(coverPath())))
  const loading = ref(false)
  const loadFailed = ref(false)
  const retryTick = ref(0)

  let activeObjectUrl = ''
  let activeController: AbortController | null = null
  let disposed = false

  function revokeActive() {
    if (activeController) {
      activeController.abort()
      activeController = null
    }
    if (activeObjectUrl) {
      revokeSafeObjectUrl(activeObjectUrl)
      activeObjectUrl = ''
    }
  }

  watch(
    () => [postId(), coverPath() ?? '', retryTick.value] as const,
    async ([id, cover], _, onCleanup) => {
      revokeActive()

      const imageId = blogImageId(cover)
      if (!imageId) {
        previewUrl.value = blogCoverUrl(cover)
        loading.value = false
        loadFailed.value = false
        return
      }

      if (id <= 0) {
        previewUrl.value = blogCoverUrl()
        loading.value = false
        loadFailed.value = false
        return
      }

      const controller = new AbortController()
      activeController = controller
      previewUrl.value = ''
      loading.value = true
      loadFailed.value = false

      onCleanup(() => {
        controller.abort()
        if (activeController === controller) {
          activeController = null
        }
        if (activeObjectUrl) {
          revokeSafeObjectUrl(activeObjectUrl)
          activeObjectUrl = ''
        }
      })

      try {
        const blob = await blogAPI.adminImage(id, imageId, controller.signal)
        if (disposed || controller.signal.aborted) return
        const objectUrl = createSafeObjectUrl(blob)
        if (!objectUrl) {
          previewUrl.value = ''
          loadFailed.value = true
          return
        }
        if (disposed || controller.signal.aborted) {
          revokeSafeObjectUrl(objectUrl)
          return
        }
        activeObjectUrl = objectUrl
        previewUrl.value = objectUrl
        loadFailed.value = false
      } catch {
        if (disposed || controller.signal.aborted) return
        previewUrl.value = ''
        loadFailed.value = true
      } finally {
        if (!disposed && !controller.signal.aborted) {
          loading.value = false
        }
        if (activeController === controller) {
          activeController = null
        }
      }
    },
    { immediate: true }
  )

  onScopeDispose(() => {
    disposed = true
    revokeActive()
  })

  function retry() {
    if (isCustomCover.value && postId() > 0) {
      retryTick.value += 1
    }
  }

  return {
    previewUrl,
    isCustomCover,
    loading,
    loadFailed,
    retry,
  }
}
