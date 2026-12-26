import type { UpstreamBillingProbeSnapshot } from '@/types'
import { apiClient } from '@/api/client'

export type Guard = 'off' | 'warn' | 'block'
export interface Policy {
  probe_balances: boolean
  runway_alerts: boolean
  pricing: Guard
  groups: Record<string, Guard>
  wallets: Record<string, string>
  breakers: Record<string, boolean>
}
export interface Metric {
  requests: number
  cost: number
  cache: number | null
  ttft: number | null
  tps: number | null
  generation: number | null
}
export interface AssetRow {
  id: number
  name: string
  platform: string
  rate: number
  site?: string
  cost: number
  revenue: number
  metrics: Record<number, Metric>
  balance?: UpstreamBillingProbeSnapshot['balance']
  history?: { at: string; amount: number; unit: string; rate?: number }[]
}
export interface Snapshot {
  at: string
  accounts: AssetRow[]
  groups: AssetRow[]
}
export interface Price {
  model: string
  billed: string
  upstream: string
  mode: string
  source: string
  rate: number
  time_rate: number
  input: number | null
  output: number | null
  per_request: number | null
  status: 'missing' | 'configured' | 'free'
}

export const getAssets = () =>
  apiClient.get<{ snapshot: Snapshot; policy: Policy }>('/admin/channels/operations')
export const savePolicy = (policy: Policy) => apiClient.put<Policy>('/admin/channels/operations', policy)
export const checkPrices = (group: number, model: string) =>
  apiClient.get<Price[]>('/admin/channels/pricing-check', {
    params: { group_id: group, model }
  })

export function freshWallet(row: AssetRow, now: number) {
  const b = row.balance
  return (
    b?.status === 'ok' &&
    b.kind === 'wallet' &&
    b.unit === 'USD' &&
    b.amount != null &&
    Math.abs(now - Date.parse(b.queried_at)) <= 3600000
  )
}

// Deduplication is explicit. Two keys with the same upstream host can still
// belong to separate users. Choose the newest successful sample per wallet.
export function walletSummary(rows: AssetRow[], names: Record<string, string>, now: number) {
  const wallets = new Map<string, { row?: AssetRow; cost: number; requests: number }>()
  for (const row of rows) {
    const name = names[row.id]?.trim()
    const key = row.site && name ? JSON.stringify([row.site, name]) : String(row.id)
    const w = wallets.get(key) || { cost: 0, requests: 0, row: undefined }
    w.cost += row.metrics[60]?.cost || 0
    w.requests += row.metrics[60]?.requests || 0
    if (
      freshWallet(row, now) &&
      (!w.row || Date.parse(row.balance!.queried_at) > Date.parse(w.row.balance!.queried_at))
    )
      w.row = row
    wallets.set(key, w)
  }
  const minutes = new Map<number, number>()
  let total = 0
  let low = 0
  for (const w of wallets.values()) {
    if (!w.row) continue
    const balance = w.row.balance!.amount!
    total += balance
    if (w.requests >= 3 && w.cost > 0) {
      const left = (Math.max(0, balance) * 60) / w.cost
      minutes.set(w.row.id, left)
      if (left <= 60) low++
    }
  }
  return { total, low, minutes }
}
