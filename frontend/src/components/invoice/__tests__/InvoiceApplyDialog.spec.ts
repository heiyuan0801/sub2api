import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import InvoiceApplyDialog from '../InvoiceApplyDialog.vue'
import messages from '@/i18n/locales/en'
import type { InvoicePreview, InvoiceProduct } from '@/types/invoice'

const api = vi.hoisted(() => ({ options: vi.fn(), preview: vi.fn(), create: vi.fn() }))
vi.mock('@/api/invoice', () => ({ invoiceAPI: api }))
const agreementVersion = 'invoice-notice-v1'

const quote: InvoicePreview = {
  order_count: 2, invoice_amount_cny: 500,
  user_fee_rate: 7, cny_to_balance_rate: 0.2, fee_amount_cny: 35, fee_balance_amount: 7,
  user_balance: 20, unsettled_balance: 1, available_balance: 19, remaining_balance: 12,
  sufficient_balance: true,
}

const product: InvoiceProduct = {
  invoice_option_id: 'Office/2026-A', label: 'Consulting invoice', company_name_required: true,
  invoice_category: 'normal', category_name: 'Digital services', tax_rate_bps: 300, user_fee_rate_bps: 700,
  min_amount_cent: '1000', max_amount_cent: '60000', allowed_invoice_items: ['Consulting fee'],
  allow_custom_invoice_item: false,
}

const anotherProduct: InvoiceProduct = {
  ...product, invoice_option_id: 'Office/2026-B', label: 'IT support invoice', company_name_required: false,
  user_fee_rate_bps: 800, allowed_invoice_items: ['IT support'], allow_custom_invoice_item: true,
}

function mockQuote(selection: InvoiceProduct, changes: Partial<InvoicePreview> = {}): InvoicePreview {
  return { ...quote, invoice_option_id: selection.invoice_option_id, receipt_amount_cent: '50000', quote_fingerprint: `quote:${selection.invoice_option_id}`, ...changes }
}

async function openDialog(products?: InvoiceProduct[], acceptAgreement = false) {
  sessionStorage.clear()
  api.options.mockResolvedValue(products ? { enabled: true, protocol: 'open_v1', agreement_version: agreementVersion, products } : {
    enabled: true,
    agreement_version: agreementVersion,
    tax_rates: { default_normal: ['EXEMPT', '3%'] },
    user_rates: { EXEMPT: '7', '3%': '8' },
    default_item: 'Technical service fee',
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: messages } })
  const wrapper = mount(InvoiceApplyDialog, {
    props: { show: true, orderIds: [3, 2], selectedAmountCny: 499 },
    global: {
      plugins: [i18n],
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },

      },
    },
  })
  await flushPromises()
  if (!products) {
    const buyerField = wrapper.findAll('label').find(label => label.text() === 'Buyer name')!
    await buyerField.get('input').setValue('Test buyer')
  }
  if (acceptAgreement) await wrapper.get('input[type="checkbox"]').setValue(true)
  return wrapper
}

afterEach(() => {
  vi.resetAllMocks()
  vi.useRealTimers()
})

