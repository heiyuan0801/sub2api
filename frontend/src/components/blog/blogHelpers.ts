const CJK_LOCALE_RE = /^(?:zh|ja|ko)(?:-|$)/i
const CJK_CHAR_RE = /[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7af]/g

export function isCjkLocale(locale: string): boolean {
  return CJK_LOCALE_RE.test(locale.trim())
}

export function formatBlogDate(
  value: string | undefined,
  locale: string,
  month: 'short' | 'long' = 'short',
): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  try {
    return new Intl.DateTimeFormat(locale, {
      year: 'numeric',
      month,
      day: 'numeric',
    }).format(date)
  } catch {
    return date.toISOString().slice(0, 10)
  }
}

/**
 * Estimates reading time in minutes from Markdown content.
 * Balances Latin word speed (~220 wpm) and CJK reading speed (~420 chars/min).
 */
export function estimateReadingMinutes(markdown: string | undefined): number {
  if (!markdown) return 0
  const cleaned = markdown
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[`*_~>#-]/g, ' ')
    .trim()
  if (!cleaned) return 0

  const cjkMatches = cleaned.match(CJK_CHAR_RE)
  const cjkCount = cjkMatches ? cjkMatches.length : 0
  const nonCjkText = cleaned.replace(CJK_CHAR_RE, ' ')
  const latinWords = nonCjkText.split(/\s+/).filter(Boolean).length

  const totalUnits = latinWords / 220 + cjkCount / 420
  if (totalUnits <= 0) return 0
  return Math.max(1, Math.round(totalUnits))
}

export async function copyTextQuietly(text: string): Promise<boolean> {
  if (!text) return false
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall through to execCommand fallback
    }
  }
  if (typeof document === 'undefined') return false
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', 'true')
  textarea.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none'
  document.body.appendChild(textarea)
  textarea.focus({ preventScroll: true })
  textarea.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(textarea)
  }
}
