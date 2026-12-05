import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import ASwitch from '@arco-design/web-vue/es/switch'
import InvoiceSettingsSection from '../InvoiceSettingsSection.vue'
import messages from '@/i18n/locales/en'
import type { InvoiceConfig } from '@/types/invoice'

const api = vi.hoisted(() => ({ config: vi.fn(), updateConfig: vi.fn(), testConfig: vi.fn() }))
vi.mock('@/api/invoice', () => ({ adminInvoiceAPI: api }))

const baseURL = 'https://bill.aitokengw.com/api/v1/open/v1'
const config: InvoiceConfig = {
  invoice_enabled: false, invoice_api_base_url: '', invoice_has_api_key: false,
  invoice_fee_surcharge_percent: '1', invoice_cny_to_balance_rate: '0',
  invoice_default_item: 'Services', invoice_min_amount_cny: '0.01',
  invoice_webhook_url: '', invoice_has_webhook_secret: false,
}

async function openSettings(value: InvoiceConfig) {
  api.config.mockResolvedValue(value)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: messages } })
  const wrapper = mount(InvoiceSettingsSection, {
    global: {
      plugins: [createPinia(), i18n],
      stubs: { RouterLink: true, BaseDialog: true, TotpStepUpDialog: true },
    },
  })
  await flushPromises()
  return wrapper
}

afterEach(() => vi.resetAllMocks())

describe('invoice provider settings', () => {
  it('defaults an unconfigured provider to the OpenAPI v1 URL with query-based sync', async () => {
    const wrapper = await openSettings(config)
    api.updateConfig.mockResolvedValue({ ...config, invoice_api_base_url: baseURL, invoice_protocol: 'open_v1' })
    expect(wrapper.get(`input[placeholder="${baseURL}"]`).element.value).toBe(baseURL)
    expect(wrapper.text()).toContain('/invoice-options and /quota')
    expect(wrapper.text()).not.toContain('Webhook signing secret')
    await wrapper.findAll('button').find(button => button.text() === 'Save invoice settings')!.trigger('click')
    await flushPromises()
    expect(api.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ invoice_api_base_url: baseURL }))
    expect(api.updateConfig.mock.calls[0][0]).not.toHaveProperty('invoice_webhook_secret')
    wrapper.unmount()
  })

  it('explains customer visibility and guides first-time setup before enabling', async () => {
    const wrapper = await openSettings(config)
    const save = () => wrapper.findAll('button').find(button => button.text() === 'Save invoice settings')!
    expect(wrapper.text()).toContain('Turning it off hides invoice requests, history, and downloads from customers.')
    expect(wrapper.text()).toContain('Save this setting to apply it.')
    wrapper.getComponent(ASwitch).vm.$emit('update:modelValue', true)
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Enter the provider URL and API key before enabling customer invoicing.')
    expect(save().attributes('disabled')).toBeDefined()
    await wrapper.get('input[type="password"]').setValue('test-key')
    expect(save().attributes('disabled')).toBeUndefined()
    expect(wrapper.findAll('button').find(button => button.text() === 'Test saved upstream connection')!.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('lists active scope blockers without listing zero-count statuses', async () => {
    const wrapper = await openSettings({ ...config, invoice_api_base_url: baseURL, invoice_has_api_key: true })
    api.updateConfig.mockRejectedValue({ reason: 'INVOICE_SCOPE_LOCKED', metadata: { pending_review: '1', unsettled: '0', issued: '2' } })
    await wrapper.get(`input[placeholder="${baseURL}"]`).setValue('https://new.example/api/v1/open/v1')
    await wrapper.findAll('button').find(button => button.text() === 'Save invoice settings')!.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('original provider for downloads and reversal checks')
    expect(wrapper.text()).toContain('Awaiting review: 1')
    expect(wrapper.text()).toContain('Issued: 2')
    expect(wrapper.text()).not.toContain('In progress or awaiting reconciliation: 0')
    wrapper.unmount()
  })

  it('keeps the legacy webhook controls for a saved OpenAPI v2 endpoint', async () => {
    const wrapper = await openSettings({ ...config, invoice_api_base_url: 'https://legacy.example/api/v1', invoice_protocol: 'open_v2' })
    expect(wrapper.text()).toContain('Webhook signing secret')
    expect(wrapper.text()).not.toContain('/invoice-options and /quota')
    wrapper.unmount()
  })

  it('shows provider quota as separate major-currency amounts after a connection test', async () => {
    const wrapper = await openSettings({ ...config, invoice_api_base_url: baseURL, invoice_protocol: 'open_v1', invoice_has_api_key: true })
    api.testConfig.mockResolvedValue({
      protocol: 'open_v1', options: { products: [{ id: 'A', label: 'IT support', customer_fee_rate_bps: 650 }] },
      balance: { currency: 'CNY', balance: '50.00', reserved: '0.00', consumed: '25.00', total_received: '75.00' },
    })
    await wrapper.findAll('button').find(button => button.text() === 'Test saved upstream connection')!.trigger('click')
    await flushPromises()
    expect(api.testConfig).toHaveBeenCalledOnce()
    const quotaRows = wrapper.findAll('dl div').flatMap(row => row.find('dt').exists() ? [[row.get('dt').text(), row.get('dd').text()]] : [])
    expect(Object.fromEntries(quotaRows)).toEqual({
      'Upstream available quota': '¥50.00', 'Upstream reserved quota': '¥0.00',
      'Upstream consumed quota': '¥25.00', 'Total credited to upstream': '¥75.00',
      'Provider service fee by product': 'IT support · 6.5%',
    })
    wrapper.unmount()
  })
})
