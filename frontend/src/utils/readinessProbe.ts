import { buildApiUrl, buildGatewayUrl } from '@/api/url'

export type ReadinessProbeState = 'checking' | 'ready' | 'notReady' | 'unobserved' | 'timeout' | 'unreachable'
export type ProbeSource = 'none' | 'haIngress' | 'nodeStatus'

export interface ProbeAttempt {
  checked: boolean
  endpoint: string
  status: number | null
  latencyMs: number | null
  outcome: 'ready' | 'unavailable' | 'not_configured' | 'unexpected' | 'timeout' | 'error' | 'skipped'
}

export interface ReadinessProbeResult {
  state: Exclude<ReadinessProbeState, 'checking'>
  source: ProbeSource
  endpoint: string
  httpStatus: number | null
  latencyMs: number | null
  checkedAt: Date
  ingress: ProbeAttempt
  node: ProbeAttempt
}

function createScopedSignal(parentSignal: AbortSignal | undefined, timeoutMs: number) {
  const controller = new AbortController()
  let timedOut = false
  const timer = window.setTimeout(() => {
    timedOut = true
    controller.abort()
  }, timeoutMs)

  const onParentAbort = () => controller.abort()
  if (parentSignal) {
    if (parentSignal.aborted) {
      controller.abort()
    } else {
      parentSignal.addEventListener('abort', onParentAbort, { once: true })
    }
  }

  return {
    signal: controller.signal,
    didTimeout: () => timedOut && !parentSignal?.aborted,
    cleanup: () => {
      window.clearTimeout(timer)
      parentSignal?.removeEventListener('abort', onParentAbort)
    },
  }
}

export async function runReadinessProbe(parentSignal?: AbortSignal): Promise<ReadinessProbeResult | null> {
  const ingress: ProbeAttempt = {
    checked: true,
    endpoint: 'GET /ingress-ready',
    status: null,
    latencyMs: null,
    outcome: 'error',
  }
  const node: ProbeAttempt = {
    checked: false,
    endpoint: 'GET /api/v1/status',
    status: null,
    latencyMs: null,
    outcome: 'skipped',
  }

  // 1. Prefer HA edge readiness signal (/ingress-ready: strict text/plain 200 "ready" or 503 "unavailable")
  const ingressStart = performance.now()
  const ingressScope = createScopedSignal(parentSignal, 2500)
  try {
    const ingressRes = await fetch(buildGatewayUrl('/ingress-ready'), {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Accept: 'text/plain' },
      signal: ingressScope.signal,
    })
    if (parentSignal?.aborted) return null
    ingress.status = ingressRes.status
    ingress.latencyMs = Math.max(0, Math.round(performance.now() - ingressStart))

    const contentType = ingressRes.headers.get('Content-Type')?.toLowerCase()
    const body = contentType?.startsWith('text/plain') ? (await ingressRes.text()).trim() : ''
    if (parentSignal?.aborted) return null

    if (ingressRes.status === 200 && body === 'ready') {
      ingress.outcome = 'ready'
      return {
        state: 'ready',
        source: 'haIngress',
        endpoint: 'GET /ingress-ready',
        httpStatus: 200,
        latencyMs: ingress.latencyMs,
        checkedAt: new Date(),
        ingress,
        node,
      }
    }

    if (ingressRes.status === 503 && body === 'unavailable') {
      ingress.outcome = 'unavailable'
      return {
        state: 'notReady',
        source: 'haIngress',
        endpoint: 'GET /ingress-ready',
        httpStatus: 503,
        latencyMs: ingress.latencyMs,
        checkedAt: new Date(),
        ingress,
        node,
      }
    }

    ingress.outcome = ingressRes.status === 404 ? 'not_configured' : 'unexpected'
  } catch {
    if (parentSignal?.aborted) return null
    ingress.latencyMs = Math.max(0, Math.round(performance.now() - ingressStart))
    ingress.outcome = ingressScope.didTimeout() ? 'timeout' : 'error'
  } finally {
    ingressScope.cleanup()
  }

  // 2. Standalone / entry-node fallback: raw GET /api/v1/status JSON
  node.checked = true
  const statusStart = performance.now()
  const nodeScope = createScopedSignal(parentSignal, 4500)
  try {
    const statusRes = await fetch(buildApiUrl('/status'), {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Accept: 'application/json' },
      signal: nodeScope.signal,
    })
    if (parentSignal?.aborted) return null

    node.status = statusRes.status
    node.latencyMs = Math.max(0, Math.round(performance.now() - statusStart))

    let payload: { status?: unknown } | null = null
    try {
      payload = (await statusRes.json()) as { status?: unknown }
    } catch (error) {
      if (nodeScope.signal.aborted) throw error
      payload = null
    }
    if (parentSignal?.aborted) return null

    if (statusRes.status === 200 && payload?.status === 'ready') {
      node.outcome = 'ready'
      return {
        state: 'ready',
        source: 'nodeStatus',
        endpoint: 'GET /api/v1/status',
        httpStatus: 200,
        latencyMs: node.latencyMs,
        checkedAt: new Date(),
        ingress,
        node,
      }
    }

    if (statusRes.status === 503 && payload?.status === 'not_ready') {
      node.outcome = 'unavailable'
      return {
        state: 'notReady',
        source: 'nodeStatus',
        endpoint: 'GET /api/v1/status',
        httpStatus: 503,
        latencyMs: node.latencyMs,
        checkedAt: new Date(),
        ingress,
        node,
      }
    }

    node.outcome = 'unexpected'
    return {
      state: 'unobserved',
      source: 'none',
      endpoint: 'GET /api/v1/status',
      httpStatus: statusRes.status,
      latencyMs: node.latencyMs,
      checkedAt: new Date(),
      ingress,
      node,
    }
  } catch {
    if (parentSignal?.aborted) return null
    const timedOut = nodeScope.didTimeout()
    node.latencyMs = Math.max(0, Math.round(performance.now() - statusStart))
    node.outcome = timedOut ? 'timeout' : 'error'
    return {
      state: timedOut ? 'timeout' : 'unreachable',
      source: 'none',
      endpoint: 'GET /api/v1/status',
      httpStatus: null,
      latencyMs: null,
      checkedAt: new Date(),
      ingress,
      node,
    }
  } finally {
    nodeScope.cleanup()
  }
}
