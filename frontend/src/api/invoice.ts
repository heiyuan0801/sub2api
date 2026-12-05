import { saveAs } from 'file-saver'
import { apiClient } from './client'
import type {
  InvoiceAdminAction, InvoiceAvailability, InvoiceConfig, InvoiceConfigUpdate, InvoiceCreateInput, InvoiceDownloadFormat, InvoiceEligibility,
  InvoiceListParams, InvoiceOptions, InvoicePreview, InvoicePreviewInput, InvoiceProviderStatus,
  InvoiceRequest, InvoiceSummary,
} from '@/types/invoice'

const userBase = '/payment/invoices'
const adminBase = '/admin/payment/invoices'

interface InvoicePage {
  items: InvoiceRequest[]
  total: number
}

function list(base: string, params: InvoiceListParams, signal?: AbortSignal) {
  return apiClient.get<InvoicePage>(base, { params, signal }).then(response => response.data)
}

function detail(base: string, id: number, signal?: AbortSignal) {
  return apiClient.get<InvoiceRequest>(`${base}/${id}`, { signal }).then(response => response.data)
}

async function download(base: string, id: number, invoiceNo: string, format: InvoiceDownloadFormat, signal?: AbortSignal) {
  const { data, headers } = await apiClient.get<Blob>(`${base}/${id}/download`, {
    params: { format },
    responseType: 'blob',
    signal,
  })
  if (signal?.aborted) return
  const disposition = String(headers['content-disposition'] ?? '')
  const filename = disposition.match(/filename="?([^";\r\n]+)"?/i)?.[1]?.trim()
  saveAs(data, filename || `${invoiceNo}${format === 'pdf' ? '.pdf' : ''}`)
}

export const invoiceAPI = {
  availability: (signal?: AbortSignal) => apiClient.get<InvoiceAvailability>(`${userBase}/availability`, { signal }).then(response => response.data),
  options: (signal?: AbortSignal) => apiClient.get<InvoiceOptions>(`${userBase}/options`, { signal }).then(response => response.data),
  eligibility: (ids: number[], signal?: AbortSignal) =>
    apiClient.post<InvoiceEligibility>(`${userBase}/eligibility`, { payment_order_ids: ids }, { signal })
      .then(response => response.data),
  preview: (input: InvoicePreviewInput, signal?: AbortSignal) =>
    apiClient.post<InvoicePreview>(`${userBase}/preview`, input, { signal }).then(response => response.data),
  create: (input: InvoiceCreateInput, key: string, signal?: AbortSignal) =>
    apiClient.post<InvoiceRequest | { invoice: InvoiceRequest }>(userBase, input, { signal, headers: { 'Idempotency-Key': key } })
      .then(({ data }) => 'invoice' in data ? data.invoice : data),
  list: (params: InvoiceListParams, signal?: AbortSignal) => list(userBase, params, signal),
  detail: (id: number, signal?: AbortSignal) => detail(userBase, id, signal),
  sync: (id: number, signal?: AbortSignal) => apiClient.post<InvoiceRequest>(`${userBase}/${id}/sync`, undefined, { signal }).then(response => response.data),
  download: (id: number, invoiceNo: string, format: InvoiceDownloadFormat, signal?: AbortSignal) => download(userBase, id, invoiceNo, format, signal),
}

export const adminInvoiceAPI = {
  list: (params: InvoiceListParams, signal?: AbortSignal) => list(adminBase, params, signal),
  detail: (id: number, signal?: AbortSignal) => detail(adminBase, id, signal),
  download: (id: number, invoiceNo: string, format: InvoiceDownloadFormat, signal?: AbortSignal) => download(adminBase, id, invoiceNo, format, signal),
  act: (id: number, action: InvoiceAdminAction, reason?: string) =>
    apiClient.post<InvoiceRequest>(`${adminBase}/${id}/${action}`, reason ? { reason } : undefined)
      .then(response => response.data),
  summary: (refresh = false) => apiClient.get<InvoiceSummary>(`${adminBase}/summary`, { params: { refresh } }).then(response => response.data),
  config: () => apiClient.get<InvoiceConfig>(`${adminBase}/config`).then(response => response.data),
  updateConfig: (input: InvoiceConfigUpdate) =>
    apiClient.put<InvoiceConfig>(`${adminBase}/config`, input).then(response => response.data),
  testConfig: () => apiClient.post<InvoiceProviderStatus>(`${adminBase}/config/test`).then(response => response.data),
  registerWebhook: (url: string, enabled: boolean) =>
    apiClient.put<InvoiceConfig>(`${adminBase}/config/webhook`, { url, enabled }).then(response => response.data),
  testWebhook: () => apiClient.post(`${adminBase}/config/webhook/test`).then(response => response.data),
}
