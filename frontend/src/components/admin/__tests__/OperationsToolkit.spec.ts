import { describe, expect, it, vi, afterEach } from 'vitest'
import { mount, flushPromises, enableAutoUnmount } from '@vue/test-utils'
import type { AssetRow } from '@/api/admin/upstreamAssets'
import OperationsToolkit from '../OperationsToolkit.vue'
import ClientSetup from '@/components/common/ClientSetup.vue'
import type { ApiKey } from '@/types'

const mock = vi.hoisted(() => ({
  price: vi.fn(),
  balance: vi.fn(),
  test: vi.fn(),
  adjust: vi.fn(),
  set: vi.fn(),
  controls: vi.fn(),
  keys: vi.fn()
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' }, t: (k: string) => k }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('@/api/admin/upstreamAssets', () => ({ checkPrices: mock.price }))
vi.mock('@/api/admin/accounts', () => ({ probeUpstreamBalance: mock.balance, testAccountModel: mock.test }))
vi.mock('@/api/keys', () => ({ list: mock.keys }))
vi.mock('@/api/usage', () => ({ usageAPI: {} }))
vi.mock('@/api/client', () => ({ apiClient: { post: mock.adjust, get: mock.controls } }))
vi.mock('@/components/auth/TotpStepUpDialog.vue', () => ({ default: { template: '<div/>' } }))
const row = {
  id: 7,
  name: 'Demo',
  platform: 'openai',
  metrics: {},
  balance: { status: 'failed' }
} as unknown as AssetRow
const show = () =>
  mount(OperationsToolkit, { props: { snapshot: { at: '', groups: [row], accounts: [row] } } })
enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})
describe('operations toolkit', () => {
  it('does not probe on load. Compares only listed models with their rates', async () => {
    const w = show()
    expect(mock.test).not.toHaveBeenCalled()
    expect(mock.keys).not.toHaveBeenCalled()
    await w.findAll('button')[4].trigger('click')
    mock.price.mockResolvedValue({
      data: [{ model: 'text', input: 5, output: 15, rate: 0.1, time_rate: 2, status: 'configured' }]
    })
    await w.get('input').setValue('text')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toContain('1 / 3')
    expect(mock.price).toHaveBeenCalledWith(7, '')
  })
  it('invalidates the preview on edits and never applies without confirmation', async () => {
    const w = show()
    await w.findAll('button')[0].trigger('click')
    await w.get('select').setValue('7')
    const input = w.findAll('input')
    for (const [i, v] of ['text', '1', '2026-10-01T00:00', '2026-10-02T00:00', '0.1', 'correction'].entries())
      await input[i].setValue(v)
    mock.adjust.mockResolvedValue({
      data: { preview: 'hash', lines: [{ id: 1, refund: '1.00' }], total: '1.00' }
    })
    await w.get('fieldset button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('确认退回余额')
    vi.stubGlobal('confirm', () => false)
    await w.get('.btn-primary').trigger('click')
    expect(mock.adjust).toHaveBeenCalledTimes(1)
    await input[4].setValue('0.2')
    expect(w.text()).not.toContain('确认退回余额')
  })
  it('defaults to observation and requires explicit consent for recurring calls', async () => {
    mock.controls.mockResolvedValue({ data: { quality: [], alerts: [], events: [] } })
    const w = show()
    await w.findAll('button')[1].trigger('click')
    await flushPromises()
    expect((w.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    await w.get('select').setValue('7')
    await w.get('input:not([type])').setValue('text')
    vi.stubGlobal('confirm', () => false)
    await w.get('form').trigger('submit')
    expect(mock.adjust).not.toHaveBeenCalled()
  })
  it('uses key names in the launcher and never writes the key into examples', async () => {
    const key = { id: 15, name: 'Work', status: 'active', key: 'local-only-test-secret' } as ApiKey
    const w = mount(ClientSetup, { props: { keys: [key], settings: null } })
    await w.get('select').setValue('15')
    expect(w.text()).toContain('SUB2API_KEY')
    expect(w.html()).not.toContain(key.key)
    await w.findAll('button')[0].trigger('click')
    expect(w.emitted('magpie')?.[0][0]).toMatchObject({ id: 15 })
  })
})
