<template>
  <div class="download-page">
    <PublicSiteHeader />
    <main>
      <section class="hero">
        <div class="intro">
          <div class="product">
            <img src="/download-assets/weilai.png" width="68" height="68" alt="" />
            <div v-if="release" class="version">
              <span><i :class="{ stale: release.stale }" />{{ release.stale ? '' : t('publicPortal.download.stable') }} {{ release.tag }}</span>
              <time :datetime="release.published_at">{{ published }}</time>
            </div>
            <span v-else-if="loading" class="checking" role="status">{{ t('publicPortal.download.loading') }}</span>
          </div>
          <h1>{{ t('publicPortal.download.title') }}</h1>
          <p>{{ t('publicPortal.download.subtitle') }}</p>
          <div class="actions">
            <a v-if="suggested?.installer" class="button primary" :href="suggested.installer.download_url" :title="suggested.installer.name">
              <Download :size="18" aria-hidden="true" />
              {{ t('publicPortal.download.downloadFor', { platform: platforms[suggested.platform] }) }}
            </a>
            <a v-else-if="release || loading" href="#installers" class="button primary">
              <Download :size="18" aria-hidden="true" />{{ t('publicPortal.download.choose') }}
            </a>
            <a v-else class="button primary" :href="latestURL" target="_blank" rel="noopener noreferrer">
              <Download :size="18" aria-hidden="true" />GitHub Releases
            </a>
            <a class="button secondary" :href="repoURL" target="_blank" rel="noopener noreferrer">
              <GitHubMark class="size-[18px]" />GitHub<ArrowUpRight :size="15" aria-hidden="true" />
            </a>
          </div>
        </div>

        <button type="button" class="preview" :aria-label="t('publicPortal.download.preview')" @click="dialog?.showModal()">
          <img :src="screenshot" width="2560" height="1640" alt="" fetchpriority="high" />
          <span><Maximize2 :size="15" aria-hidden="true" /></span>
        </button>
        <dialog ref="dialog" :aria-label="t('publicPortal.download.preview')" @click.self="dialog?.close()">
          <img :src="screenshot" width="2560" height="1640" :alt="t('publicPortal.download.preview')" />
          <button type="button" autofocus :aria-label="t('publicPortal.download.close')" @click="dialog?.close()"><X :size="20" aria-hidden="true" /></button>
        </dialog>
      </section>

      <section id="installers" :aria-busy="loading">
        <div class="section-title">
          <h2>{{ t('publicPortal.download.installers') }}</h2>
          <a :href="repoURL + '/releases'" target="_blank" rel="noopener noreferrer">
            {{ t('publicPortal.download.allVersions') }}<ArrowUpRight :size="15" aria-hidden="true" />
          </a>
        </div>
        <div v-if="loading" class="systems" aria-hidden="true">
          <div v-for="i in 2" :key="i" class="placeholder" />
        </div>
        <div v-else-if="!release || release.stale" class="warning" role="status">
          <AlertCircle :size="17" aria-hidden="true" />
          <span>{{ release ? t('publicPortal.download.stale') : t('publicPortal.download.unavailable') }}</span>
          <a :href="latestURL" target="_blank" rel="noopener noreferrer">GitHub Releases<ArrowUpRight :size="14" aria-hidden="true" /></a>
          <button v-if="!release" type="button" @click="refresh"><RefreshCw :size="14" aria-hidden="true" />{{ t('publicPortal.download.retry') }}</button>
        </div>
        <div v-if="release" class="systems">
          <article v-for="group in systems" :key="group.platform">
            <h3>
              <svg v-if="group.platform === 'macos'" width="25" height="25" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                <path d="M17.05 12.53c-.03-2.84 2.32-4.23 2.43-4.3a5.2 5.2 0 0 0-4.1-2.22c-1.73-.18-3.39 1.04-4.27 1.04-.9 0-2.23-1.02-3.68-.99a5.43 5.43 0 0 0-4.6 2.8c-1.97 3.4-.5 8.42 1.39 11.16.94 1.34 2.04 2.84 3.49 2.78 1.42-.06 1.94-.89 3.65-.89 1.7 0 2.18.89 3.67.85 1.53-.02 2.48-1.34 3.4-2.7a11 11 0 0 0 1.56-3.18 4.93 4.93 0 0 1-2.94-4.35ZM14.26 4.19a4.96 4.96 0 0 0 1.14-3.6 5.08 5.08 0 0 0-3.3 1.71 4.72 4.72 0 0 0-1.17 3.45 4.2 4.2 0 0 0 3.33-1.56Z" />
              </svg>
              <svg v-else width="21" height="21" viewBox="0 0 21 21" fill="#1685ee" aria-hidden="true">
                <path d="M0 0h10v10H0zM11 0h10v10H11zM0 11h10v10H0zM11 11h10v10H11z" />
              </svg>
              {{ platforms[group.platform] }}
            </h3>
            <p>{{ group.platform === 'macos' ? t('publicPortal.download.macHint') : t('publicPortal.download.windowsHint') }}</p>
            <div v-for="item in group.items" :key="item.arch" class="package">
              <strong>{{ chipName(item) }}</strong>
              <a v-for="file in filesFor(item)" :key="file.name" :href="file.download_url" :title="file.name"
                :aria-label="file.name" :class="{ installer: file === item.installer }">
                <Download :size="15" aria-hidden="true" />
                {{ file.name.split('.').pop()?.toUpperCase() }}
                <small>{{ fileSize(file.size) }}</small>
              </a>
            </div>
          </article>
        </div>
        <div v-if="release?.checksums" class="checksum">
          <a :href="release.checksums" target="_blank" rel="noopener noreferrer"><ShieldCheck :size="15" aria-hidden="true" />SHA256SUMS.txt</a>
        </div>
      </section>

      <section v-if="release && notes" class="notes">
        <div class="section-title">
          <h2>{{ t('publicPortal.download.notes') }} <span>{{ release.tag }}</span></h2>
          <a :href="release.url" target="_blank" rel="noopener noreferrer">
            {{ t('publicPortal.download.fullNotes') }}<ArrowUpRight :size="15" aria-hidden="true" />
          </a>
        </div>
        <div class="markdown" v-html="notes" />
      </section>
      <div class="credits">
        <a :href="repoURL" target="_blank" rel="noopener noreferrer"><GitHubMark class="size-4" />heiyuan0801/opencode-rune</a>
        <a href="/download-assets/LICENSE.txt" target="_blank" rel="noopener noreferrer">MIT License</a>
      </div>
    </main>
    <PublicSiteFooter />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useThemeStore } from '@/stores/theme'
