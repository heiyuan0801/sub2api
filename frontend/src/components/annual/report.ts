import type { AnnualConfig, AnnualPoster, AnnualStory, Page } from '@/api/annual'

export function chapters(c: AnnualConfig, v: AnnualStory) {
  const visible = c.pages.filter((p) => {
    if (p === 'wallet') return !!v.wallet && c.costs
    if (p === 'media') return !!(v.images || v.videos)
    if (p === 'friends') return !!(v.invited || v.draws || v.checkins || v.festivals)
    if (p === 'days') return v.days > 0
    if (p === 'speed') return v.ttft > 0 || v.tps > 0 || v.cache >= 0
    if (p === 'tokens') return v.tokens > 0
    return v.requests > 0
  })
  return ['cover', ...visible, 'end'] as (Page | 'cover' | 'end')[]
}
export function calendar(v: AnnualStory) {
  const active = new Set(v.active)
  const max = Math.max(...Object.values(v.daily), 1)
  const start = Date.UTC(v.year, 0, 1)
  const days = (Date.UTC(v.year + 1, 0, 1) - start) / 86400000
  return Array.from({ length: days }, (_, i) => {
    const date = new Date(start + i * 86400000).toISOString().slice(0, 10)
    const n = v.daily[date]
    return {
      date,
      level: n ? 1 + Math.ceil((n / max) * 4) : active.has(date) ? 1 : 0,
      label: date + ' · ' + (n ? n.toLocaleString() + ' 次调用' : active.has(date) ? '有活跃记录' : '无记录')
    }
  })
}
export function coverage(v: AnnualPoster) {
  return v.coverage
    ? `调用明细 ${v.from.slice(5)} 至 ${v.until.slice(5)} · 有记录 ${v.coverage} 天`
    : '暂无可用的调用明细'
}
export const num = (n: number) => n.toLocaleString('zh-CN', { maximumFractionDigits: 2 })
export function registerLink(origin: string, year: number, aff = '') {
  const u = new URL('/register', origin)
  u.searchParams.set('utm_source', 'annual_report')
  u.searchParams.set('utm_medium', 'share')
  u.searchParams.set('utm_campaign', String(year))
  if (aff) u.searchParams.set('aff', aff)
  return u.href
}

export async function downloadPoster(v: AnnualPoster, site: string, link: string) {
  const qr = await import('qrcode')
  const code = document.createElement('canvas')
  await qr.toCanvas(code, link, { width: 202, margin: 2 })
  const canvas = document.createElement('canvas')
  canvas.width = 1080
  canvas.height = 1500
  const ctx = canvas.getContext('2d')
  if (!ctx) throw Error('canvas')
  const g = ctx.createLinearGradient(0, 0, 800, 1400)
  g.addColorStop(0, '#0b1028')
  g.addColorStop(0.55, '#193277')
  g.addColorStop(1, '#090e20')
  ctx.fillStyle = g
  ctx.fillRect(0, 0, 1080, 1500)
  ctx.strokeStyle = '#9dcbff55'
  ctx.lineWidth = 2
  for (let n = 0; n < 32; n++) {
    ctx.beginPath()
    ctx.ellipse(930, 280, 460, 50 + n * 10, -0.82 + n * 0.023, 0, Math.PI * 2)
    ctx.stroke()
  }
  const text = (s: string, x: number, y: number, size: number, color = '#f7f8ff', width = 945) => {
    ctx.fillStyle = color
    ctx.font = `600 ${size}px system-ui,sans-serif`
    ctx.fillText(s, x, y, width)
  }
  text(site + '   /   AI YEAR IN REVIEW', 70, 110, 32, '#bdceff', 880)
  text(String(v.year), 64, 340, 184)
  text(v.icon + ' ' + v.title, 70, 480, 82, '#ffcf87')
  const data = [
    ['调用次数', v.requests],
    ['使用模型', v.models],
    ['活跃天数', v.days],
    ['累计 Token', v.tokens]
  ] as const
  data.forEach(([k, n], i) => {
    const x = 70 + (i % 2) * 485,
      y = 670 + Math.floor(i / 2) * 190
    text(k, x, y, 32, '#b6cbff')
    text(num(n), x, y + 84, 62, 'white', 445)
  })
  text(coverage(v), 70, 1060, 28, '#b6cbff')
  text(
    v.active_from ? '活跃记录从 ' + v.active_from + ' 起，缺失日期未计入' : '暂无活跃记录',
    70,
    1110,
    28,
    '#b6cbff'
  )
  ctx.fillStyle = '#b6cbff44'
  ctx.fillRect(70, 1170, 940, 2)
  text('记录每一次灵感', 70, 1300, 52)
  text('扫码加入 ' + site, 70, 1380, 30, '#b6cbff', 670)
  ctx.drawImage(code, 806, 1224)
  const a = document.createElement('a')
  a.href = canvas.toDataURL('image/png')
  a.download = `ai-year-${v.year}.png`
  a.click()
}
