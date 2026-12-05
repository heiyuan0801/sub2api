import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import InvoiceList from '../InvoiceList.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import messages from '@/i18n/locales/en'
import type { InvoiceRequest } from '@/types/invoice'

const api = vi.hoisted(() => ({ list: vi.fn(), detail: vi.fn(), download: vi.fn(), act: vi.fn() }))
vi.mock('@/api/invoice', () => ({ invoiceAPI: api, adminInvoiceAPI: api }))

const record: InvoiceRequest = {
  id: 1, invoice_no: 'INV001', user_id: 1, status: 'COMPLETED', red_flush_status: 'NONE',
  downloadable: true, fee_deducted: true, fee_refunded: false, buyer_name: 'Example buyer',
  category: 'normal', seller: '', tax_rate: '3%', item_name: 'Consulting fee',
  order_count: 1, invoice_amount_cny: 500, upstream_fee_rate: 6, surcharge_fee_rate: 1,
  user_fee_rate: 7, cny_to_balance_rate: 0.2, fee_amount_cny: 35, fee_balance_amount: 7,
  created_at: '2026-12-05T00:00:00Z',
}

async function openRecord(value: InvoiceRequest, admin = false) {
  api.list.mockResolvedValue({ items: [value], total: 1 })
  api.detail.mockResolvedValue(value)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: messages } })
  const wrapper = mount(InvoiceList, {
    props: { focusId: value.id, admin },
    global: {
      plugins: [createPinia(), i18n],
      stubs: {
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
        DataTable: {
          props: ['data', 'columns', 'loading'],
          template: '<div v-for="row in data" :key="row.id"><slot name="cell-fee_balance_amount" :row="row" /><slot name="cell-actions" :row="row" /></div>',
        },
        TotpStepUpDialog: true,
        Pagination: true,
      },
    },
  })
  await flushPromises()
  return wrapper
}

afterEach(() => vi.resetAllMocks())

