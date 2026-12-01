import { afterEach, describe, expect, it, vi } from 'vitest'
import { runReadinessProbe } from '../readinessProbe'

describe('gateway readiness', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('treats a node response body that crosses the deadline as a timeout', async () => {
    vi.useFakeTimers()
    const fetch = vi.fn()
      .mockResolvedValueOnce(new Response('', { status: 404 }))
      .mockImplementationOnce(async (_url: string, options: RequestInit) => ({
        status: 200,
        json: () => new Promise((_resolve, reject) => {
          options.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')), { once: true })
        }),
      }))
    vi.stubGlobal('fetch', fetch)

    const probe = runReadinessProbe()
    await vi.advanceTimersByTimeAsync(4500)
    await expect(probe).resolves.toMatchObject({
      state: 'timeout',
      source: 'none',
      ingress: { outcome: 'not_configured' },
      node: { status: 200, outcome: 'timeout' },
    })
  })

  it('does not report a healthy node for a successful HTTP response with an invalid payload', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(new Response('<html>ready</html>', { headers: { 'Content-Type': 'text/html' } }))
      .mockResolvedValueOnce(new Response('<html>ready</html>'))
    vi.stubGlobal('fetch', fetch)

    await expect(runReadinessProbe()).resolves.toMatchObject({
      state: 'unobserved',
      source: 'none',
      ingress: { status: 200, outcome: 'unexpected' },
      node: { status: 200, outcome: 'unexpected' },
    })
  })
})
