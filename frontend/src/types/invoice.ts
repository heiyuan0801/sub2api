export const invoiceStatuses = [
  'PENDING_REVIEW', 'SUBMITTING', 'QUEUED', 'PENDING', 'UNKNOWN',
  'COMPLETED', 'REJECTED', 'CANCELLED'
] as const

export type InvoiceStatus = typeof invoiceStatuses[number]
export type InvoiceNumber = number | string
export type InvoiceDownloadFormat = 'pdf' | 'original'
export type InvoiceProtocol = 'open_v1' | 'open_v2'
export type InvoiceAdminAction = 'approve' | 'reject' | 'sync' | 'cancel' | 'retry-submission'

export interface InvoiceAvailability {
  enabled: boolean
}

export interface OrderInvoiceSummary {
  invoice_request_id: number
  invoice_no: string
  status: InvoiceStatus
  red_flush_status: string
  downloadable: boolean
}

export type InvoiceEligibility = Record<number, { eligible: boolean; invoice?: OrderInvoiceSummary }>

export interface InvoiceOrder {
  payment_order_id: number
  order_out_trade_no: string
  order_type: string
  order_pay_amount_cny: InvoiceNumber
  order_credited_amount: InvoiceNumber
}

export interface InvoicePreview {
  invoice_option_id?: string
  receipt_amount_cent?: string
  quote_fingerprint?: string
  order_count: number
  invoice_amount_cny: InvoiceNumber
  user_fee_rate: InvoiceNumber
  cny_to_balance_rate: InvoiceNumber
  fee_amount_cny: InvoiceNumber
  fee_balance_amount: InvoiceNumber
  user_balance: InvoiceNumber
  unsettled_balance: InvoiceNumber
  available_balance: InvoiceNumber
  remaining_balance: InvoiceNumber
  sufficient_balance: boolean
}

export interface InvoiceRequest extends Pick<InvoicePreview,
  'invoice_option_id' | 'order_count' | 'invoice_amount_cny' |
  'user_fee_rate' | 'cny_to_balance_rate' | 'fee_amount_cny' | 'fee_balance_amount'> {
  id: number
  invoice_no: string
  user_id: number
  user_email?: string
  status: InvoiceStatus
  upstream_invoice_id?: string
  application_no?: string
  invoice_option_label?: string
  category_name?: string
  upstream_origin?: string
  upstream_fee_rate?: InvoiceNumber
  surcharge_fee_rate?: InvoiceNumber
  upstream_charge_cny?: InvoiceNumber
  fee_ledger_id?: number
  refund_ledger_id?: number
  upstream_status?: string
  red_flush_status: string
  cancel_pending?: boolean
  cancel_sync_required?: boolean
  cancel_review_status?: string
  cancel_review_note?: string
  downloadable: boolean
  fee_deducted: boolean
  fee_refunded: boolean
  fee_refunded_at?: string
  fee_refund_reason?: string
  buyer_name: string
  buyer_tax_id?: string
  category: string
  seller: string
  tax_rate: string
  item_name: string
  specification?: string
  unit?: string
  remark?: string
  reviewed_by?: number
  reviewed_at?: string
  reject_reason?: string
  submitted_at?: string
  completed_at?: string
  last_error?: string
  last_synced_at?: string
  last_webhook_sequence?: number
  upstream_snapshot?: unknown
  orders?: InvoiceOrder[]
  audits?: { actor_id?: number; action: string; detail?: string; created_at: string }[]
  created_at: string
}

export interface InvoiceProduct {
  invoice_option_id: string
  label: string
  company_name_required: boolean
  invoice_category: 'normal' | 'special'
  category_name: string
  tax_rate_bps: number
  user_fee_rate_bps: number
  min_amount_cent?: string
  max_amount_cent?: string
  allowed_invoice_items?: string[] | null
  allow_custom_invoice_item: boolean
  issuance_timing?: string
}

export interface InvoiceOptions {
  enabled: boolean
  agreement_version: string
  protocol?: InvoiceProtocol
  products?: InvoiceProduct[] | null
  user_rates?: Record<string, InvoiceNumber>
  tax_rates?: Record<string, string[]>
  default_item: string
  processing_days: string | number
  cny_to_balance_rate: InvoiceNumber
  min_amount_cny: InvoiceNumber
}

export interface InvoicePreviewInput {
  payment_order_ids: number[]
  invoice_option_id?: string
  item_name?: string
  category?: string
  seller?: string
  tax_rate?: string
}

export interface InvoiceCreateInput extends InvoicePreviewInput {
  agreement_version: string
  quote_fingerprint?: string
  buyer_name: string
  buyer_tax_id: string
  item_name: string
  specification: string
  unit: string
  remark: string
}

export interface InvoiceListParams {
  page: number
  page_size: number
  status?: InvoiceStatus
  upstream_status?: string
  category?: string
  search?: string
  user_id?: number
  downloadable?: boolean
  from?: string
  to?: string
  order_no?: string
}

export interface InvoiceConfig {
  invoice_enabled: boolean
  invoice_api_base_url: string
  invoice_protocol?: InvoiceProtocol
  invoice_has_api_key: boolean
  invoice_fee_surcharge_percent: string
  invoice_cny_to_balance_rate: string
  invoice_default_item: string
  invoice_min_amount_cny: string
  invoice_webhook_url: string
  invoice_has_webhook_secret: boolean
  invoice_webhook_enabled?: boolean
}

export type InvoiceConfigUpdate = Partial<Omit<InvoiceConfig, 'invoice_protocol' | 'invoice_has_api_key' | 'invoice_has_webhook_secret'>> & {
  invoice_api_key?: string
  invoice_webhook_secret?: string
}

export interface InvoiceProviderStatus {
  protocol?: InvoiceProtocol
  options?: {
    products?: { id: string; label: string; customer_fee_rate_bps: number }[]
    rates?: Record<string, InvoiceNumber>
    tax_rates?: Record<string, string[]>
    processing_days?: string | number
  }
  balance?: {
    balance: InvoiceNumber
    currency: string
    reserved?: InvoiceNumber
    consumed?: InvoiceNumber
    total_received?: InvoiceNumber
    updated_at?: string
  }
  webhook_enabled?: boolean
  webhook?: {
    enabled: boolean
    url?: string
  }
}

export interface InvoiceSummary {
  protocol?: InvoiceProtocol
  pending_count: number
  approving_count: number
  completed_count: number
  rejected_cancelled_count: number
  refunded_count: number
  total_count: number
  retained_fee_balance: InvoiceNumber
  refunded_fee_balance: InvoiceNumber
  pending_fee_balance: InvoiceNumber
  last_synced_at?: string
  last_error?: string
  upstream_balance?: InvoiceProviderStatus['balance']
  upstream_error?: string
  options?: InvoiceProviderStatus['options']
  webhook_enabled?: boolean
}
