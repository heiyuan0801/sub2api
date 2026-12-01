import { apiClient } from './client'

export type SupportTicketStatus = 'open' | 'answered' | 'closed'
export type SupportTicketMessageRole = 'user' | 'staff'

export interface SupportTicketAttachment {
  id: number
  file_name: string
  content_type: string
  size: number
  width?: number
  height?: number
}

export interface SupportTicket {
  id: number
  user_id: number
  subject: string
  request_id: string
  status: SupportTicketStatus
  created_at: string
  updated_at: string
}

export interface SupportTicketMessage {
  id: number
  role: SupportTicketMessageRole
  body: string
  created_at: string
  attachments?: SupportTicketAttachment[]
}

export interface SupportTicketDetailResponse {
  ticket: SupportTicket
  messages: SupportTicketMessage[]
}

export interface SupportTicketListResponse {
  items: SupportTicket[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface SupportTicketListParams {
  page?: number
  page_size?: number
  status?: SupportTicketStatus | ''
}

export interface CreateSupportTicketPayload {
  subject: string
  body?: string
  request_id?: string
  images?: File[]
}

export interface TicketReplyPayload {
  body?: string
  images?: File[]
}

export const TICKET_LIMITS = {
  subjectMax: 160,
  bodyMax: 6000,
  requestIdMax: 128,
  maxImages: 4,
  maxImageBytes: 5 * 1024 * 1024,
} as const

export const TICKET_ALLOWED_IMAGE_TYPES = [
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/gif',
] as const

export const TICKET_IMAGE_ACCEPT = TICKET_ALLOWED_IMAGE_TYPES.join(',')

// Passing Content-Type: false removes apiClient's default application/json header
// without sending a boundary-less multipart/form-data header, so the browser XHR/fetch
// sets the proper multipart/form-data; boundary=... header automatically.
const MULTIPART_REQUEST_CONFIG = {
  headers: {
    'Content-Type': false,
  },
} as const

function buildListParams(params?: SupportTicketListParams): Record<string, string | number> {
  const query: Record<string, string | number> = {
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 20,
  }
  if (params?.status) {
    query.status = params.status
  }
  return query
}

function normalizeReplyInput(input: string | TicketReplyPayload): { body: string; images: File[] } {
  if (typeof input === 'string') {
    return { body: input.trim() ? input : '', images: [] }
  }
  const rawBody = input.body ?? ''
  return {
    body: rawBody.trim() ? rawBody : '',
    images: (input.images ?? []).filter((file): file is File => Boolean(file)),
  }
}

function appendImagesToFormData(form: FormData, images: File[]): void {
  for (const file of images) {
    form.append('images', file, file.name || 'image')
  }
}

export function extractTicketErrorMessage(error: unknown, fallback: string): string {
  if (!error || typeof error !== 'object') return fallback
  const err = error as {
    message?: unknown
    detail?: unknown
    response?: { data?: { message?: unknown; detail?: unknown; error?: unknown } }
  }
  const candidates = [
    err.response?.data?.message,
    err.response?.data?.detail,
    err.response?.data?.error,
    err.detail,
    err.message,
  ]
  for (const candidate of candidates) {
    if (typeof candidate === 'string' && candidate.trim().length > 0) {
      return candidate.trim()
    }
  }
  return fallback
}

export const userTicketsAPI = {
  async list(params?: SupportTicketListParams): Promise<SupportTicketListResponse> {
    const { data } = await apiClient.get<SupportTicketListResponse>('/support/tickets', {
      params: buildListParams(params),
    })
    return data
  },

  async create(payload: CreateSupportTicketPayload): Promise<SupportTicketDetailResponse> {
    const subject = payload.subject.trim()
    const rawBody = payload.body ?? ''
    const body = rawBody.trim() ? rawBody : ''
    const trimmedRequestId = payload.request_id?.trim() ?? ''
    const images = (payload.images ?? []).filter((file): file is File => Boolean(file))

    if (images.length > 0) {
      const form = new FormData()
      form.append('subject', subject)
      if (body) {
        form.append('body', body)
      }
      if (trimmedRequestId) {
        form.append('request_id', trimmedRequestId)
      }
      appendImagesToFormData(form, images)
      const { data } = await apiClient.post<SupportTicketDetailResponse>(
        '/support/tickets',
        form,
        MULTIPART_REQUEST_CONFIG
      )
      return data
    }

    const jsonBody: { subject: string; body: string; request_id?: string } = {
      subject,
      body,
    }
    if (trimmedRequestId) {
      jsonBody.request_id = trimmedRequestId
    }
    const { data } = await apiClient.post<SupportTicketDetailResponse>('/support/tickets', jsonBody)
    return data
  },

  async getById(id: number): Promise<SupportTicketDetailResponse> {
    const { data } = await apiClient.get<SupportTicketDetailResponse>(`/support/tickets/${id}`)
    return data
  },

  async reply(id: number, input: string | TicketReplyPayload): Promise<SupportTicketDetailResponse> {
    const { body, images } = normalizeReplyInput(input)
    if (images.length > 0) {
      const form = new FormData()
      if (body) {
        form.append('body', body)
      }
      appendImagesToFormData(form, images)
      const { data } = await apiClient.post<SupportTicketDetailResponse>(
        `/support/tickets/${id}/messages`,
        form,
        MULTIPART_REQUEST_CONFIG
      )
      return data
    }

    const { data } = await apiClient.post<SupportTicketDetailResponse>(
      `/support/tickets/${id}/messages`,
      { body }
    )
    return data
  },

  async close(id: number): Promise<SupportTicketDetailResponse> {
    const { data } = await apiClient.post<SupportTicketDetailResponse>(
      `/support/tickets/${id}/close`,
      {}
    )
    return data
  },

  async getAttachment(ticketId: number, attachmentId: number, signal?: AbortSignal): Promise<Blob> {
    const { data } = await apiClient.get<Blob>(
      `/support/tickets/${ticketId}/attachments/${attachmentId}`,
      { responseType: 'blob', signal }
    )
    return data
  },
}

export const adminTicketsAPI = {
  async list(params?: SupportTicketListParams): Promise<SupportTicketListResponse> {
    const { data } = await apiClient.get<SupportTicketListResponse>('/admin/support/tickets', {
      params: buildListParams(params),
    })
    return data
  },

  async getById(id: number): Promise<SupportTicketDetailResponse> {
    const { data } = await apiClient.get<SupportTicketDetailResponse>(`/admin/support/tickets/${id}`)
    return data
  },

  async reply(id: number, input: string | TicketReplyPayload): Promise<SupportTicketDetailResponse> {
    const { body, images } = normalizeReplyInput(input)
    if (images.length > 0) {
      const form = new FormData()
      if (body) {
        form.append('body', body)
      }
      appendImagesToFormData(form, images)
      const { data } = await apiClient.post<SupportTicketDetailResponse>(
        `/admin/support/tickets/${id}/messages`,
        form,
        MULTIPART_REQUEST_CONFIG
      )
      return data
    }

    const { data } = await apiClient.post<SupportTicketDetailResponse>(
      `/admin/support/tickets/${id}/messages`,
      { body }
    )
    return data
  },

  async close(id: number): Promise<SupportTicketDetailResponse> {
    const { data } = await apiClient.post<SupportTicketDetailResponse>(
      `/admin/support/tickets/${id}/close`,
      {}
    )
    return data
  },

  async getAttachment(ticketId: number, attachmentId: number, signal?: AbortSignal): Promise<Blob> {
    const { data } = await apiClient.get<Blob>(
      `/admin/support/tickets/${ticketId}/attachments/${attachmentId}`,
      { responseType: 'blob', signal }
    )
    return data
  },
}
