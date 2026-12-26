import { describe, expect, it } from 'vitest'
import { walletSummary, type AssetRow } from '@/api/admin/upstreamAssets'
import { formatGenerationRate } from '@/utils/latencyHealth'

const now = Date.parse('2026-12-01T00:00:00Z')
function account(id: number, changes: Partial<AssetRow> = {}): AssetRow {
  return {
    id,
    site: 'example.test',
    name: 'user',
    platform: 'openai',
    rate: 1,
    balance: {
      amount: id,
      kind: 'wallet',
      unit: 'USD',
      status: 'ok',
      queried_at: new Date(now - id).toISOString()
    },
    cost: 2,
    revenue: 3,
    metrics: { 60: { requests: 3, cost: 2, cache: null, ttft: null, tps: null, generation: null } },
    ...changes
  }
}

describe('asset summaries', () => {
  it('combines spend only for explicitly shared wallets on the same site', () => {
    const rows = [account(1), account(2), account(3, { site: 'b.test' })]
    expect(walletSummary(rows, {}, now).total).toBe(6)
    const wallet = walletSummary(rows, { 1: 'main', 2: 'main', 3: 'main' }, now)
    expect(wallet.total).toBe(4)
    expect(wallet.minutes.get(1)).toBe(15)
    expect(wallet.minutes.has(2)).toBe(false)
    expect(wallet.low).toBe(1)
  })

  it('excludes expired balances, quotas, other currencies and failed probes', () => {
    const rows = [account(1), account(2), account(3), account(4)]
    rows[0].balance!.status = 'failed'
    rows[1].balance!.kind = 'quota'
    rows[2].balance!.unit = 'CNY'
    rows[3].balance!.queried_at = new Date(now - 3600001).toISOString()
    expect(walletSummary(rows, {}, now).total).toBe(0)
  })

  it('uses measured generation duration and rejects invalid or short samples', () => {
    const log = {
      output_tokens: 100,
      first_token_ms: 500,
      duration_ms: 1500,
      request_type: 'stream' as const,
      image_count: 0,
      image_output_tokens: 0,
      billing_mode: 'token' as const
    }
    expect(formatGenerationRate(log)).toBe('100.0 tok/s')
    expect(formatGenerationRate({ ...log, first_token_ms: null })).toBe('—')
    expect(formatGenerationRate({ ...log, image_count: 1 })).toBe('—')
    expect(formatGenerationRate({ ...log, output_tokens: 5 })).toBe('—')
    expect(formatGenerationRate({ ...log, duration_ms: 550 })).toBe('—')
  })
})
