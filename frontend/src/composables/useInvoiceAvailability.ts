import { onBeforeUnmount, onMounted, ref } from 'vue'
import { invoiceAPI } from '@/api/invoice'

export function useInvoiceAvailability() {
  const invoiceEnabled = ref(false)
  let request: AbortController | undefined

  function disableInvoices() {
    request?.abort()
    invoiceEnabled.value = false
  }

  async function refreshInvoiceAvailability() {
    request?.abort()
    const current = new AbortController()
    request = current
    const availability = await invoiceAPI.availability(current.signal).catch(() => undefined)
    if (!current.signal.aborted) invoiceEnabled.value = availability?.enabled === true
  }

  function refreshWhenVisible() {
    if (document.visibilityState === 'visible') void refreshInvoiceAvailability()
  }

  onMounted(() => {
    void refreshInvoiceAvailability()
    document.addEventListener('visibilitychange', refreshWhenVisible)
  })
  onBeforeUnmount(() => {
    request?.abort()
    document.removeEventListener('visibilitychange', refreshWhenVisible)
  })

  return { invoiceEnabled, refreshInvoiceAvailability, disableInvoices }
}
