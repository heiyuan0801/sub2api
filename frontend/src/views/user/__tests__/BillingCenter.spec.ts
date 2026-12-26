import { describe, expect, it, vi, afterEach } from 'vitest'
import { mount, flushPromises, enableAutoUnmount } from '@vue/test-utils'
import BillingCenter from '../BillingCenter.vue'

const m = vi.hoisted(() => ({ entries: vi.fn(), paid: false, checkout: vi.fn(), history: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' }, t: (s: string) => s }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot/></div>' } }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ cachedPublicSettings: { payment_enabled: m.paid } }),
  useAuthStore: () => ({ user: { balance: 12 }, refreshUser: async () => ({}) })
}))
vi.mock('@/api/operations', () => ({ ops: { entries: m.entries } }))
vi.mock('@/api/usage', () => ({
  usageAPI: {
    list: async () => ({ items: [], total: 0 }),
    getStats: async () => ({ total_requests: 3, total_actual_cost: 0.00123 })
  }
}))
vi.mock('@/api/redeem', () => ({ redeemAPI: { getHistory: vi.fn() } }))
vi.mock('@/api/invoice', () => ({ invoiceAPI: { availability: async () => ({ enabled: false }) } }))
vi.mock('@/api/payment', () => ({ paymentAPI: { getCheckoutInfo: m.checkout } }))
vi.mock('@/api/usdt', () => ({ usdtAPI: { history: m.history }, networks: { polygon: 'Polygon' } }))
const show = () => mount(BillingCenter, { global: { stubs: { RouterLink: true } } })
enableAutoUnmount(afterEach)
describe('billing center', () => {
  it('keeps corrections visible without payments, requesting only user evidence', async () => {
    m.paid = false
    m.entries.mockResolvedValue({
      data: [{ item: 'req', at: new Date().toISOString(), amount: '0.00500000' }]
    })
    const w = show()
    await flushPromises()
    expect(w.text()).toContain('$0.00123')
    expect(m.checkout).not.toHaveBeenCalled()
    await w
      .findAll('nav button')
      .find((b) => b.text() === '退差入账')!
      .trigger('click')
    await flushPromises()
    expect(m.entries).toHaveBeenCalledWith(false)
    expect(w.text()).toContain('+$0.00500000')
  })
  it('fetches USDT history on demand and never treats pending funds as credited', async () => {
    m.paid = true
    m.checkout.mockResolvedValue({ data: { usdt_direct: true } })
    m.history.mockResolvedValue({
      data: {
        deposits: [
          {
            chain: 'polygon',
            amount: '5',
            status: 'pending',
            tx_hash: 'tx',
            credited: 5,
            created_at: new Date().toISOString()
          }
        ]
      }
    })
    const w = show()
    await flushPromises()
    expect(m.history).not.toHaveBeenCalled()
    await w
      .findAll('nav button')
      .find((b) => b.text().includes('USDT'))!
      .trigger('click')
    await flushPromises()
    expect(w.text()).toContain('5 USDT')
    expect(w.text()).not.toContain('+$5')
  })
})
