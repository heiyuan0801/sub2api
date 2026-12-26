import { describe, it, expect } from 'vitest'
import { cacheUsage, effective } from '../operations'
import type { Price } from '../admin/upstreamAssets'
describe('operations presentation', () => {
  it('distinguishes absent metrics from an observed zero', () => {
    expect(cacheUsage().rate).toBe('—')
    expect(cacheUsage({ input_tokens: 200 }).rate).toBe('—')
    expect(cacheUsage({ prompt_tokens: 200, prompt_tokens_details: { cached_tokens: 0 } }).rate).toBe('0.0%')
    expect(cacheUsage({ input_tokens: 200, input_tokens_details: { cached_tokens: 180 } }).rate).toBe('90.0%')
    expect(
      cacheUsage({ input_tokens: 20, cache_read_input_tokens: 80, cache_creation_input_tokens: 100 }).rate
    ).toBe('40.0%')
  })
  it('applies both multipliers without synthesizing a missing price', () => {
    const p = {
      status: 'configured',
      rate: 0.15,
      time_rate: 2,
      input: 1,
      output: 4,
      per_request: null
    } as Price
    expect(effective(p, 'output')).toBe(1.2)
    expect(effective(p, 'per_request')).toBeNull()
    expect(effective({ ...p, status: 'missing' }, 'output')).toBeNull()
    expect(effective({ ...p, rate: 0 }, 'input')).toBe(0)
  })
})
