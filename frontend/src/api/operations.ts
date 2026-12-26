import { apiClient } from './client'
import type { Price } from './admin/upstreamAssets'
export interface Traffic {
  id: string
  user?: number
  key: number
  group?: number
  account?: number
  route: string
  start: string
  model: string
  elapsed: number
  status?: number
  upstream?: number
  cause: string
  tries: number
  first?: number
}
export interface Review {
  id: number
  request: string
  model: string
  user: number
  account: number
  at: string
  input: number
  cache: number
  amount: string
  paid: string | null
  cause: string
}
export interface Entry {
  at: string
  kind: string
  item: string
  amount: string
  actor?: number
  details?: string
}
export interface Plan {
  preview: string
  total: string
  skipped: number
  applied: boolean
  lines: {
    id: number
    user_id: number
    key: number
    request: string
    paid: string
    refund: string
    quota: string
  }[]
}
interface Quality {
  account_id: number
  model: string
  verdict: string
  interval_minutes: number
  fail_limit: number
  pass_limit: number
  successes: number
  failures: number
  isolate: boolean
  blocked: boolean
  latency_ms?: number
  tested_at?: string
  due: string
}
interface Alert {
  account_id: number
  threshold: number
  email: string
  low: boolean
  pending: boolean
  sampled_at?: string
  notified_at?: string
}
export interface Controls {
  quality: Quality[]
  events: {
    id: number
    account_id: number
    model: string
    verdict: string
    blocked: boolean
    created_at: string
    latency_ms: number
  }[]
  alerts: Alert[]
}
const base = '/admin/operations/'
export const ops = {
  traffic: (admin: boolean) => apiClient.get<Traffic[]>((admin ? base : '/user/') + 'traffic'),
  reviews: () => apiClient.get<Review[]>(base + 'output-reviews'),
  controls: () => apiClient.get<Controls>(base + 'controls'),
  set: (kind: 'quality' | 'alert', data: object) => apiClient.post(base + kind, data),
  adjust: (apply: boolean, data: object) =>
    apiClient.post<Plan>(base + (apply ? 'apply' : 'preview'), data, { timeout: 25000 }),
  entries: (admin: boolean) => apiClient.get<Entry[]>((admin ? base : '/user/') + 'corrections')
}
export function effective(p: Price, field: 'input' | 'output' | 'per_request') {
  if (p.status === 'missing') return null
  const n = p[field]
  if (n == null) return null
  return Number((n * p.rate * p.time_rate).toFixed(8))
}
export function cacheUsage(usage?: {
  prompt_tokens?: number
  input_tokens?: number
  prompt_tokens_details?: { cached_tokens?: number }
  input_tokens_details?: { cached_tokens?: number }
  cache_read_input_tokens?: number
  cache_creation_input_tokens?: number
}) {
  const hits =
    usage?.prompt_tokens_details?.cached_tokens ??
    usage?.input_tokens_details?.cached_tokens ??
    usage?.cache_read_input_tokens
  const input = usage?.prompt_tokens ?? usage?.input_tokens
  const total =
    input == null
      ? undefined
      : input + (usage?.cache_read_input_tokens ?? 0) + (usage?.cache_creation_input_tokens ?? 0)
  return {
    hits,
    total,
    rate: hits != null && total && total >= hits ? ((100 * hits) / total).toFixed(1) + '%' : '—'
  }
}
