import { beforeEach, describe, it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import UpstreamBalanceCell from '../UpstreamBalanceCell.vue'
import UsageProgressBar from '../UsageProgressBar.vue'
import type { Account } from '@/types'
const mocks = vi.hoisted(() => ({ probe: vi.fn(), error: vi.fn() }))
vi.mock('@/api/admin/accounts', () => ({ probeUpstreamBalance: mocks.probe }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: mocks.error }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
 ...await importOriginal<typeof import('vue-i18n')>(),
 useI18n: () => ({ t: (key: string) => key, locale: { value: 'en-US' } }),
}))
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
  expect(wrapper.text()).toContain('OpenKodo Pro')
  expect(wrapper.get('[data-testid="upstream-balance-value"]').text()).toBe('USD 259.482529')
  expect(wrapper.get('[data-window="5h"]').text()).toContain('0.001896 / 50.00')
  expect(wrapper.get('[data-window="7d"]').text()).toContain('— / 100.00')
  const [fiveHour, sevenDay, month, accountBar, modelBar] = wrapper.findAllComponents(UsageProgressBar)
  expect(fiveHour.props('utilization')).toBeCloseTo(0.003792)
  expect(sevenDay.props('utilizationUnknown')).toBe(true)
  expect(month.props('utilization')).toBe(0)
  expect(month.props('utilizationUnknown')).toBe(false)
  expect(accountBar.props('utilization')).toBeCloseTo(100 * 3 / 140000)
  expect(modelBar.props('utilization')).toBeCloseTo(100 * 710 / 112800)
  expect(wrapper.get('[data-window="account"]').text()).toContain('3 / 140,000')
  expect(wrapper.get('[data-window="model"]').text()).toContain('710 / 112,800')
  expect(wrapper.get('[data-window="model"]').text()).toContain('deepseek-v4.1-flash-1017')
  expect(wrapper.findAll('time').map(el => el.attributes('datetime'))).toEqual([
    '2026-11-29T07:00:00Z', '2026-12-28T00:00:00Z', '2026-10-27T12:00:00Z',
  ])
  await wrapper.setProps({ account: { ...account(undefined, 'unauthorized'), openkodo_usage_eligible: true } })
  expect(wrapper.text()).toContain('upstreamBalance.unauthorized')
  expect(wrapper.find('[data-window="account"]').exists()).toBe(false)
  expect(wrapper.find('[data-window="model"]').exists()).toBe(false)
 })
 it('renders used percentages, release times and USD balance like the other usage windows', () => {
  const row = account(16.78)
  row.openkodo_usage_eligible = true
  row.extra!.upstream_billing_probe!.balance!.openkodo = {
    included_usd: 70, period_end: '2026-12-28T00:00:00Z',
    five_hour: { used_usd: 0, limit_usd: 10 },
    seven_day: { used_usd: 26, limit_usd: 50, releases_at: '2026-12-02T00:00:00Z' },
    requests: {},
  }
  const wrapper = mount(UpstreamBalanceCell, { props: { account: row, now } })
  const [fiveHour, sevenDay, month] = wrapper.findAllComponents(UsageProgressBar)
  expect(fiveHour.text()).toContain('0%')
  expect(fiveHour.props('resetsAt')).toBeUndefined()
  expect(sevenDay.text()).toContain('52%')
  expect(sevenDay.props('resetsAt')).toBe('2026-12-02T00:00:00Z')
  expect(month.text()).toContain('76%')
  expect(month.props('resetsAt')).toBe('2026-12-28T00:00:00Z')
  expect(wrapper.get('[data-testid="upstream-balance-value"]').text()).toBe('USD 16.78')
  expect(wrapper.findAll('button')).toHaveLength(1)
  expect(wrapper.find('details').exists()).toBe(false)
  expect(wrapper.get('[data-window="month"]').text()).toContain('53.22 / 70.00')
  expect(wrapper.find('[data-window="account"]').exists()).toBe(false)
 })
 it('keeps unqueried windows and zero caps unknown and refreshes all values in one request', async () => {
  const row = { ...account(), openkodo_usage_eligible: true }
  const wrapper = mount(UpstreamBalanceCell, { props: { account: row, now } })
  expect(wrapper.findAllComponents(UsageProgressBar).map(bar => bar.text())).toEqual([
    expect.stringContaining('—'), expect.stringContaining('—'), expect.stringContaining('—'),
  ])
  expect(mocks.probe).not.toHaveBeenCalled()
  const updated = account(0).extra!.upstream_billing_probe!
  updated.balance!.openkodo = {
    included_usd: 0, five_hour: { used_usd: 1, limit_usd: 0 }, seven_day: {}, requests: {},
  }
  mocks.probe.mockResolvedValue({ snapshot: updated })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(mocks.probe).toHaveBeenCalledTimes(1)
  expect(wrapper.emitted('updated')?.[0]).toEqual([updated])
  await wrapper.setProps({ account: { ...row, extra: { upstream_billing_probe: updated } } })
  expect(wrapper.findAllComponents(UsageProgressBar).every(bar => bar.props('utilizationUnknown'))).toBe(true)
  expect(wrapper.get('[data-testid="upstream-balance-value"]').text()).toBe('USD 0.00')
 })
 it('keeps partial request windows visible without inventing counts or utilization', () => {
  const row = account(0)
  row.openkodo_usage_eligible = true
  row.extra!.upstream_billing_probe!.balance!.openkodo = {
    five_hour: {}, seven_day: {},
    requests: { used: 0, limit: 0 }, model_window: { model: 'deepseek', limit: 80 },
  }
  const wrapper = mount(UpstreamBalanceCell, { props: { account: row, now } })
  const accountWindow = wrapper.get('[data-window="account"]')
  const modelWindow = wrapper.get('[data-window="model"]')
  expect(accountWindow.text()).toContain('0 / 0')
  expect(modelWindow.text()).toContain('— / 80')
  expect(accountWindow.getComponent(UsageProgressBar).props('utilizationUnknown')).toBe(true)
  expect(modelWindow.getComponent(UsageProgressBar).props('utilizationUnknown')).toBe(true)
 })
 it('does not expose queries for OAuth accounts', () => {
  const wrapper = mount(UpstreamBalanceCell, { props: { account: { ...account(), type: 'oauth' }, now } })
  expect(wrapper.find('button').exists()).toBe(false)
 })
})
