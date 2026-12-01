import { TICKET_LIMITS, type TICKET_ALLOWED_IMAGE_TYPES } from '@/api/supportTickets'

export type AllowedTicketImageMime = (typeof TICKET_ALLOWED_IMAGE_TYPES)[number]

export type TicketImageValidationErrorCode = 'empty' | 'tooLarge' | 'unsupportedType'

export type TicketImageValidationResult =
  | { ok: true; detectedType: AllowedTicketImageMime }
  | { ok: false; reason: TicketImageValidationErrorCode }

export interface PendingTicketImage {
  uid: string
  file: File
  previewUrl: string
  name: string
  size: number
  detectedType: AllowedTicketImageMime
}

const MIME_EXTENSIONS: Record<AllowedTicketImageMime, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/webp': 'webp',
  'image/gif': 'gif',
}

/**
 * Inspects file header magic bytes to determine whether a binary payload is one of
 * the allowed image formats (PNG, JPEG, WebP, GIF). Never trusts file extension or MIME alone.
 */
export function detectImageMimeFromBytes(bytes: Uint8Array): AllowedTicketImageMime | null {
  // PNG: 89 50 4E 47 0D 0A 1A 0A
  if (
    bytes.length >= 8 &&
    bytes[0] === 0x89 &&
    bytes[1] === 0x50 &&
    bytes[2] === 0x4e &&
    bytes[3] === 0x47 &&
    bytes[4] === 0x0d &&
    bytes[5] === 0x0a &&
    bytes[6] === 0x1a &&
    bytes[7] === 0x0a
  ) {
    return 'image/png'
  }

  // JPEG: FF D8 FF
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'image/jpeg'
  }

  // GIF: GIF87a or GIF89a
  if (
    bytes.length >= 6 &&
    bytes[0] === 0x47 &&
    bytes[1] === 0x49 &&
    bytes[2] === 0x46 &&
    bytes[3] === 0x38 &&
    (bytes[4] === 0x37 || bytes[4] === 0x39) &&
    bytes[5] === 0x61
  ) {
    return 'image/gif'
  }

  // WebP: RIFF....WEBP
  if (
    bytes.length >= 12 &&
    bytes[0] === 0x52 &&
    bytes[1] === 0x49 &&
    bytes[2] === 0x46 &&
    bytes[3] === 0x46 &&
    bytes[8] === 0x57 &&
    bytes[9] === 0x45 &&
    bytes[10] === 0x42 &&
    bytes[11] === 0x50
  ) {
    return 'image/webp'
  }

  return null
}

export async function readFileHeaderBytes(blob: Blob, length = 16): Promise<Uint8Array> {
  const slice = blob.slice(0, length)
  if (typeof slice.arrayBuffer === 'function') {
    const buffer = await slice.arrayBuffer()
    return new Uint8Array(buffer)
  }
  if (typeof FileReader !== 'undefined') {
    return new Promise<Uint8Array>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => {
        if (reader.result instanceof ArrayBuffer) {
          resolve(new Uint8Array(reader.result))
        } else {
          resolve(new Uint8Array(0))
        }
      }
      reader.onerror = () => reject(reader.error ?? new Error('Failed to read file bytes'))
      reader.readAsArrayBuffer(slice)
    })
  }
  return new Uint8Array(0)
}

export async function validateTicketImageFile(file: File): Promise<TicketImageValidationResult> {
  if (!file || file.size <= 0) {
    return { ok: false, reason: 'empty' }
  }
  if (file.size > TICKET_LIMITS.maxImageBytes) {
    return { ok: false, reason: 'tooLarge' }
  }
  try {
    const bytes = await readFileHeaderBytes(file, 16)
    const detectedType = detectImageMimeFromBytes(bytes)
    if (!detectedType) {
      return { ok: false, reason: 'unsupportedType' }
    }
    return { ok: true, detectedType }
  } catch {
    return { ok: false, reason: 'unsupportedType' }
  }
}

export function normalizeTicketImageFile(file: File, detectedType: AllowedTicketImageMime): File {
  const trimmedName = file.name?.trim()
  if (trimmedName && file.type === detectedType) {
    return file
  }
  const ext = MIME_EXTENSIONS[detectedType]
  const fallbackName = trimmedName || `screenshot-${Date.now()}.${ext}`
  try {
    return new File([file], fallbackName, {
      type: detectedType,
      lastModified: file.lastModified || Date.now(),
    })
  } catch {
    return file
  }
}

export function extractClipboardImageFiles(clipboardData: DataTransfer | null | undefined): File[] {
  if (!clipboardData) return []
  const files: File[] = []

  if (clipboardData.items && clipboardData.items.length > 0) {
    for (let i = 0; i < clipboardData.items.length; i += 1) {
      const item = clipboardData.items[i]
      if (item && item.kind === 'file' && (!item.type || item.type.startsWith('image/'))) {
        const file = item.getAsFile()
        if (file) files.push(file)
      }
    }
  }

  if (files.length === 0 && clipboardData.files && clipboardData.files.length > 0) {
    for (let i = 0; i < clipboardData.files.length; i += 1) {
      const file = clipboardData.files[i]
      if (file && (!file.type || file.type.startsWith('image/'))) {
        files.push(file)
      }
    }
  }

  return files
}

export function formatTicketFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${Math.round(kb)} KB`
  return `${(kb / 1024).toFixed(1)} MB`
}
