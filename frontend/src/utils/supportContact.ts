import { sanitizeUrl } from '@/utils/url'

export interface SupportContactChannel {
  type: 'email' | 'url'
  label: string
  href: string
  copyValue: string
}

export interface ParsedSupportContact {
  raw: string
  isDirectChannel: boolean
  channels: SupportContactChannel[]
}

const DIRECT_EMAIL_RE = /^[\w.+-]+@[a-z0-9.-]+\.[a-z]{2,}$/i
const INLINE_TOKEN_RE = /(?:https?:\/\/[^\s<>()[\]"']+|mailto:[\w.+-]+@[a-z0-9.-]+\.[a-z]{2,}|[\w.+-]+@[a-z0-9.-]+\.[a-z]{2,})/gi

function trimTrailingPunctuation(token: string): string {
  return token.replace(/[.,;:!?。，；：！？、]+$/u, '')
}

export function parseSupportContact(rawInput: string | null | undefined): ParsedSupportContact {
  const raw = (rawInput || '').trim()
  if (!raw) {
    return { raw: '', isDirectChannel: false, channels: [] }
  }

  // Check if entire contact_info is a single direct email
  const strippedMailto = raw.replace(/^mailto:/i, '').trim()
  if (!/\s/.test(strippedMailto) && DIRECT_EMAIL_RE.test(strippedMailto)) {
    return {
      raw,
      isDirectChannel: true,
      channels: [
        {
          type: 'email',
          label: strippedMailto,
          href: `mailto:${strippedMailto}`,
          copyValue: strippedMailto,
        },
      ],
    }
  }

  // Check if entire contact_info is a single direct safe URL
  if (!/\s/.test(raw)) {
    const safeDirectUrl = sanitizeUrl(raw)
    if (safeDirectUrl) {
      return {
        raw,
        isDirectChannel: true,
        channels: [
          {
            type: 'url',
            label: raw,
            href: safeDirectUrl,
            copyValue: safeDirectUrl,
          },
        ],
      }
    }
  }

  // Extract safe channels from mixed / multi-line notes
  const channels: SupportContactChannel[] = []
  const seen = new Set<string>()

  for (const match of raw.matchAll(INLINE_TOKEN_RE)) {
    const token = trimTrailingPunctuation(match[0])
    if (!token) continue

    if (/^https?:\/\//i.test(token)) {
      const safeUrl = sanitizeUrl(token)
      if (safeUrl && !seen.has(`url:${safeUrl}`)) {
        seen.add(`url:${safeUrl}`)
        channels.push({
          type: 'url',
          label: token,
          href: safeUrl,
          copyValue: safeUrl,
        })
      }
      continue
    }

    const email = token.replace(/^mailto:/i, '')
    const key = `email:${email.toLowerCase()}`
    if (DIRECT_EMAIL_RE.test(email) && !seen.has(key)) {
      seen.add(key)
      channels.push({
        type: 'email',
        label: email,
        href: `mailto:${email}`,
        copyValue: email,
      })
    }
  }

  return {
    raw,
    isDirectChannel: false,
    channels,
  }
}
