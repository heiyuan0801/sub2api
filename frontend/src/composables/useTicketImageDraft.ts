import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { TICKET_LIMITS } from '@/api/supportTickets'
import {
  normalizeTicketImageFile,
  validateTicketImageFile,
  type PendingTicketImage,
} from '@/utils/ticketImages'

let nextUid = 1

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

export function useTicketImageDraft() {
  const { t } = useI18n()
  const items = ref<PendingTicketImage[]>([])
  const error = ref('')

  let generation = 0
  let disposed = false

  const count = computed(() => items.value.length)
  const isFull = computed(() => items.value.length >= TICKET_LIMITS.maxImages)
  const maxSizeMb = Math.round(TICKET_LIMITS.maxImageBytes / (1024 * 1024))

  const clearError = () => {
    error.value = ''
  }

  const remove = (uid: string) => {
    const idx = items.value.findIndex((item) => item.uid === uid)
    if (idx === -1) return
    const [removed] = items.value.splice(idx, 1)
    if (removed) {
      revokeSafeObjectUrl(removed.previewUrl)
    }
    error.value = ''
  }

  const clear = () => {
    generation += 1
    for (const item of items.value) {
      revokeSafeObjectUrl(item.previewUrl)
    }
    items.value = []
    error.value = ''
  }

  const addFiles = async (rawFiles: File[] | FileList | null | undefined): Promise<number> => {
    if (!rawFiles || rawFiles.length === 0) return 0
    const list = Array.from(rawFiles)
    if (list.length === 0) return 0

    const currentGen = generation
    error.value = ''
    let addedCount = 0
    const errors: string[] = []

    for (const file of list) {
      if (disposed || currentGen !== generation) {
        return addedCount
      }
      if (items.value.length >= TICKET_LIMITS.maxImages) {
        errors.push(t('tickets.validation.maxImagesExceeded', { max: TICKET_LIMITS.maxImages }))
        break
      }

      const result = await validateTicketImageFile(file)
      if (disposed || currentGen !== generation) {
        return addedCount
      }

      if (!result.ok) {
        const displayName = file.name?.trim() || 'image'
        if (result.reason === 'tooLarge') {
          errors.push(
            t('tickets.validation.imageTooLarge', { name: displayName, size: maxSizeMb })
          )
        } else if (result.reason === 'empty') {
          errors.push(t('tickets.validation.imageEmpty', { name: displayName }))
        } else {
          errors.push(t('tickets.validation.imageUnsupportedType', { name: displayName }))
        }
        continue
      }

      if (items.value.length >= TICKET_LIMITS.maxImages) {
        errors.push(t('tickets.validation.maxImagesExceeded', { max: TICKET_LIMITS.maxImages }))
        break
      }

      const normalized = normalizeTicketImageFile(file, result.detectedType)
      const previewUrl = createSafeObjectUrl(normalized)
      items.value.push({
        uid: `pending-img-${nextUid++}`,
        file: normalized,
        previewUrl,
        name: normalized.name,
        size: normalized.size,
        detectedType: result.detectedType,
      })
      addedCount += 1
    }

    if (errors.length > 0) {
      error.value = errors[0]
    }
    return addedCount
  }

  const getFiles = (): File[] => items.value.map((item) => item.file)

  onBeforeUnmount(() => {
    disposed = true
    clear()
  })

  return {
    items,
    count,
    isFull,
    error,
    addFiles,
    remove,
    clear,
    clearError,
    getFiles,
  }
}