describe('invoice notice acceptance', () => {
  it('allows preview before consent and submits only after the checkbox is checked', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(quote)
    api.create.mockResolvedValue({ id: 7 })
    const wrapper = await openDialog()
    const consent = wrapper.get('input[type="checkbox"]')
    const submit = wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    expect(wrapper.text()).toContain('Invoice notice')
    expect(wrapper.text()).toContain('I have read and agree to the Invoice notice')
    expect((consent.element as HTMLInputElement).checked).toBe(false)
    await vi.advanceTimersByTimeAsync(220)
    expect(api.preview).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('Fee in CNY¥35.00')
    expect(submit.attributes('disabled')).toBeDefined()
    await submit.trigger('click')
    expect(api.create).not.toHaveBeenCalled()

    await consent.setValue(true)
    expect(submit.attributes('disabled')).toBeUndefined()
    await submit.trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ agreement_version: agreementVersion }), expect.any(String), expect.any(AbortSignal))
    wrapper.unmount()
  })

  it('requires fresh consent when the dialog is reopened', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(quote)
    const wrapper = await openDialog(undefined, true)
    await vi.advanceTimersByTimeAsync(220)
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(220)
    const consent = wrapper.get('input[type="checkbox"]')
    const submit = wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    expect((consent.element as HTMLInputElement).checked).toBe(false)
    expect(submit.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it.each([agreementVersion, 'invoice-notice-v2'])('reloads options and clears consent after an agreement error (%s)', async version => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(mockQuote(anotherProduct))
    api.create.mockRejectedValue({ status: 400, reason: 'INVOICE_AGREEMENT_REQUIRED' })
    const wrapper = await openDialog([anotherProduct], true)
    api.options.mockResolvedValueOnce({ enabled: true, protocol: 'open_v1', agreement_version: version, products: [anotherProduct] })
    await vi.advanceTimersByTimeAsync(220)
    const submit = wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    await submit.trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(220)
    expect(api.options).toHaveBeenCalledTimes(2)
    expect(api.preview).toHaveBeenCalledTimes(2)
    expect(submit.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('Read and accept the current invoice notice before submitting.')
    const consent = wrapper.find('input[type="checkbox"]')
    if (version === agreementVersion) {
      expect((consent.element as HTMLInputElement).checked).toBe(false)
    } else {
      expect(consent.exists()).toBe(false)
      expect(wrapper.text()).toContain('Reload the page to continue.')
    }
    wrapper.unmount()
  })
})