import { isMobileDevice } from '@/utils/device'
import { AlertCircle, ArrowUpRight, Download, Maximize2, RefreshCw, ShieldCheck, X } from '@/components/icons/siteGlyphs'
import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import { getDesktopRelease, type DesktopAsset, type DesktopPackage, type DesktopRelease } from '@/api/desktopRelease'
import GitHubMark from '@/components/auth/GitHubMark.vue'
import PublicSiteHeader from '@/components/public/PublicSiteHeader.vue'
import PublicSiteFooter from '@/components/public/PublicSiteFooter.vue'

const { t, locale } = useI18n()
const repoURL = 'https://github.com/heiyuan0801/opencode-rune'
const latestURL = repoURL + '/releases/latest'
const platforms = { macos: 'macOS', windows: 'Windows' }
const dialog = ref<HTMLDialogElement>()
const theme = useThemeStore()
const screenshot = computed(() => theme.isDark ? '/download-assets/app-hero-dark.png' : '/download-assets/app-hero-light.png')
const release = shallowRef<DesktopRelease>()
const loading = ref(true)
const controller = new AbortController()
const published = computed(() => release.value && new Date(release.value.published_at).toLocaleDateString(locale.value, { dateStyle: 'long' }))
const systems = computed(() => (['macos', 'windows'] as const).map(platform => ({
  platform,
  items: release.value?.packages.filter(item => item.platform === platform) ?? [],
})).filter(group => group.items.length))
const chipName = ({ platform, arch }: DesktopPackage) => {
  if (platform === 'macos') return arch === 'arm64' ? 'Apple Silicon' : 'Intel'
  return arch === 'arm64' ? 'ARM64' : 'x64'
}
const filesFor = (item: DesktopPackage) => [item.installer, item.archive].filter((file): file is DesktopAsset => !!file)
const fileSize = (bytes: number) => (bytes / 1_000_000).toLocaleString(locale.value, { maximumFractionDigits: 1 }) + ' MB'

