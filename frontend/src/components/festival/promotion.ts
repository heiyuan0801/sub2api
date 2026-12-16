import { shanghai, type FestivalConfig, type FestivalPhase } from '@/api/festival'

export const phases = [
  { key: 'warmup', title: '活动预热', label: '即将开启' },
  { key: 'started', title: '正式开始', label: '活动进行中' },
  { key: 'ending', title: '即将结束', label: '即将结束' },
] as const

export function phaseAt(c: FestivalConfig | undefined, now: number): FestivalPhase | undefined {
  if (!c?.enabled || c.paused || c.archived) return
  const start = Date.parse(c.starts_at)
  const end = Date.parse(c.ends_at)
  if (!Number.isFinite(start + end) || now >= end) return
  const r = c.ops?.reminders
  if (now < start) {
    if (!r || now >= start - r.warmup_hours * 3600000) return 'warmup'
    return
  }
  const lead = Math.min((r?.end_hours ?? 24) * 3600000, (end - start) / 2)
  return now < end - lead ? 'started' : 'ending'
}

export function registrationLink(c: FestivalConfig, aff: string) {
  const url = new URL('/register', location.origin)
  url.search = new URLSearchParams({ aff, utm_source: 'festival', utm_campaign: c.key }).toString()
  return url.href
}

export function inviteMessage(c: FestivalConfig, link: string) {
  const reward = c.rewards.signup.invitee
  const template = c.ops?.reminders?.invite_text.trim() ||
    '我邀请你参加「{活动名称}」！' +
    (reward > 0 ? '新用户通过我的链接注册并绑定，可得 {好友奖励} 返利。' : '') +
    '\n活动时间（北京时间）{开始时间} 至 {结束时间}。奖励受活动预算和邀请规则限制。\n{邀请链接}'
  const values: Record<string, string> = {
    活动名称: c.title,
    好友奖励: '$' + reward.toFixed(2),
    邀请人奖励: '$' + c.rewards.signup.inviter.toFixed(2),
    开始时间: shanghai(c.starts_at).replace('T',' '),
    结束时间: shanghai(c.ends_at).replace('T',' '),
    邀请链接: link,
  }
  const text = template.replace(/\{([^{}\n]+)\}/g, (match, key) =>
    Object.prototype.hasOwnProperty.call(values, key) ? values[key] : match)
  return template.includes('{邀请链接}') ? text : text + '\n' + link
}
