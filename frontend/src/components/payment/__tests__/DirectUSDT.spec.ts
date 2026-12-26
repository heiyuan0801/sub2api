import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import DirectUSDT from '../DirectUSDT.vue'
import DirectUSDTSettings from '@/components/admin/payment/DirectUSDTSettings.vue'

const mocks = vi.hoisted(() => ({
  post: vi.fn(), get: vi.fn(), put: vi.fn(), qr: vi.fn(), copy: vi.fn(), saved: vi.fn(),
}))
vi.mock('@/api/client', () => ({ apiClient: mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: mocks.copy }) }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showSuccess: mocks.saved }) }))
vi.mock('qrcode', () => ({ default: { toDataURL: mocks.qr } }))

const limits = { enabled: true, min_amount: 1, max_amount: 10000 }
const address = { ...limits, chains: [
  { chain: 'polygon', address: 'evm-test', tokens: ['USDT'] },
  { chain: 'solana', address: 'spl-test', tokens: ['USDT'] },
  { chain: 'base', address: 'usdc-only', tokens: ['USDC'] },
] }
const snapshot = { ...limits, chains: ['polygon', 'solana'], deposits: [] }
enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.useFakeTimers()
  vi.resetAllMocks()
  mocks.post.mockResolvedValueOnce({ data: address })
  mocks.get.mockResolvedValue({ data: snapshot })
  mocks.qr.mockImplementation(async (addr: string) => 'data:image/png,' + addr)
})
afterEach(() => { vi.useRealTimers() })

describe('Direct USDT', () => {
  it('encodes the wallet only, drops unavailable assets and verifies only the selected network', async () => {
    const wrapper = mount(DirectUSDT)
    await flushPromises()
    expect(mocks.post).toHaveBeenCalledWith('/payment/usdt/address')
    expect(mocks.qr).toHaveBeenCalledWith('evm-test', expect.any(Object))
    const chips = wrapper.findAll('[aria-pressed]')
    expect(chips).toHaveLength(2)
    await chips[1].trigger('click')
    await flushPromises()
    expect(wrapper.get('img[width]').attributes('src')).toContain('spl-test')
    await wrapper.get('[aria-label="usdt.copy"]').trigger('click')
    expect(mocks.copy).toHaveBeenCalledWith('spl-test')
    await wrapper.get('input').setValue('  MyTxHash  ')
    mocks.post.mockResolvedValueOnce({ data: { status: 'pending', confirmations: 1, required_confirmations: 5 } })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.post).toHaveBeenLastCalledWith('/payment/usdt/verify', { chain: 'solana', tx_hash: 'MyTxHash' }, expect.any(Object))
    expect(wrapper.text()).toContain('1/5')
    expect(wrapper.emitted('credited')).toBeUndefined()
    mocks.get.mockResolvedValue({ data: { ...snapshot, deposits: [
      { chain: 'solana', status: 'credited', amount: '2.259999', tx_hash: 'MyTxHash', credited: 2.25 },
    ] } })
    await vi.advanceTimersByTimeAsync(30000)
    await flushPromises()
    expect(wrapper.emitted('credited')).toHaveLength(1)
    expect(wrapper.text()).toContain('+$2.25')
    expect(wrapper.text()).not.toContain('usdt.waiting')
  })

  it.each(['network', 'limits', 'disabled'])('withdraws the current QR on policy change (%s)', async change => {
    const wrapper = mount(DirectUSDT)
    await flushPromises()
    expect(wrapper.text()).toContain('evm-test')
    if (change === 'disabled') mocks.get.mockRejectedValueOnce({ status: 403 })
    else mocks.get.mockResolvedValueOnce({ data: { ...snapshot, ...(change === 'network' ? { chains: ['solana'] } : { min_amount: 10 }) } })
    await vi.advanceTimersByTimeAsync(15000)
    expect(wrapper.text()).not.toContain('evm-test')
    expect(wrapper.find('img[width]').exists()).toBe(false)
    expect(wrapper.text()).toContain('usdt.unavailable')
  })

  it('shows server setup guidance only when the wallet is missing', async () => {
    mocks.get.mockResolvedValueOnce({ data: { configured: false } })
    const wrapper = mount(DirectUSDTSettings)
    await flushPromises()
    expect(wrapper.text()).toContain('usdt.admin.setup')
    expect(wrapper.find('input').exists()).toBe(false)
  })

  it('requires new confirmation after changing the sweep threshold and saves only policy', async () => {
    const policy = { enabled: true, revision: 'rev', chains: ['polygon'], credit_min_amount: 1, credit_max_amount: 10000, sweep_auto: true, sweep_global_threshold: 1000 }
    mocks.get.mockResolvedValue({ data: { configured: true, report: {
      policy, running: true, wallet_ready: true, networks: [{ chain: 'polygon' }],
      can_sweep: true, evm: 'receiver', gas_evm: 'gas', sweeps: [], deposits: [],
    } } })
    const wrapper = mount(DirectUSDTSettings)
    await flushPromises()
    const save = wrapper.get('button.btn-primary')
    expect(save.attributes('disabled')).toBeDefined()
    const consent = wrapper.findAll('input[type=checkbox]').at(-1)!
    await consent.setValue(true)
    expect(save.attributes('disabled')).toBeUndefined()
    await wrapper.findAll('input[type=number]').at(-1)!.setValue('200')
    expect(save.attributes('disabled')).toBeDefined()
    await consent.setValue(true)
    await save.trigger('click')
    await flushPromises()
    expect(mocks.put).toHaveBeenCalledWith('/admin/payment/usdt', { ...policy, sweep_global_threshold: 200 })
    expect(mocks.saved).toHaveBeenCalledOnce()
  })
})
