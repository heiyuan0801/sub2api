import { apiClient } from './client'

export const networks: Record<string, string> = {
  tron: 'TRON · TRC20',
  ethereum: 'Ethereum · ERC20', polygon: 'Polygon PoS', bsc: 'BNB Smart Chain · BEP20',
  solana: 'Solana · SPL', arbitrum: 'Arbitrum One', plasma: 'Plasma · USDT0', xlayer: 'X Layer · USDT0',
}

export interface AddressInfo {
  enabled: boolean
  min_amount: number
  max_amount: number
  chains: Array<{ chain: string; address: string; tokens: string[]; eta_seconds: number | null }>
}
export interface Deposit {
  chain: string
  tx_hash: string
  token: string
  amount: string
  status: string
  created_at: string
  credited_at?: string
  credited: number
  credited_known?: boolean
  confirmations: number
  required_confirmations: number
}
export interface Policy {
  revision: string
  enabled: boolean
  chains: string[]
  credit_min_amount: number
  credit_max_amount: number
  sweep_auto: boolean
  sweep_global_threshold: number
}
interface USDTEvent {
  id: number
  chain: string
  tx: string
  status: string
  time: string
  amount: string
}
export interface USDTReport {
  ready: boolean
  reason?: string
  running: boolean
  wallet_ready: boolean
  policy: Policy
  can_sweep: boolean
  evm: string
  solana: string
  gas_evm: string
  gas_solana: string
  networks: Array<{ chain: string; nodes: number; head?: number; cursor?: number; state?: string; confirmations: number; sweep_minimum: number; pending: number | null; latency_ms: number | null; unscanned: number | null; gas?: string; enough: boolean | null }>
  deposits: USDTEvent[]
  sweeps: USDTEvent[]
}

export interface LocalUSDTNetwork {
  chain: string
  contract: string
  confirmations: number
  enabled: boolean
  address: string
  revision: number
  last_height: number
  checked_at: string | null
  healthy: boolean
  watching: number
}

export type LocalUSDTConfig = Pick<LocalUSDTNetwork, 'chain' | 'enabled' | 'address' | 'revision'> & {
  endpoint: string
  api_key: string
}

export const usdtAPI = {
  localReport: () => apiClient.get<{ ready: boolean; networks: LocalUSDTNetwork[] }>('/admin/payment/bepusdt-local'),
  saveLocal: (config: LocalUSDTConfig) => apiClient.put('/admin/payment/bepusdt-local', config, { timeout: 25000 }),
  addresses: () => apiClient.post<AddressInfo>('/payment/usdt/address'),
  history: () => apiClient.get<{ deposits: Deposit[] | null; enabled: boolean; chains: string[]; min_amount: number; max_amount: number }>('/payment/usdt/history'),
  verify: (chain: string, tx_hash: string) => apiClient.post<{ status: string; confirmations?: number; required_confirmations?: number }>('/payment/usdt/verify', { chain, tx_hash }, { timeout: 45000 }),
  reconcile: (id: number) => apiClient.post<{ action: string; status: string }>('/admin/payment/usdt/reconcile/' + id),
  report: () => apiClient.get<{ configured: boolean; report?: USDTReport }>('/admin/payment/usdt'),
  save: (policy: Policy) => apiClient.put('/admin/payment/usdt', policy),
}
