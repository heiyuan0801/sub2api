import { beforeEach, describe, it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import UpstreamBalanceCell from '../UpstreamBalanceCell.vue'
import type { Account } from '@/types'
const mocks = vi.hoisted(() => ({ probe: vi.fn(), error: vi.fn() }))
vi.mock('@/api/admin/accounts', () => ({ probeUpstreamBalance: mocks.probe }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: mocks.error }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: { value: 'en-US' } }) }))
const now = Date.parse('2026-10-27T12:00:00Z')
function account(amount?: number, status = 'ok', queried_at = '2026-10-27T12:00:00Z') {
 return { id: 1, type: 'apikey', extra: { upstream_billing_probe: { status: 'unqueried', balance: { amount, status, unit: 'USD', kind: 'wallet', queried_at } } } } as Account
}
beforeEach(() => vi.clearAllMocks())
describe('upstream balance', () => {
 it('distinguishes zero funds, missing data, failed queries and stale snapshots', async () => {
  const wrapper = mount(UpstreamBalanceCell, { props: { account: account(0), now } })
  expect(wrapper.get('[data-testid="upstream-balance-value"]').text()).toBe('$0.00')
  await wrapper.setProps({ account: account(undefined, 'failed') })
  expect(wrapper.get('[data-testid="upstream-balance-value"]').text()).toBe('—')
  expect(wrapper.text()).toContain('upstreamBalance.failed')
  await wrapper.setProps({ account: account(123.95, 'ok', '2026-10-27T10:00:00Z') })
  expect(wrapper.text()).toContain('$123.95')
  expect(wrapper.text()).toContain('upstreamBalance.stale')
 })
 it('queries only on demand, prevents duplicate clicks, and emits the returned snapshot', async () => {
  let resolve!: (value: unknown) => void
  mocks.probe.mockImplementation(() => new Promise(r => { resolve = r }))
  const wrapper = mount(UpstreamBalanceCell, { props: { account: account(), now } })
  expect(mocks.probe).not.toHaveBeenCalled()
  await wrapper.get('button').trigger('click')
  await wrapper.get('button').trigger('click')
  expect(mocks.probe).toHaveBeenCalledTimes(1)
  const snapshot = account(9.95).extra!.upstream_billing_probe
  resolve({ snapshot }); await flushPromises()
  expect(wrapper.emitted('updated')?.[0]).toEqual([snapshot])
 })
 it('shows OpenKodo account and model windows separately with microdollar precision', async () => {
  const row = account(259.482529)
  row.openkodo_usage_eligible = true
  row.extra!.upstream_billing_probe!.balance!.openkodo = {
    plan: 'Pro', included_usd: 250, period_end: '2026-12-28T00:00:00Z',
    five_hour: { used_usd: 0.001896, limit_usd: 50, releases_at: '2026-11-29T07:00:00Z' },
    seven_day: { limit_usd: 100 },
    requests: { used: 3, limit: 140000 },
    model_window: { model: 'deepseek-v4.1-flash-1017', used: 710, limit: 112800 },
  }
  const wrapper = mount(UpstreamBalanceCell, { props: { account: row, now } })
  expect(wrapper.text()).toContain('OpenKodo · Pro')
  expect(wrapper.text()).toContain('$259.482529')
  expect(wrapper.text()).toContain('$250.00')
  expect(wrapper.text()).toContain('$0.001896 / $50.00')
  expect(wrapper.text()).toContain('— / $100.00')
  expect(wrapper.get('details').text()).toContain('3 / 140,000')
  expect(wrapper.get('details').text()).toContain('710 / 112,800')
  expect(wrapper.get('details').text()).toContain('deepseek-v4.1-flash-1017')
  expect(wrapper.findAll('time').map(el => el.attributes('datetime'))).toEqual([
    '2026-11-29T07:00:00Z', '2026-12-28T00:00:00Z',
  ])
  await wrapper.setProps({ account: { ...account(undefined, 'unauthorized'), openkodo_usage_eligible: true } })
  expect(wrapper.text()).toContain('upstreamBalance.unauthorized')
  expect(wrapper.find('details').exists()).toBe(false)
 })
 it('does not expose queries for OAuth accounts', () => {
  const wrapper = mount(UpstreamBalanceCell, { props: { account: { ...account(), type: 'oauth' }, now } })
  expect(wrapper.find('button').exists()).toBe(false)
 })
})