// Release notes are external Markdown. Only allow formatting, never remote media or arbitrary links.
const markdown = new Marked({ renderer: { html: () => '', image: () => '' } })
const notes = computed(() => {
  const body = release.value?.notes.trim()
  if (!body) return ''
  // The project's template repeats the download matrix before the changelog.
  const section = body.split(/^#{1,4} (?:主要更新|What's Changed)\s*$/im)[1]
  const updates = section?.split(/^(?:#{1,4} |\*\*Full Changelog\*\*)/m)[0].trim()
  const summary = (updates || body).replace(
    / by @[\w-]+ in https:\/\/github\.com\/heiyuan0801\/opencode-rune\/pull\/(\d+)\s*$/gm, ' (#$1)'
  )
  return DOMPurify.sanitize(markdown.parse(summary, { async: false }), {
    ALLOWED_TAGS: ['h1', 'h2', 'h3', 'h4', 'p', 'strong', 'em', 'ul', 'ol', 'li', 'pre', 'code', 'br', 'blockquote'],
    ALLOWED_ATTR: [], ALLOW_DATA_ATTR: false, ALLOW_ARIA_ATTR: false,
  })
})

// A regular Mac user agent can say Intel even on Apple Silicon. Only suggest a build with explicit CPU hints.
type ClientHints = { platform: string; getHighEntropyValues(keys: string[]): Promise<{ architecture?: string; bitness?: string }> }
const target = ref<Pick<DesktopPackage, 'platform' | 'arch'>>()
async function detectTarget() {
  if (isMobileDevice()) return
  const hints = (navigator as Navigator & { userAgentData?: ClientHints }).userAgentData
  if (!hints?.getHighEntropyValues || !['macOS', 'Windows'].includes(hints.platform)) return
  try {
    const { architecture, bitness } = await hints.getHighEntropyValues(['architecture', 'bitness'])
    if (bitness !== '64' || (architecture !== 'arm' && architecture !== 'x86')) return
    target.value = { platform: hints.platform === 'macOS' ? 'macos' : 'windows', arch: architecture === 'arm' ? 'arm64' : 'x64' }
  } catch {
    // The platform list remains available when client hints are disabled.
  }
}
const suggested = computed(() => release.value?.stale ? undefined : release.value?.packages.find(
  item => item.platform === target.value?.platform && item.arch === target.value?.arch
))

async function refresh() {
  loading.value = true
  try {
    release.value = await getDesktopRelease(controller.signal)
  } catch {
    release.value = undefined
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  void refresh()
  void detectTarget()
})
onBeforeUnmount(() => controller.abort())
</script>

<style scoped>
.download-page {
  --ink: var(--app-text-primary, #151922);
  --muted: var(--app-text-secondary, #576276);
  --line: var(--app-border-subtle, #e5e8ef);
  --blue: #165dff;
  --tint: #edf4ff;
  color: var(--ink);
  background: var(--app-surface-card, white);
}
.dark .download-page { --blue: #80adff; --tint: #213458; }
main { max-width: 1248px; margin: auto; padding: 0 36px; }
main a, .actions, .product, .section-title, article h3, .package, .warning, .credits { display: flex; align-items: center; }
main a { gap: 5px; color: var(--muted); font-weight: 500; font-size: 14px; }
main a:hover { color: var(--blue); }
main :is(a, button):focus-visible { outline: 3px solid var(--blue); outline-offset: 4px; }
.hero {
  display: grid;
  grid-template-columns: .84fr 1.16fr;
  align-items: center;
  gap: clamp(36px, 5vw, 80px);
  padding-block: clamp(48px, 5.3vw, 80px);
}
.product { gap: 18px; }
.product img { border-radius: 23%; box-shadow: 0 5px 14px #1257c51c; }
.version, .checking { font-size: 13px; color: var(--muted); }
.version span { display: flex; align-items: center; gap: 8px; font-weight: 600; color: var(--ink); }
.version i { width: 7px; height: 7px; border-radius: 50%; background: #10b981; box-shadow: 0 0 0 3px #10b98120; }
.version i.stale { background: #d97706; box-shadow: 0 0 0 3px #d9770620; }
.version time { display: block; margin-top: 4px; }
h1 { font-size: clamp(38px, 4vw, 58px); font-weight: 700; letter-spacing: -.048em; line-height: 1.15; margin: 25px 0 16px; text-wrap: balance; }
.intro > p { font-size: clamp(16px, 1.22vw, 18px); line-height: 1.8; color: var(--muted); max-width: 29em; text-wrap: pretty; }
.actions { margin-top: 30px; flex-wrap: wrap; gap: 12px; }
.button { justify-content: center; padding: 0 21px; min-height: 47px; border-radius: 11px; font-size: 15px; font-weight: 600; gap: 9px; transition: background-color .16s; }
.primary { background: #165dff; color: white; box-shadow: 0 4px 10px #165dff25; }
.primary:hover { color: white; background: #0d4adb; }
.secondary { color: var(--ink); border: 1px solid var(--line); }
.secondary:hover { background: var(--tint); }
.preview {
  display: grid;
  place-items: center;
  position: relative;
  isolation: isolate;
  overflow: hidden;
  cursor: zoom-in;
  border-radius: 24px;
  aspect-ratio: 1.53;
  width: 100%;
  background:
    radial-gradient(85% 155% at 100% 115%, #b5faff 2%, transparent 58%),
    linear-gradient(135deg, #b0e6ff, #4e91ff 30%, #3342db 66%, #656bfb);
}
.preview::before, .preview::after {
  position: absolute;
  content: '';
  z-index: -1;
  border-radius: 50%;
  width: 125%;
  height: 116%;
  transform: rotate(-33deg);
  box-shadow: inset -7px 22px 47px #ccf2ff6b, 0 -9px 55px #3232a943;
}
.preview::before { top: 26%; left: -27%; background: linear-gradient(#86d5ff, #156cff 25%, #303ad8 65%); }
.preview::after { left: 36%; top: -71%; background: linear-gradient(75deg, #523bee, #3623b800 48%); }
.preview img { width: 87%; border-radius: 9px; box-shadow: 0 22px 52px #0c186452, 0 1px 4px #10154442; transition: transform .3s; }
.preview span, dialog button { display: grid; place-items: center; position: absolute; bottom: 10px; right: 10px; width: 30px; height: 30px; background: #0814379e; color: white; border-radius: 50%; }
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  .preview:hover img { transform: scale(1.025); }
}
dialog { margin: auto; background: transparent; padding: 0; border: 0; overflow: visible; max-width: 94vw; }
dialog::backdrop { background: #02081bc4; backdrop-filter: blur(6px); }
dialog img { width: auto; max-height: 87dvh; border-radius: 10px; }
dialog button { width: 36px; height: 36px; top: -16px; right: -8px; background: #222935; border: 1px solid #ffffff80; }
#installers { scroll-margin-top: 76px; }
.section-title { justify-content: space-between; flex-wrap: wrap; gap: 10px; margin-bottom: 21px; }
h2 { font-size: 26px; font-weight: 650; letter-spacing: -.035em; line-height: 1.3; }
h2 span { font-size: 14px; font-weight: 500; letter-spacing: 0; color: var(--muted); margin-inline-start: 5px; }
.systems { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 405px), 1fr)); gap: 22px; }
article, .placeholder { padding: 25px 27px 10px; min-width: 0; border: 1px solid var(--line); border-radius: 18px; }
.placeholder { min-height: 222px; background: var(--ui-bg-muted); }
article h3 { gap: 10px; font-size: 22px; font-weight: 650; letter-spacing: -.03em; }
article p { color: var(--muted); font-size: 13px; line-height: 1.55; margin: 6px 0 18px; }
.package { min-height: 64px; gap: 15px; border-top: 1px solid var(--line); }
.package strong { margin-inline-end: auto; font-size: 15px; font-weight: 600; }
.package a { font-size: 13px; gap: 5px; border-radius: 8px; padding: 9px 10px; }
.package small { font-size: 12px; font-variant-numeric: tabular-nums; font-weight: 400; }
.package .installer, .package a:hover { background: var(--tint); color: var(--blue); }
.package .installer:hover { color: white; background: #165dff; }
.checksum { display: flex; justify-content: flex-end; margin-top: 14px; }
.checksum a { font-size: 12px; }
.warning { margin-bottom: 18px; gap: 10px; padding: 20px; background: var(--tint); font-size: 14px; border-radius: 12px; flex-wrap: wrap; }
.warning a, .warning button { display: inline-flex; gap: 5px; align-items: center; color: var(--blue); }
.notes { margin-top: 44px; }
.markdown { padding-top: 10px; border-top: 1px solid var(--line); color: var(--muted); font-size: 15px; line-height: 1.85; overflow-wrap: anywhere; }
.markdown :deep(:is(h1,h2,h3,h4)) { color: var(--ink); font-size: 18px; margin: 24px 0 8px; font-weight: 600; }
.markdown :deep(strong) { font-weight: 600; color: var(--ink); }
.markdown :deep(ul) { list-style: disc; }
.markdown :deep(ol) { list-style: decimal; }
.markdown :deep(li) { margin: 10px 0 10px 22px; padding-left: 4px; }
.markdown :deep(li::marker) { color: var(--blue); }
.markdown :deep(code) { color: var(--ink); background: var(--ui-bg-muted); border-radius: 4px; font-size: .9em; padding: 2px 5px; }
.markdown :deep(pre) { max-width: 100%; overflow: auto; }
.credits { gap: 18px; margin-block: 36px 62px; flex-wrap: wrap; }
.credits a { font-size: 13px; }
@media (max-width: 1080px) {
  main { padding: 0 24px; }
  .package { gap: 5px; }
  article { padding-inline: 20px; }
  .package a { padding-inline: 7px; }
}
@media (max-width: 900px) {
  main { max-width: 720px; }
  .hero { grid-template-columns: 1fr; padding-block: 42px; gap: 32px; }
  .intro > p { max-width: none; }
  .systems { grid-template-columns: 1fr; gap: 15px; }
  .intro h1 { margin-top: 19px; }
  .actions { margin-top: 22px; }
}
@media (max-width: 560px) {
  main { padding-inline: 18px; }
  .product img { width: 54px; }
  .hero { padding-block: 32px; gap: 26px; }
  .button { padding-inline: 14px; min-height: 44px; font-size: 14px; gap: 7px; }
  .preview { border-radius: 16px; }
  .preview img { border-radius: 5px; }
  .preview span { right: 6px; bottom: 6px; width: 25px; height: 25px; }
  h2 { font-size: 22px; }
  .section-title { margin-bottom: 15px; }
  .section-title a { font-size: 13px; }
  article { padding: 17px 15px 4px; }
  article h3 { font-size: 20px; }
  .package strong { font-size: 14px; }
  .package a { min-width: 68px; flex-direction: column; gap: 0; font-size: 13px; padding: 4px 6px; }
  .package a svg { display: none; }
  .package small { font-size: 11px; }
  .notes { margin-top: 32px; }
}
</style>
