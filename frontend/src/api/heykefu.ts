import { apiClient } from './client'

export interface HeyKefuIdentity {
  widget_key: string
  user_id: string
  user_hash: string
  email?: string
  name?: string
}

export async function getHeyKefuIdentity(signal: AbortSignal): Promise<HeyKefuIdentity> {
  const { data } = await apiClient.get<HeyKefuIdentity>('/user/heykefu/identity', { signal })
  return data
}
