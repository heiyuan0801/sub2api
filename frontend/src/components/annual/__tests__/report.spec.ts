import { describe, expect, it } from 'vitest'
import { calendar, chapters, coverage, registerLink } from '../report'
import type { AnnualConfig, AnnualStory } from '@/api/annual'

describe('annual report', () => {
  const cfg = {
    pages: ['models', 'calls', 'wallet', 'speed', 'days', 'media', 'friends'],
    costs: false
  } as AnnualConfig
  const partial = {
    year: 2026,
    daily: { '2026-12-01': 14 },
    days: 2,
    active: ['2026-03-10', '2026-12-01'],
    cache: -1,
    requests: 14,
    wallet: {},
    coverage: 1,
    from: '2026-12-01',
    until: '2026-12-01'
  } as AnnualStory
  it('keeps chosen order and skips private or empty chapters', () => {
    expect(chapters(cfg, partial)).toEqual(['cover', 'models', 'calls', 'days', 'end'])
    expect(chapters(cfg, { ...partial, requests: 0, days: 0 })).toEqual(['cover', 'end'])
  })
  it('separates unknown dates, activity-only dates and measured use', () => {
    const cells = calendar(partial)
    expect(cells).toHaveLength(365)
    expect(cells.filter((c) => c.level).map((c) => c.level)).toEqual([1, 5])
    expect(calendar({ ...partial, year: 2028 })).toHaveLength(366)
    expect(coverage(partial)).toContain('有记录 1 天')
    expect(coverage({ ...partial, coverage: 0 })).toContain('暂无')
  })
  it('uses the existing invitation and attribution query parameters', () => {
    const url = new URL(registerLink('https://example.test', 2026, 'ABC123'))
    expect(url.pathname).toEqual('/register')
    expect(url.searchParams.get('utm_source')).toBe('annual_report')
    expect(url.searchParams.get('utm_campaign')).toBe('2026')
    expect(url.searchParams.get('aff')).toBe('ABC123')
    expect(registerLink(url.origin, 2026)).not.toContain('aff=')
  })
})
