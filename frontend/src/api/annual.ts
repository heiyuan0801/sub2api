import { apiClient } from './client'

export const pages = {
  calls: '调用足迹',
  tokens: 'Token 总量',
  models: '模型偏好',
  days: '活跃日历',
  hours: '使用时段',
  media: '影像创作',
  speed: '缓存与速度',
  wallet: '个人账单',
  friends: '好友与活动'
}
export const metrics = {
  days: '活跃天数',
  streak: '连续活跃天数',
  requests: '调用次数',
  night: '凌晨占比 %',
  models: '模型数',
  loyal: '最爱模型占比 %',
  tokens: 'Token 总量',
  cache: '缓存命中率 %',
  images: '图片数',
  videos: '视频数',
  invited: '邀请人数',
  draws: '抽奖次数'
}
export type Page = keyof typeof pages
export type AnnualConfig = {
  year: number
  revision: number
  enabled: boolean
  archive: boolean
  entry: boolean
  notify: boolean
  costs: boolean
  rank: boolean
  sharing: boolean
  theme: 'midnight' | 'aurora' | 'sunset'
  headline: string
  ending: string
  background: string
  music: string
  opens: string
  closes: string
  pages: Page[]
  rules: { metric: keyof typeof metrics; minimum: number; name: string; icon: string }[]
  view_cents: number
  poster_cents: number
  active_cents: number
  active_days: number
  budget: number
}
export type AnnualAdmin = {
  config: AnnualConfig
  days: number
  pending: number
  visitors: number
  views: number
  finished: number
  shares: number
  signups: number
  paid: number
  notified: boolean
}
export type AnnualPoster = {
  year: number
  title: string
  icon: string
  days: number
  requests: number
  tokens: number
  models: number
  from: string
  until: string
  coverage: number
  active_from: string
}
export type AnnualStory = AnnualPoster & {
  joined: string
  together: number
  first: string
  first_model: string
  as_of: string
  pending: number
  daily: Record<string, number>
  active: string[] | null
  hourly: number[]
  top: { name: string; count: number }[] | null
  streak: number
  input: number
  output: number
  read: number
  write: number
  images: number
  videos: number
  measured: number
  playback: number
  resolution: string
  ttft: number
  tps: number
  cache: number
  percentile?: number
  cohort: number
  invited: number
  draws: number
  checkins: number
  festivals: number
  wallet?: {
    balance: number
    subscription: number
    credit: number
    bonus: number
    refund: number
    affiliate: number
    prize: number
  }
  claimed: string[]
  share_id: string
}
export interface AnnualStatus {
  enabled: boolean
  entry?: boolean
  open?: boolean
  year?: number
  headline?: string
  now?: string
  opens?: string
}
const url = '/annual-report'
const admin = '/admin' + url
export const getAnnualStatus = async () => (await apiClient.get<AnnualStatus>(url)).data
export const getAnnualAdmin = async () => (await apiClient.get<AnnualAdmin>(admin)).data
export const saveAnnual = async (cfg: AnnualConfig, rebuild: boolean) =>
  (await apiClient.put<AnnualAdmin>(admin, cfg, { params: { rebuild: rebuild ? 1 : 0 } })).data
export const getAnnualStory = async (preview: boolean) => {
  type Result = { config: AnnualConfig; report: AnnualStory }
  return (preview ? await apiClient.get<Result>(admin + '/preview') : await apiClient.post<Result>(url + '/me'))
    .data
}
export const getAnnualPoster = async (token: string) =>
  (await apiClient.get<AnnualPoster>(url + '/share/' + encodeURIComponent(token))).data
export const annualAction = async (
  year: number,
  kind: 'finish' | 'share' | 'revoke' | 'view' | 'active' | 'poster'
) => (await apiClient.post<{ share_id: string }>(url + '/actions', { year, kind })).data