describe('invoice record actions', () => {
  it.each([false, true])('shows historical fee components in the list and detail only to admins (%s)', async admin => {
    const wrapper = await openRecord({ ...record, invoice_option_id: 'opaque-product-id', invoice_option_label: '' }, admin)
    expect(wrapper.text()).toContain('Total fee rate7%')
    expect(wrapper.text()).toContain('Fee in account balance$7.00')
    expect(wrapper.text().includes('6% + 1% = 7%')).toBe(admin)
    expect(wrapper.text().includes('Upstream service fee rate6%')).toBe(admin)
    expect(wrapper.text().includes('Platform surcharge1%')).toBe(admin)
    expect(wrapper.text().includes('opaque-product-id')).toBe(admin)
    wrapper.unmount()
  })

  it('offers only original downloads for v1 records in the list and detail', async () => {
    const wrapper = await openRecord({ ...record, invoice_option_id: 'A', invoice_option_label: 'Digital services' })
    expect(wrapper.text()).toContain('Digital services')
    expect(wrapper.text()).not.toContain('Download PDF')
    const original = wrapper.findAll('button').filter(button => button.text() === 'Download original')
    expect(original).toHaveLength(2)
    await original[0].trigger('click')
    expect(api.download).toHaveBeenCalledWith(1, 'INV001', 'original', expect.any(AbortSignal))
    wrapper.unmount()
  })

  it('retains legacy PDF downloads', async () => {
    const wrapper = await openRecord(record)
    const pdf = wrapper.findAll('button').filter(button => button.text() === 'Download PDF')
    expect(pdf).toHaveLength(2)
    await pdf[0].trigger('click')
    expect(api.download).toHaveBeenCalledWith(1, 'INV001', 'pdf', expect.any(AbortSignal))
    wrapper.unmount()
  })

  it.each([
    [{ status: 409, reason: 'PDF_UNAVAILABLE', message: 'Upstream PDF unavailable' }, 'A PDF is unavailable. Download the original invoice file.'],
    [{ status: 403, reason: 'FORBIDDEN', message: 'You do not have access to this invoice' }, 'You do not have access to this invoice'],
    [new Error('Network error. Please check your connection.'), 'Network error. Please check your connection.'],
  ])('preserves the specific error when a legacy PDF download fails', async (cause, expected) => {
    api.download.mockRejectedValueOnce(cause)
    const wrapper = await openRecord(record)
    const pdf = wrapper.findAll('button').findLast(button => button.text() === 'Download PDF')!
    await pdf.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(expected)
    expect(wrapper.text().includes('Download the original invoice file.')).toBe(expected.startsWith('A PDF is unavailable'))
    wrapper.unmount()
  })

  it('signals disabled customer access and aborts invoice work when a download is blocked', async () => {
    api.download.mockRejectedValueOnce({ status: 403, reason: 'INVOICE_DISABLED' })
    const wrapper = await openRecord(record)
    await wrapper.findAll('button').find(button => button.text() === 'Download PDF')!.trigger('click')
    await flushPromises()
    expect(wrapper.emitted('disabled')).toHaveLength(1)
    expect(api.download.mock.calls[0][3].aborted).toBe(true)
    expect(wrapper.text()).not.toContain('Download the original invoice file.')
    wrapper.unmount()
  })

  it('aborts an outstanding file download when the user tab is removed', async () => {
    let finishDownload!: () => void
    api.download.mockImplementationOnce(() => new Promise<void>(resolve => { finishDownload = resolve }))
    const wrapper = await openRecord(record)
    await wrapper.findAll('button').find(button => button.text() === 'Download PDF')!.trigger('click')
    const signal = api.download.mock.calls[0][3] as AbortSignal
    expect(signal.aborted).toBe(false)
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    finishDownload()
  })

  it('shows cancellation review feedback while allowing a status query', async () => {
    const wrapper = await openRecord({
      ...record, status: 'PENDING', invoice_option_id: 'A', application_no: 'A-100',
      cancel_review_status: 'DENIED', cancel_review_note: 'The invoice is already being prepared.',
    }, true)
    expect(wrapper.text()).toContain('The invoice is already being prepared.')
    expect(wrapper.text()).toContain('A-100')
    const actions = wrapper.findAll('button').map(button => button.text())
    expect(actions).toContain('Sync status')
    expect(actions).not.toContain('Request cancellation')
    wrapper.unmount()
  })

  it('shows provider cancellation as under review while the invoice is still active', async () => {
    const wrapper = await openRecord({
      ...record, invoice_option_id: 'A', status: 'PENDING', upstream_status: 'CANCELLED',
      cancel_pending: true, cancel_review_status: 'PENDING',
    }, true)
    expect(wrapper.text()).toContain('Cancellation under review')
    expect(wrapper.text()).not.toContain('Upstream statusCancelled')
    expect(wrapper.findAll('button').map(button => button.text())).not.toContain('Request cancellation')
    wrapper.unmount()
  })

  it('shows a confirmed provider failure as rejected', async () => {
    const wrapper = await openRecord({ ...record, status: 'REJECTED', upstream_status: 'FAILED_CONFIRMED' })
    expect(wrapper.text()).toContain('Rejected')
    expect(wrapper.text()).toContain('Issuance failure confirmed')
    expect(wrapper.findAll('button').map(button => button.text())).not.toContain('Sync status')
    wrapper.unmount()
  })

  it.each([
    ['CANCELLED', 'NONE'], ['REJECTED', 'NONE'], ['COMPLETED', 'COMPLETED'], ['COMPLETED', 'NONE'],
  ] as const)('hides user sync in terminal state %s (%s)', async (status, red_flush_status) => {
    const wrapper = await openRecord({ ...record, status, red_flush_status })
    expect(wrapper.findAll('button').map(button => button.text())).not.toContain('Sync status')
    wrapper.unmount()
  })

  it('lets admins sync a completed invoice to check for a reversal', async () => {
    const wrapper = await openRecord(record, true)
    expect(wrapper.findAll('button').map(button => button.text())).toContain('Sync status')
    wrapper.unmount()
  })

  const unknown: InvoiceRequest = {
    ...record, status: 'UNKNOWN', invoice_option_id: 'A', reviewed_at: '2026-12-05T00:01:00Z', reviewed_by: 9,
  }

  it('confirms an admin retry and obtains a step-up grant before retrying', async () => {
    api.act.mockRejectedValueOnce({ reason: 'STEP_UP_REQUIRED' })
      .mockResolvedValueOnce({ ...unknown, status: 'PENDING', upstream_invoice_id: 'p-1' })
    const wrapper = await openRecord(unknown, true)
    await wrapper.findAll('button').find(button => button.text() === 'Check and retry submission')!.trigger('click')
    expect(wrapper.text()).toContain('first checks the original order')
    expect(wrapper.text()).toContain('no additional fee')
    expect(wrapper.find('textarea').exists()).toBe(false)
    expect(api.act).not.toHaveBeenCalled()
    await wrapper.findAll('button').find(button => button.text() === 'Confirm')!.trigger('click')
    await flushPromises()
    expect(api.act).toHaveBeenCalledTimes(1)
    expect(api.act).toHaveBeenCalledWith(1, 'retry-submission', undefined)
    const controller = wrapper.getComponent(TotpStepUpDialog).props('controller')
    expect(controller.visible.value).toBe(true)
    controller.onVerified()
    await flushPromises()
    expect(api.act).toHaveBeenCalledTimes(2)
    expect(api.act).toHaveBeenLastCalledWith(1, 'retry-submission', undefined)
    wrapper.unmount()
  })

  it.each([
    [{ upstream_invoice_id: 'verified' }, true],
    [{ application_no: 'verified' }, true],
    [{ submitted_at: '2026-12-05T00:02:00Z' }, true],
    [{ reviewed_at: undefined }, true],
    [{ reviewed_by: undefined }, true],
    [{ fee_refunded: true }, true],
    [{ invoice_option_id: undefined }, true],
    [{}, false],
  ] as const)('hides submission retry when the actor or invoice is ineligible', async (fields, admin) => {
    const wrapper = await openRecord({ ...unknown, ...fields }, admin)
    expect(wrapper.findAll('button').map(button => button.text())).not.toContain('Check and retry submission')
    wrapper.unmount()
  })
})
