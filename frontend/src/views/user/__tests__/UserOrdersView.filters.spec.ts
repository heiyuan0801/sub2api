import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UserOrdersView from '../UserOrdersView.vue'
import Select from '@/components/common/Select.vue'
import Pagination from '@/components/common/Pagination.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import InvoiceList from '@/components/invoice/InvoiceList.vue'

const api = vi.hoisted(() => ({ getMyOrders: vi.fn(), getRefundEligibleProviders: vi.fn() }))
const invoices = vi.hoisted(() => ({ availability: vi.fn(), eligibility: vi.fn(), list: vi.fn() }))
vi.mock('@/api/payment', () => ({ paymentAPI: api }))
vi.mock('@/api/invoice', () => ({ invoiceAPI: invoices, adminInvoiceAPI: {} }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError: vi.fn() }),
  useAuthStore: () => ({ user: { id: 1 } })
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))
afterEach(() => {
  document.body.innerHTML = ''
})
enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.clearAllMocks()
  api.getMyOrders.mockResolvedValue({ data: { items: [], total: 100 } })
  api.getRefundEligibleProviders.mockResolvedValue({ data: { provider_instance_ids: [] } })
  invoices.availability.mockResolvedValue({ enabled: false })
  invoices.eligibility.mockResolvedValue({})
  invoices.list.mockResolvedValue({ items: [], total: 0 })
})

afterEach(() => vi.restoreAllMocks())

async function openOrders() {
  const wrapper = mount(UserOrdersView, {
    attachTo: document.body,
    global: { stubs: {
      AppLayout: { template: '<div><slot /></div>' },
      OrderTable: true, BaseDialog: true, Icon: true, Pagination: true, InvoiceList: true,
    } }
  })
  await flushPromises()
  wrapper.getComponent(Pagination).vm.$emit('update:page', 4)
  await flushPromises()
  return wrapper
}

describe('order status filtering', () => {
  it('loads the first page with the selected status', async () => {
    const wrapper = await openOrders()
    const select = wrapper.getComponent(Select)
    await select.get('.select-trigger').trigger('click')
    await flushPromises()
    const options = new DOMWrapper(document.body).findAll('.select-dropdown-portal [role="option"]')
    await options.find(option => option.text() === 'payment.status.pending')!.trigger('click')
    await flushPromises()
    expect(api.getMyOrders).toHaveBeenLastCalledWith({ page: 1, page_size: 20, status: 'PENDING' })
    expect(wrapper.getComponent(Pagination).props('page')).toBe(1)
    expect(api.getMyOrders).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).not.toContain('invoice.myInvoices')
    expect(invoices.eligibility).not.toHaveBeenCalled()
    expect(invoices.list).not.toHaveBeenCalled()
  })

  it('keeps the current page on manual refresh', async () => {
    const wrapper = await openOrders()
    await wrapper.get('[title="common.refresh"]').trigger('click')
    await flushPromises()
    expect(api.getMyOrders).toHaveBeenLastCalledWith({ page: 4, page_size: 20, status: undefined })
  })
})

describe('customer invoice visibility', () => {
  it('hides invoice history with applications disabled even if an older API reports records', async () => {
    invoices.availability.mockResolvedValue({ enabled: false, has_invoices: true })
    const wrapper = await openOrders()
    expect(wrapper.getComponent(OrderTable).props('showInvoice')).toBe(false)
    expect(wrapper.text()).not.toContain('invoice.myInvoices')
    expect(wrapper.findComponent(InvoiceList).exists()).toBe(false)
    expect(invoices.eligibility).not.toHaveBeenCalled()
    expect(invoices.list).not.toHaveBeenCalled()
  })

  it('keeps invoices hidden when the availability request fails', async () => {
    invoices.availability.mockRejectedValue(new Error('Availability unavailable'))
    invoices.list.mockResolvedValue({ items: [{ id: 7 }], total: 1 })
    const wrapper = await openOrders()
    expect(invoices.list).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('invoice.myInvoices')
    expect(wrapper.getComponent(OrderTable).props('showInvoice')).toBe(false)
  })

  it('keeps invoice history accessible when eligibility fails', async () => {
    invoices.availability.mockResolvedValue({ enabled: true })
    invoices.eligibility.mockRejectedValue(new Error('Eligibility unavailable'))
    api.getMyOrders.mockResolvedValue({ data: { items: [{ id: 31 }], total: 100 } })
    const wrapper = await openOrders()
    expect(wrapper.text()).toContain('Eligibility unavailable')
    await wrapper.findAll('[role="tab"]').find(tab => tab.text() === 'invoice.myInvoices')!.trigger('mousedown', { button: 0 })
    expect(wrapper.findComponent(InvoiceList).exists()).toBe(true)
  })

  it('closes already-open invoice history when a newer check reports disabled', async () => {
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    invoices.availability.mockResolvedValueOnce({ enabled: true })
    const wrapper = await openOrders()
    await wrapper.findAll('[role="tab"]').find(tab => tab.text() === 'invoice.myInvoices')!.trigger('mousedown', { button: 0 })
    expect(wrapper.findComponent(InvoiceList).exists()).toBe(true)

    let resolveOld!: (availability: { enabled: boolean }) => void
    invoices.availability.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve }))
    document.dispatchEvent(new Event('visibilitychange'))
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(wrapper.findComponent(InvoiceList).exists()).toBe(false)
    expect(wrapper.getComponent(OrderTable).props('showInvoice')).toBe(false)

    resolveOld({ enabled: true })
    await flushPromises()
    expect(wrapper.text()).not.toContain('invoice.myInvoices')
  })
})
