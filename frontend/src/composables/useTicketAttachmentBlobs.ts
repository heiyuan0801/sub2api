import { onBeforeUnmount, reactive } from 'vue'
import {
  adminTicketsAPI,
  userTicketsAPI,
  type SupportTicketAttachment,
} from '@/api/supportTickets'

export interface TicketBlobEntry {
  status: 'loading' | 'loaded' | 'error'
  url: string | null
}

function createSafeObjectUrl(blob: Blob): string {
  if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
    return URL.createObjectURL(blob)
  }
  return ''
}

function revokeSafeObjectUrl(url: string | null | undefined): void {
  if (url && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
    URL.revokeObjectURL(url)
  }
}

export function buildAttachmentCacheKey(
  mode: 'user' | 'admin',
  ticketId: number,
  attachmentId: number
): string {
  return `${mode}:${ticketId}:${attachmentId}`
}

export function useTicketAttachmentBlobs() {
  const entries = reactive<Record<string, TicketBlobEntry>>({})
  const controllers = new Map<string, AbortController>()
  let activeKeys = new Set<string>()
  let disposed = false

  const revokeEntry = (key: string) => {
    const controller = controllers.get(key)
    if (controller) {
      controller.abort()
      controllers.delete(key)
    }
    const existing = entries[key]
    if (existing?.url) {
      revokeSafeObjectUrl(existing.url)
    }
    delete entries[key]
  }

  const fetchOne = async (
    key: string,
    mode: 'user' | 'admin',
    ticketId: number,
    attachmentId: number
  ) => {
    if (disposed || !activeKeys.has(key)) return

    const prevController = controllers.get(key)
    if (prevController) {
      prevController.abort()
    }
    const controller = new AbortController()
    controllers.set(key, controller)
    entries[key] = { status: 'loading', url: null }

    try {
      const api = mode === 'admin' ? adminTicketsAPI : userTicketsAPI
      const blob = await api.getAttachment(ticketId, attachmentId, controller.signal)
      if (disposed || controller.signal.aborted || !activeKeys.has(key)) {
        return
      }
      const objectUrl = createSafeObjectUrl(blob)
      entries[key] = { status: 'loaded', url: objectUrl }
    } catch {
      if (disposed || controller.signal.aborted || !activeKeys.has(key)) {
        return
      }
      entries[key] = { status: 'error', url: null }
    } finally {
      if (controllers.get(key) === controller) {
        controllers.delete(key)
      }
    }
  }

  const syncAttachments = (
    mode: 'user' | 'admin',
    ticketId: number | null,
    attachments: SupportTicketAttachment[]
  ) => {
    const nextKeys = new Set<string>()
    const toFetch: Array<{ key: string; attachmentId: number }> = []

    if (ticketId !== null && ticketId > 0) {
      for (const att of attachments) {
        if (!att || typeof att.id !== 'number') continue
        const key = buildAttachmentCacheKey(mode, ticketId, att.id)
        if (!nextKeys.has(key)) {
          nextKeys.add(key)
          if (!entries[key]) {
            toFetch.push({ key, attachmentId: att.id })
          }
        }
      }
    }

    // Revoke any object URLs that are no longer part of the active ticket conversation
    for (const key of Object.keys(entries)) {
      if (!nextKeys.has(key)) {
        revokeEntry(key)
      }
    }
    for (const key of Array.from(controllers.keys())) {
      if (!nextKeys.has(key)) {
        revokeEntry(key)
      }
    }

    activeKeys = nextKeys

    if (ticketId !== null && ticketId > 0) {
      for (const item of toFetch) {
        void fetchOne(item.key, mode, ticketId, item.attachmentId)
      }
    }
  }

  const retry = (mode: 'user' | 'admin', ticketId: number, attachmentId: number) => {
    const key = buildAttachmentCacheKey(mode, ticketId, attachmentId)
    if (!activeKeys.has(key)) return
    revokeEntry(key)
    void fetchOne(key, mode, ticketId, attachmentId)
  }

  const getEntry = (
    mode: 'user' | 'admin',
    ticketId: number,
    attachmentId: number
  ): TicketBlobEntry | undefined => {
    return entries[buildAttachmentCacheKey(mode, ticketId, attachmentId)]
  }

  const revokeAll = () => {
    activeKeys = new Set<string>()
    for (const key of Array.from(controllers.keys())) {
      revokeEntry(key)
    }
    for (const key of Object.keys(entries)) {
      revokeEntry(key)
    }
  }

  onBeforeUnmount(() => {
    disposed = true
    revokeAll()
  })

  return {
    entries,
    syncAttachments,
    retry,
    getEntry,
    revokeAll,
  }
}
