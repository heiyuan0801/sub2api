import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatPaymentAmount } from '@/components/payment/currency'
import type { InvoiceNumber, InvoiceRequest } from '@/types/invoice'

export function canDownloadInvoice(invoice: Pick<InvoiceRequest, 'status' | 'downloadable' | 'red_flush_status'>): boolean {
  return invoice.status === 'COMPLETED' && invoice.downloadable && invoice.red_flush_status !== 'COMPLETED'
}

export function useInvoicePresentation() {
  const { locale, t } = useI18n()
  const status = (value: string) => t(`invoice.statuses.${value}`, value)
  const balanceFormatter = computed(() => new Intl.NumberFormat(locale.value, {
    style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 2, maximumFractionDigits: 8,
  }))

  return {
    cny: (amount: InvoiceNumber) => formatPaymentAmount(Number(amount), 'CNY', locale.value),
    balance: (amount: InvoiceNumber) => balanceFormatter.value.format(Number(amount)),
    date: (value?: string) => value ? new Date(value).toLocaleString(locale.value) : '—',
    category: (value: string) => t(`invoice.categories.${value}`, value),
    seller: (value: string) => t(`invoice.sellers.${value}`, value),
    taxRate: (value: string) => value.toUpperCase() === 'EXEMPT' ? t('invoice.exempt') : value,
    status,
    upstreamStatus: (invoice: Pick<InvoiceRequest, 'upstream_status' | 'cancel_pending'>) => {
      const value = invoice.upstream_status
      if (!value) return undefined
      return status(invoice.cancel_pending && value === 'CANCELLED' ? 'CANCEL_PENDING' : value)
    },
  }
}
