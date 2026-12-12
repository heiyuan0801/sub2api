import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DesktopRelease } from '@/api/desktopRelease'
import publicPortal from '@/i18n/locales/zh/publicPortal'
import DownloadView from '../DownloadView.vue'

const getRelease = vi.hoisted(() => vi.fn())
vi.mock('@/api/desktopRelease', () => ({ getDesktopRelease: getRelease }))
vi.mock('@/stores/theme', () => ({ useThemeStore: () => ({ isDark: false }) }))
vi.mock('@/components/public/PublicSiteHeader.vue', () => ({ default: { template: '<header />' } }))
vi.mock('@/components/public/PublicSiteFooter.vue', () => ({ default: { template: '<footer />' } }))

const latest = 'https://github.com/heiyuan0801/opencode-rune/releases'
const asset = (name: string) => ({ name, size: 123400000, download_url: latest + '/download/v1/' + name })
const release: DesktopRelease = {
  tag: 'v1', published_at: '2026-12-11T06:45:48Z', url: latest + '/tag/v1', stale: false,
  checksums: latest + '/download/v1/SHA256SUMS.txt',
  notes: '## WeiLai v1\n### 安装包说明\n- DMG\n## What\'s Changed\n* **Studio** by @author in https://github.com/heiyuan0801/opencode-rune/pull/10\n\n**Full Changelog**: ...',
  packages: [
    { platform: 'macos', arch: 'arm64', installer: asset('arm.dmg'), archive: asset('arm.app.zip') },
    { platform: 'macos', arch: 'x64', installer: asset('intel.dmg'), archive: asset('intel.app.zip') },
    { platform: 'windows', arch: 'x64', installer: asset('x64.exe'), archive: asset('x64.zip') },
    { platform: 'windows', arch: 'arm64', installer: asset('arm.exe'), archive: asset('arm.zip') },
  ],
}
async function render() {
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { publicPortal } } })
  const wrapper = mount(DownloadView, { global: { plugins: [i18n] } })
  await flushPromises()
  return wrapper
}

afterEach(() => {
  vi.unstubAllGlobals()
  getRelease.mockReset()
})

describe('WeiLai desktop downloads', () => {
  it('shows exact uploads, the published version and changelog without guessing a processor', async () => {
    getRelease.mockResolvedValue(release)
    const page = await render()
    expect(page.get('.version').text()).toContain('v1')
    expect(page.get('.primary').attributes('href')).toBe('#installers')
    expect(page.findAll('.package a').map(a => a.attributes('href'))).toEqual(
      release.packages.flatMap(p => [p.installer?.download_url, p.archive?.download_url])
    )
    expect(page.get('.checksum a').attributes('href')).toBe(release.checksums)
    expect(page.get('.markdown').text()).toBe('Studio (#10)')
    expect(page.get('.markdown strong').text()).toBe('Studio')
    expect(page.get('.notes a').attributes('href')).toBe(release.url)
  })

  it('recommends only the exact platform and architecture reported by the browser', async () => {
    vi.stubGlobal('navigator', { userAgentData: {
      platform: 'Windows', getHighEntropyValues: async () => ({ architecture: 'arm', bitness: '64' }),
    } })
    getRelease.mockResolvedValue(release)
    const page = await render()
    expect(page.get('.primary').attributes('href')).toBe(asset('arm.exe').download_url)
  })

  it('renders partial releases without adding missing packages or external Markdown resources', async () => {
    getRelease.mockResolvedValue({
      ...release, stale: true, checksums: undefined,
      packages: [{ platform: 'macos', arch: 'arm64', archive: asset('arm.app.zip') }],
      notes: '### 主要更新\n- **优化** [link](javascript:alert(1)) ![x](https://example.org/image.png)\n<img src=x onerror=alert(1)>',
    })
    const page = await render()
    expect(page.get('.markdown strong').text()).toBe('优化')
    expect(page.find('.markdown img, .markdown a, .markdown script, [onerror], .checksum').exists()).toBe(false)
    expect(page.findAll('.package a')).toHaveLength(1)
    expect(page.findAll('article')).toHaveLength(1)
    expect(page.get('.warning').text()).toContain(publicPortal.download.stale)
    expect(page.get('.warning a').attributes('href')).toBe(latest + '/latest')
  })

  it('keeps the official latest release accessible and can retry a failed request', async () => {
    getRelease.mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce(release)
    const page = await render()
    expect(page.get('.primary').attributes('href')).toBe(latest + '/latest')
    expect(page.find('.package').exists()).toBe(false)
    await page.get('.warning button').trigger('click')
    await flushPromises()
    expect(page.findAll('.package')).toHaveLength(4)
    expect(page.find('.warning').exists()).toBe(false)
  })
})