describe('invoice application preview', () => {
  it('blocks submission immediately when a fee option changes and ignores stale results', async () => {
    vi.useFakeTimers()
    let resolveFirst!: (result: InvoicePreview) => void
    api.preview.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
    api.preview.mockResolvedValueOnce({ ...quote, sufficient_balance: false })
    const wrapper = await openDialog(undefined, true)
    const submit = () => wrapper.findAll('button').find(button => button.text().includes('submit for review'))!

    await vi.advanceTimersByTimeAsync(220)
    expect(api.preview).toHaveBeenCalledWith(expect.objectContaining({ tax_rate: 'EXEMPT', payment_order_ids: [2, 3] }), expect.any(AbortSignal))
    wrapper.findAllComponents(Select)[2].vm.$emit('update:modelValue', '3%')
    await wrapper.vm.$nextTick()
    expect(submit().attributes('disabled')).toBeDefined()
    resolveFirst(quote)
    await flushPromises()
    expect(submit().attributes('disabled')).toBeDefined()

    await vi.advanceTimersByTimeAsync(220)
    expect(api.preview).toHaveBeenLastCalledWith(expect.objectContaining({ tax_rate: '3%' }), expect.any(AbortSignal))
    expect(wrapper.text()).toContain('Your available balance is too low')
    expect(api.create).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('reuses the same idempotency key after an ambiguous request failure', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(quote)
    api.create.mockRejectedValueOnce(new Error('Connection lost')).mockResolvedValueOnce({ id: 7 })
    const wrapper = await openDialog(undefined, true)
    const submit = () => wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    await vi.advanceTimersByTimeAsync(220)
    expect(submit().attributes('disabled')).toBeUndefined()

    await submit().trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(220)

    await submit().trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledTimes(2)
    expect(api.create.mock.calls[0][0]).toHaveProperty('agreement_version', agreementVersion)
    expect(api.create.mock.calls[1]).toEqual(api.create.mock.calls[0])
    expect(wrapper.emitted('submitted')).toHaveLength(1)
    wrapper.unmount()
  })

  it('keeps same-category products distinct and only submits the selected product quote and item', async () => {
    vi.useFakeTimers()
    let resolveFirst!: (result: InvoicePreview) => void
    api.preview.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct, { user_fee_rate: 8 }))
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct, { quote_fingerprint: 'custom-item-quote' }))
    api.create.mockResolvedValue({ id: 8 })
    const wrapper = await openDialog([product, anotherProduct], true)
    const submit = () => wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    const field = (text: string) => {
      const label = wrapper.findAll('label').find(value => value.text().startsWith(text))!
      const target = label.attributes('for')
      return target ? wrapper.get(`[id="${target}"]`) : label.get('input')
    }
    expect(wrapper.text()).toContain('Digital services')
    expect(wrapper.text()).not.toContain('Enter a custom item')
    await vi.advanceTimersByTimeAsync(220)
    expect(api.preview).toHaveBeenCalledWith({
      payment_order_ids: [2, 3], invoice_option_id: 'Office/2026-A', item_name: 'Consulting fee',
    }, expect.any(AbortSignal))

    wrapper.findAllComponents(Select)[0].vm.$emit('update:modelValue', anotherProduct.invoice_option_id)
    resolveFirst(mockQuote(product))
    await flushPromises()
    expect(submit().attributes('disabled')).toBeDefined()

    await vi.advanceTimersByTimeAsync(220)
    expect(api.preview).toHaveBeenLastCalledWith({
      payment_order_ids: [2, 3], invoice_option_id: 'Office/2026-B', item_name: 'IT support',
    }, expect.any(AbortSignal))
    expect(wrapper.text()).toContain('Total fee rate8%')
    expect(wrapper.text()).not.toContain('Upstream service fee rate')
    expect(wrapper.text()).not.toContain('Platform surcharge')
    expect(submit().attributes('disabled')).toBeUndefined()

    await field('Tax identification number').setValue('bad')
    expect(submit().attributes('disabled')).toBeDefined()
    await field('Tax identification number').setValue('abc123456789012')
    await wrapper.findAll('button').find(button => button.text() === 'Enter a custom item')!.trigger('click')
    expect(submit().attributes('disabled')).toBeDefined()
    await field('Invoice item').setValue('Onboarding')
    await vi.advanceTimersByTimeAsync(220)
    await submit().trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledWith({
      payment_order_ids: [2, 3], invoice_option_id: 'Office/2026-B', item_name: 'Onboarding',
      buyer_name: '', buyer_tax_id: 'ABC123456789012', specification: '', unit: '', remark: '',
      quote_fingerprint: 'custom-item-quote', agreement_version: agreementVersion,
    }, expect.any(String), expect.any(AbortSignal))
    wrapper.unmount()
  })

  it('opens both v1 dropdowns from one click and requotes the selected type and project', async () => {
    vi.useFakeTimers()
    const special: InvoiceProduct = {
      ...anotherProduct, invoice_category: 'special', user_fee_rate_bps: 825,
      allowed_invoice_items: ['IT support', 'Hosting'],
    }
    api.preview.mockResolvedValueOnce(mockQuote(special)).mockResolvedValueOnce(mockQuote(special, { fee_amount_cny: 42 }))
    const wrapper = await openDialog([product, special])
    expect(wrapper.get('output').text()).toBe('¥499.00')
    expect(wrapper.get('output').element.tagName).toBe('OUTPUT')
    const [type, item] = wrapper.findAllComponents(Select)
    expect(type.props('options')).toEqual([
      { value: product.invoice_option_id, label: 'Standard invoice · Consulting invoice · 7% total fee rate' },
      { value: special.invoice_option_id, label: 'Special invoice · IT support invoice · 8.25% total fee rate' },
    ])

    for (const [select, option] of [[type, 'Special invoice · IT support invoice · 8.25% total fee rate'], [item, 'Hosting']] as const) {
      const input = select.get('[role="combobox"]')
      expect(input.element.closest('label')).toBeNull()
      expect(wrapper.get(`label[for="${input.attributes('id')}"]`).exists()).toBe(true)
      await select.get('.select-trigger').trigger('click')
      await flushPromises()
      expect(input.attributes('aria-expanded')).toBe('true')
      const optionNode = Array.from(document.querySelectorAll<HTMLElement>('.arco-select-option'))
        .find(node => node.textContent?.trim() === option)
      expect(optionNode).toBeDefined()
      optionNode?.click()
      await vi.advanceTimersByTimeAsync(220)
    }

    expect(api.preview.mock.calls.map(([input]) => [input.invoice_option_id, input.item_name])).toEqual([
      [special.invoice_option_id, 'IT support'], [special.invoice_option_id, 'Hosting'],
    ])
    expect(wrapper.get('output').text()).toBe('¥500.00')
    expect(wrapper.text()).toContain('Fee in CNY¥42.00')
    wrapper.unmount()
  })

  it('keeps legacy type, seller and tax rate dropdowns outside implicit labels', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(quote)
    const wrapper = await openDialog()
    expect(wrapper.findAllComponents(Select)).toHaveLength(3)
    expect(wrapper.findAllComponents(Select)[2].props('options')).toEqual([
      { value: 'EXEMPT', label: 'Tax exempt · 7% total fee rate' },
      { value: '3%', label: '3% · 8% total fee rate' },
    ])
    for (const select of wrapper.findAllComponents(Select)) {
      const input = select.get('[role="combobox"]')
      expect(input.element.closest('label')).toBeNull()
      expect(wrapper.get(`label[for="${input.attributes('id')}"]`).exists()).toBe(true)
    }
    wrapper.unmount()
  })

  it('uses the invoice type and total fee when the provider label is empty', async () => {
    const wrapper = await openDialog([{ ...product, label: '' }])
    expect(wrapper.getComponent(Select).props('options')).toEqual([
      { value: product.invoice_option_id, label: 'Standard invoice · 7% total fee rate' },
    ])
    wrapper.unmount()
  })

  it('validates required buyer names and rejects quotes outside a product’s exact cent limits', async () => {
    vi.useFakeTimers()
    const capped = { ...product, max_amount_cent: '9007199254740990' }
    api.preview.mockResolvedValueOnce(mockQuote(capped, { receipt_amount_cent: '9007199254740991' }))
    api.preview.mockResolvedValueOnce(mockQuote(capped, { receipt_amount_cent: '9007199254740990' }))
    const wrapper = await openDialog([capped], true)
    const submit = () => wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    const buyer = wrapper.findAll('label').find(value => value.text().startsWith('Buyer name'))!.get('input')
    await buyer.setValue('Valid buyer')
    await vi.advanceTimersByTimeAsync(220)
    expect(wrapper.text()).toContain('outside the amount limits for this product')
    expect(submit().attributes('disabled')).toBeDefined()

    await wrapper.setProps({ orderIds: [2] })
    await buyer.setValue('X')
    await vi.advanceTimersByTimeAsync(220)
    expect(submit().attributes('disabled')).toBeDefined()
    await buyer.setValue('甲乙')
    expect(submit().attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('requires a valid tax ID for special v1 products', async () => {
    vi.useFakeTimers()
    const special: InvoiceProduct = { ...anotherProduct, invoice_category: 'special' }
    api.preview.mockResolvedValue(mockQuote(special))
    api.create.mockResolvedValue({ id: 8 })
    const wrapper = await openDialog([special], true)
    const taxId = wrapper.findAll('label').find(label => label.text().startsWith('Tax identification number'))!.get('input')
    const submit = wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    await vi.advanceTimersByTimeAsync(220)
    expect(taxId.attributes('aria-required')).toBe('true')
    expect(taxId.attributes('placeholder')).toBe('Required for special invoices')
    expect(submit.attributes('disabled')).toBeDefined()
    await taxId.setValue('abc123')
    expect(submit.attributes('disabled')).toBeDefined()
    await taxId.setValue('abc123456789012')
    expect(submit.attributes('disabled')).toBeUndefined()
    await submit.trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ buyer_tax_id: 'ABC123456789012' }), expect.any(String), expect.any(AbortSignal))
    wrapper.unmount()
  })

  it('can reconcile an ambiguous v1 submission when its orders are now occupied', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct)).mockRejectedValue({ reason: 'INVOICE_ORDER_OCCUPIED' })
    api.create.mockRejectedValueOnce({ status: 0, message: 'Connection lost' }).mockResolvedValueOnce({ id: 8 })
    const wrapper = await openDialog([anotherProduct], true)
    await vi.advanceTimersByTimeAsync(220)
    await wrapper.findAll('button').find(button => button.text().includes('submit for review'))!.trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(220)

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(220)
    const retryButton = wrapper.findAll('button').find(button => button.text() === 'Retry the previous submission')!
    expect(retryButton.attributes('disabled')).toBeDefined()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await retryButton.trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledTimes(2)
    expect(api.create.mock.calls[1]).toEqual(api.create.mock.calls[0])
    expect(wrapper.emitted('submitted')).toHaveLength(1)
    wrapper.unmount()
  })

  it('requires a new confirmation when the server declines a stale v1 quote', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct, { quote_fingerprint: 'stale' }))
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct, { quote_fingerprint: 'fresh', fee_amount_cny: 40 }))
    api.create.mockRejectedValueOnce({ status: 409, reason: 'INVOICE_OPTIONS_CHANGED' }).mockResolvedValueOnce({ id: 8 })
    const wrapper = await openDialog([anotherProduct], true)
    const submit = () => wrapper.findAll('button').find(button => button.text().includes('submit for review'))!
    await vi.advanceTimersByTimeAsync(220)
    await submit().trigger('click')
    await flushPromises()
    expect(submit().attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('Review the updated fee before submitting')
    await vi.advanceTimersByTimeAsync(220)

    expect(wrapper.text()).toContain('Fee in CNY¥40.00')
    expect(api.create).toHaveBeenCalledTimes(1)
    await submit().trigger('click')
    expect(api.create).toHaveBeenLastCalledWith(expect.objectContaining({ quote_fingerprint: 'fresh' }), api.create.mock.calls[0][1], expect.any(AbortSignal))
    await flushPromises()
    expect(wrapper.emitted('submitted')).toHaveLength(1)
    wrapper.unmount()
  })

  it('refreshes retired product choices and shows the replacement quote', async () => {
    vi.useFakeTimers()
    const replacement = { ...anotherProduct, invoice_option_id: 'Office/2026-C', label: 'Replacement product' }
    api.preview.mockResolvedValueOnce(mockQuote(anotherProduct))
    api.preview.mockResolvedValueOnce(mockQuote(replacement, { fee_amount_cny: 42 }))
    api.create.mockRejectedValueOnce({ status: 409, reason: 'INVOICE_PRODUCT_INACTIVE' })
    const wrapper = await openDialog([anotherProduct], true)
    api.options.mockResolvedValueOnce({ enabled: true, protocol: 'open_v1', agreement_version: agreementVersion, products: [replacement] })
    await vi.advanceTimersByTimeAsync(220)
    await wrapper.findAll('button').find(button => button.text().includes('submit for review'))!.trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(220)
    expect(api.options).toHaveBeenCalledTimes(2)
    expect(api.preview).toHaveBeenLastCalledWith(expect.objectContaining({ invoice_option_id: replacement.invoice_option_id }), expect.any(AbortSignal))
    expect(wrapper.text()).toContain('Replacement product')
    expect(wrapper.text()).toContain('Choose an available product and review the new fee.')
    expect(wrapper.text()).toContain('Fee in CNY¥42.00')
    expect(api.create).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('closes the application path if the server disables invoice submission', async () => {
    vi.useFakeTimers()
    api.preview.mockResolvedValue(mockQuote(anotherProduct))
    api.create.mockRejectedValue({ status: 403, reason: 'INVOICE_DISABLED' })
    const wrapper = await openDialog([anotherProduct], true)
    await vi.advanceTimersByTimeAsync(220)
    await wrapper.findAll('button').find(button => button.text().includes('submit for review'))!.trigger('click')
    await flushPromises()
    expect(wrapper.emitted('disabled')).toHaveLength(1)
    expect(wrapper.emitted('submitted')).toBeUndefined()
    wrapper.unmount()
    expect(api.create.mock.calls[0][2].aborted).toBe(true)
  })
})
