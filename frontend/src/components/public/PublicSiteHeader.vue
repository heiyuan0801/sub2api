<template>
  <header
    class="public-header"
    :class="{ 'landing-header': isLanding }"
    @keydown.esc="closeMobileNavigation"
    @pointerover="prefetchLink"
    @focusin="prefetchLink"
  >
    <div ref="headerRow" class="public-header-inner">
      <RouterLink :to="localizedPublicPath('/home', locale)" class="public-brand" :aria-label="t('publicSite.nav.homeLabel', { siteName })">
        <img :src="siteLogo || '/logo.svg'" alt="" />
        <span :title="siteName">{{ brandName }}</span>
      </RouterLink>

      <form v-if="isLanding && showModels" class="public-search landing-search" role="search" @submit.prevent="searchModels">
        <Icon name="search" size="sm" aria-hidden="true" />
        <input ref="landingSearch" v-model="marketQuery" type="search" :aria-label="t('publicSite.models.searchLabel')" :placeholder="t('publicSite.models.searchLabel')" />
        <kbd aria-hidden="true">{{ shortcut }}</kbd>
      </form>

      <div class="public-navigation-and-tools" :class="{ 'is-open': mobileOpen }">
        <nav v-if="isLanding" id="public-navigation" class="public-navigation" :class="{ 'is-open': mobileOpen }" :aria-label="t('publicSite.nav.mainNavigation')">
          <RouterLink v-if="showModels" :to="localizedPublicPath('/model-plaza', locale)" @click="mobileOpen = false">{{ t('publicSite.market.heading') }}</RouterLink>
          <ADropdown v-for="group in landingMenus" :key="group.label" position="bl" trigger="click">
            <button type="button" class="landing-menu-trigger">
              {{ group.label }} <Icon name="chevronDown" size="xs" aria-hidden="true" />
            </button>
            <template #content>
              <div class="landing-menu-items">
                <ADoption v-for="item in group.items" :key="item.label" class="!p-0">
                  <a v-if="typeof item.to === 'string' && item.to.startsWith('#')" :href="item.to" @click="mobileOpen = false">{{ item.label }}</a>
                  <RouterLink v-else :to="item.to" @click="mobileOpen = false">{{ item.label }}</RouterLink>
                </ADoption>
              </div>
            </template>
          </ADropdown>
          <a href="#quick-start" @click="mobileOpen = false">API</a>
          <RouterLink :to="localizedPublicPath('/docs', locale)" @click="mobileOpen = false">{{ t('docs.title') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/download', locale)" @click="mobileOpen = false">{{ t('publicPortal.nav.download') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/blog', locale)" @click="mobileOpen = false">{{ t('blog.title') }}</RouterLink>
          <RouterLink v-if="showModels" :to="localizedPublicPath('/model-plaza', locale)" @click="mobileOpen = false">{{ copy.pricing }}</RouterLink>
        </nav>
        <nav v-else id="public-navigation" class="public-navigation" :class="{ 'is-open': mobileOpen }" :aria-label="t('publicSite.nav.mainNavigation')">
          <RouterLink :to="localizedPublicPath('/home', locale)" @click="mobileOpen = false">{{ t('publicSite.market.home') }}</RouterLink>
          <RouterLink v-if="showModels" :to="localizedPublicPath('/model-plaza', locale)" @click="mobileOpen = false">{{ t('publicSite.market.heading') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/quickstart', locale)" @click="mobileOpen = false">{{ t('publicPortal.nav.quickstart') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/docs', locale)" @click="mobileOpen = false">{{ t('docs.title') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/download', locale)" @click="mobileOpen = false">{{ t('publicPortal.nav.download') }}</RouterLink>
          <RouterLink :to="localizedPublicPath('/blog', locale)" @click="mobileOpen = false">{{ t('blog.title') }}</RouterLink>
          <div ref="moreGroup" class="public-more" @focusout="leaveMore" @keydown.esc="closeFallback">
            <button
              ref="moreButton" type="button" class="more-trigger"
              :aria-expanded="moreOpen" :aria-controls="moreId"
              :popovertarget.attr="usePopover ? moreId : undefined"
              @click="toggleFallback"
            >
              {{ t('common.more') }} <ChevronDown :size="14" aria-hidden="true" />
            </button>
            <div
              :id="moreId" ref="morePanel" class="more-links" :class="{ 'is-open': moreOpen }"
              :popover.attr="usePopover ? 'auto' : undefined"
              @toggle="onMoreToggle" @click="closeMore"
            >
              <RouterLink to="/playground">
                <Terminal :size="16" aria-hidden="true" />{{ t('nav.playground') }}
              </RouterLink>
              <a v-if="statusPageUrl" :href="statusPageUrl" target="_blank" rel="noopener noreferrer">
                <Activity :size="16" aria-hidden="true" />{{ t('publicPortal.nav.serviceStatus') }}
                <Icon name="externalLink" size="xs" class="ms-auto" aria-hidden="true" />
              </a>
              <RouterLink v-else :to="localizedPublicPath('/status', locale)">
                <Activity :size="16" aria-hidden="true" />{{ t('publicPortal.nav.serviceStatus') }}
              </RouterLink>
              <RouterLink v-if="showMonitor" to="/monitor">
                <Radio :size="16" aria-hidden="true" />{{ t('nav.channelStatus') }}
              </RouterLink>
              <RouterLink :to="localizedPublicPath('/support', locale)">
                <Headphones :size="16" aria-hidden="true" />{{ t('publicPortal.nav.support') }}
              </RouterLink>
              <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">
                <BookOpen :size="16" aria-hidden="true" />{{ t('publicSite.nav.helpCenter') }}
                <Icon name="externalLink" size="xs" class="ms-auto" aria-hidden="true" />
              </a>
            </div>
          </div>
          <RouterLink v-if="registrationEnabled && !authStore.isAuthenticated" class="mobile-register" to="/register" @click="mobileOpen = false">{{ t('publicSite.nav.register') }}</RouterLink>
        </nav>

        <div class="public-header-actions">
          <form v-if="showModels && !isLanding" class="public-search" role="search" @submit.prevent="searchModels">
            <Icon name="search" size="sm" />
            <input v-model="marketQuery" type="search" :aria-label="t('publicSite.models.searchLabel')" :placeholder="t('publicSite.models.searchLabel')" />
          </form>
          <AnnouncementBell v-if="authStore.isAuthenticated" class="public-notifications" />
          <LocaleSwitcher compact class="public-language" :locale-paths="localePaths" />
          <div v-if="isLanding" class="landing-themes" role="group" :aria-label="copy.systemTheme">
            <button v-for="choice in themeChoices" :key="choice.mode" type="button" :aria-label="choice.label" :title="choice.label" :aria-pressed="themeMode === choice.mode" @click="applyTheme(choice.mode)">
              <component :is="choice.icon" :size="15" aria-hidden="true" />
            </button>
          </div>
          <button v-else type="button" class="public-icon-button" :aria-label="isDark ? t('publicSite.nav.lightMode') : t('publicSite.nav.darkMode')" @click="applyTheme(isDark ? 'light' : 'dark')">
            <Icon :name="isDark ? 'moon' : 'sun'" size="sm" />
          </button>
          <ThemeConfigDrawer v-if="themeStore" :show-layout-options="false" />
          <Button v-if="authStore.isAuthenticated" as-child variant="default" size="sm" class="public-header-primary"><RouterLink :to="dashboardTarget">{{ t('publicSite.nav.enterConsole') }}</RouterLink></Button>
          <template v-else>
            <Button as-child variant="ghost" size="sm" class="public-header-login"><RouterLink :to="loginTarget">{{ t('publicSite.nav.login') }}</RouterLink></Button>
            <Button v-if="registrationEnabled" as-child variant="default" size="sm" class="public-header-primary"><RouterLink to="/register">{{ t('publicSite.nav.register') }}</RouterLink></Button>
            <Button v-else-if="isLanding" as-child variant="default" size="sm" class="public-header-primary"><RouterLink to="/keys">{{ t('publicHome.actions.getStarted') }}</RouterLink></Button>
          </template>
        </div>
      </div>
      <WebsiteStatusLink v-if="isLanding" live class="landing-website-status" />
      <button ref="menuButton" type="button" class="public-icon-button public-menu-toggle" :aria-expanded="mobileOpen" aria-controls="public-navigation" :aria-label="mobileOpen ? t('publicSite.nav.closeNavigation') : t('publicSite.nav.openNavigation')" @click="mobileOpen = !mobileOpen">
        <Icon :name="mobileOpen ? 'x' : 'menu'" size="sm" />
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { getActivePinia } from 'pinia'
import { Activity, BookOpen, ChevronDown, Headphones, Monitor, Moon, Radio, Sun, Terminal } from '@lucide/vue'
import { onClickOutside, useResizeObserver } from '@vueuse/core'
import ADropdown from '@arco-design/web-vue/es/dropdown'
import '@arco-design/web-vue/es/dropdown/style/css.js'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { prefetchPath } from '@/composables/useRoutePrefetch'
const ADoption = ADropdown.Option
import { useI18n } from 'vue-i18n'
import { localizedPublicPath, type LocaleCode } from '@/i18n/localeConfig'
import Icon from '@/components/icons/Icon.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import ThemeConfigDrawer from '@/components/common/ThemeConfigDrawer.vue'
import WebsiteStatusLink from '@/components/user/monitor/WebsiteStatusLink.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore, type ThemeMode } from '@/stores/theme'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { sanitizeUrl } from '@/utils/url'
import { landingCopy } from './home/landingCopy'

const props = defineProps<{ variant?: 'landing'; localePaths?: Partial<Record<LocaleCode, string>> }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const marketQuery = ref('')
const appStore = useAppStore()
const authStore = useAuthStore()
const mobileOpen = ref(false)
const menuButton = ref<HTMLButtonElement | null>(null)
const landingSearch = ref<HTMLInputElement | null>(null)
const isLanding = computed(() => props.variant === 'landing')
const copy = computed(() => landingCopy(locale.value))
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘K' : 'Ctrl K'
const themeStore = getActivePinia() ? useThemeStore() : null
const savedTheme = localStorage.getItem('theme')
const fallbackThemeMode = ref<ThemeMode>(savedTheme === 'dark' || savedTheme === 'light' ? savedTheme : 'system')
const fallbackIsDark = ref(document.documentElement.classList.contains('dark'))
const systemTheme = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
  ? window.matchMedia('(prefers-color-scheme: dark)')
  : null
const themeMode = computed<ThemeMode>(() => (themeStore ? themeStore.mode : fallbackThemeMode.value))
const isDark = computed<boolean>(() => (themeStore ? themeStore.isDark : fallbackIsDark.value))
const settings = computed(() => appStore.cachedPublicSettings)
const siteName = computed(() => settings.value?.site_name || appStore.siteName || 'Sub2API')
// Keep the full configured title available without putting a site tagline in the toolbar.
const brandName = computed(() => siteName.value.split(/\s+[–—-]\s+/, 1)[0] || siteName.value)
const siteLogo = computed(() => sanitizeUrl(settings.value?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(settings.value?.doc_url || appStore.docUrl || ''))
const statusPageUrl = computed(() => sanitizeUrl(settings.value?.status_page_url ?? 'https://status.weilai.chat/status/weilai'))
const registrationEnabled = computed(() => settings.value?.registration_enabled === true)
const showModels = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza) && (authStore.isAuthenticated || settings.value?.model_plaza_require_auth !== true))
const showMonitor = computed(() => isFeatureFlagEnabled(FeatureFlags.channelMonitor))
const dashboardPath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const dashboardTarget = computed(() => authStore.isAuthenticated ? dashboardPath.value : { path: '/login', query: { redirect: '/dashboard' } })
const loginTarget = computed(() => ({ path: '/login', query: { redirect: route.name === 'ModelPlaza' ? route.fullPath : '/dashboard' } }))
const themeChoices = computed(() => [
  { mode: 'light', label: t('publicSite.nav.lightMode'), icon: Sun },
  { mode: 'dark', label: t('publicSite.nav.darkMode'), icon: Moon },
  { mode: 'system', label: copy.value.systemTheme, icon: Monitor },
] as const)
const landingMenus = computed(() => [
  { label: copy.value.products, items: [
    { label: t('publicHome.services.title'), to: '#features' },
    { label: t('publicHome.quickstart.createKey.title'), to: '/keys' },
    { label: t('publicHome.actions.dashboard'), to: dashboardTarget.value },
  ] },
  { label: copy.value.resources, items: [
    { label: t('publicPortal.nav.quickstart'), to: localizedPublicPath('/quickstart', locale.value) },
    { label: t('publicSite.nav.apiDocs'), to: localizedPublicPath('/docs/api', locale.value) },
    { label: t('blog.title'), to: localizedPublicPath('/blog', locale.value) },
    { label: t('publicPortal.nav.serviceStatus'), to: localizedPublicPath('/status', locale.value) },
    { label: t('publicPortal.nav.support'), to: localizedPublicPath('/support', locale.value) },
    { label: t('publicPortal.nav.terms'), to: localizedPublicPath('/terms', locale.value) },
    ...(showMonitor.value ? [{ label: t('nav.channelStatus'), to: '/monitor' }] : []),
    { label: t('publicSite.footer.usage'), to: '/key-usage' },
  ] },
])

const headerRow = ref<HTMLElement>()
const compact = ref(false)
const moreId = useId()
const moreGroup = ref<HTMLElement>()
const moreButton = ref<HTMLButtonElement>()
const morePanel = ref<HTMLElement>()
const moreOpen = ref(false)
const nativePopover = typeof HTMLElement !== 'undefined' && 'popover' in HTMLElement.prototype &&
  typeof CSS !== 'undefined' && CSS.supports('position-area: block-end')
const usePopover = computed(() => !compact.value && nativePopover)

function onMoreToggle(event: Event) {
  moreOpen.value = (event as ToggleEvent).newState === 'open'
}

function closeMore() {
  if (morePanel.value?.hasAttribute('popover')) morePanel.value.hidePopover()
  moreOpen.value = false
  mobileOpen.value = false
}

function leaveMore(event: FocusEvent) {
  if (moreOpen.value && event.relatedTarget instanceof Node && !moreGroup.value?.contains(event.relatedTarget)) closeMore()
}

// Older browsers keep the disclosure attached to the trigger with absolute positioning.
function toggleFallback() {
  if (!usePopover.value) moreOpen.value = !moreOpen.value
}
function closeFallback() {
  if (usePopover.value || !moreOpen.value) return
  closeMore()
  moreButton.value?.focus()
}
if (!nativePopover && !isLanding.value) {
  onClickOutside(moreGroup, () => { moreOpen.value = false })
}

// Measure the actual translated links and account controls. First reclaim the search
// field, then switch to the existing mobile menu if the row still does not fit.
function fitNavigation() {
  const row = headerRow.value
  if (!row) return
  const header = row.parentElement!
  const last = row.querySelector<HTMLElement>(isLanding.value ? '.landing-website-status' : '.public-header-actions')
  if (!last) return
  header.removeAttribute('data-compact')
  header.removeAttribute('data-hide-search')
  const edge = row.getBoundingClientRect().right - parseFloat(getComputedStyle(row).paddingRight)
  const fits = () => last.getBoundingClientRect().right <= edge + 1
  if (!fits()) header.toggleAttribute('data-hide-search', true)
  compact.value = !fits()
  header.toggleAttribute('data-compact', compact.value)
}

function prefetchLink(event: Event) {
  const target = event.target instanceof Element ? event.target.closest('a') : null
  if (target?.origin === window.location.origin && !target.hash) {
    prefetchPath(target.pathname + target.search)
  }
}

function searchModels() {
  const search = marketQuery.value.trim()
  void router.push({ path: '/model-plaza', query: { ...(search ? { search } : {}), ...(locale.value !== 'en' ? { lang: locale.value } : {}) } })
}

function synchronizeTheme() {
  if (themeStore) return
  fallbackIsDark.value =
    fallbackThemeMode.value === 'dark' ||
    (fallbackThemeMode.value === 'system' && Boolean(systemTheme?.matches))
  document.documentElement.classList.toggle('dark', fallbackIsDark.value)
  if (fallbackIsDark.value) document.body.setAttribute('arco-theme', 'dark')
  else document.body.removeAttribute('arco-theme')
}

function applyTheme(mode: ThemeMode) {
  if (themeStore) {
    themeStore.setMode(mode)
    return
  }
  fallbackThemeMode.value = mode
  if (mode === 'system') localStorage.removeItem('theme')
  else localStorage.setItem('theme', mode)
  synchronizeTheme()
}

function focusLandingSearch(event: KeyboardEvent) {
  const input = landingSearch.value
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k' && input?.offsetWidth) {
    event.preventDefault()
    input.focus()
  }
}

function closeMobileNavigation() {
  if (!mobileOpen.value) return
  mobileOpen.value = false
  menuButton.value?.focus()
}

watch([() => route.fullPath, compact], closeMore)
watch([locale, siteName, showModels, registrationEnabled, () => authStore.isAuthenticated], fitNavigation, { flush: 'post' })
const navLinks = computed(() => headerRow.value?.querySelector<HTMLElement>('nav'))
const actions = computed(() => headerRow.value?.querySelector<HTMLElement>('.public-header-actions'))
useResizeObserver([headerRow, navLinks, actions], fitNavigation)
onMounted(() => {
  fitNavigation()
  if (!appStore.publicSettingsLoaded) void appStore.fetchPublicSettings()
  if (!themeStore) systemTheme?.addEventListener?.('change', synchronizeTheme)
  if (isLanding.value) document.addEventListener('keydown', focusLandingSearch)
})
onBeforeUnmount(() => {
  if (!themeStore) systemTheme?.removeEventListener?.('change', synchronizeTheme)
  document.removeEventListener('keydown', focusLandingSearch)
})
</script>

<style scoped>
.public-header {
  --public-nav-bg: rgb(255 255 255 / 92%);
  --public-nav-panel: #ffffff;
  --public-nav-ink: #1d2129;
  --public-nav-muted: #4e5969;
  --public-nav-line: #e5e8ef;
  --public-nav-hover: rgb(22 93 255 / 6%);
  --public-nav-accent: #165dff;
  position: sticky;
  top: 0;
  z-index: 40;
  border-bottom: 1px solid var(--public-nav-line);
  background: var(--public-nav-bg);
  color: var(--public-nav-ink);
  backdrop-filter: saturate(160%) blur(20px);
}
.dark .public-header {
  --public-nav-bg: rgb(20 27 41 / 92%);
  --public-nav-panel: #171f2e;
  --public-nav-ink: #edf2fa;
  --public-nav-muted: #9aa7bd;
  --public-nav-line: #253147;
  --public-nav-hover: rgb(64 128 255 / 12%);
  --public-nav-accent: #4080ff;
}
.public-header-inner {
  display: flex;
  align-items: center;
  gap: clamp(12px, 2vw, 30px);
  max-width: 1320px;
  min-height: 54px;
  margin-inline: auto;
  padding-inline: clamp(16px, 3vw, 36px);
}
.public-brand {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  gap: 9px;
  min-width: 0;
  font-size: 16px;
  font-weight: 600;
  letter-spacing: -.025em;
}
.public-brand img { width: 25px; height: 25px; flex: none; object-fit: contain; }
.public-brand > span { max-width: 185px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.public-navigation {
  display: flex;
  align-items: center;
  gap: clamp(7px, 1vw, 18px);
  margin-inline: auto;
}
.public-navigation a, .more-trigger {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 34px;
  padding: 4px;
  border-radius: 8px;
  color: var(--public-nav-muted);
  font-size: 13px;
  white-space: nowrap;
}
.public-navigation a:hover, .more-trigger:hover { color: var(--public-nav-ink); }
.public-more { position: relative; }
.more-trigger[aria-expanded="true"], .public-more:has([aria-current="page"]) .more-trigger {
  color: var(--public-nav-accent);
  font-weight: 600;
}
.more-trigger[aria-expanded="true"] svg { transform: rotate(180deg); }
.more-links {
  display: none;
  position: absolute;
  inset: 100% auto auto 0;
  width: max-content;
  min-width: 178px;
  margin: 8px 0 0;
  padding: 6px;
  border: 1px solid var(--public-nav-line);
  border-radius: 13px;
  background: var(--public-nav-panel);
  color: var(--public-nav-ink);
  box-shadow: 0 10px 32px #10182814, 0 2px 6px #10182808;
}
.more-links[popover] {
  inset: auto;
  position-area: block-end span-inline-end;
  position-try-fallbacks: flip-inline, flip-block;
  height: auto;
}
.more-links:not([popover]).is-open { display: grid; }
.more-links:popover-open { display: grid; }
.more-links a { gap: 10px; min-height: 39px; padding-inline: 11px; }
.more-links a:hover, .more-links a:focus-visible { background: var(--public-nav-hover); }
.public-header:not(.landing-header) .public-navigation > a[aria-current="page"] {
  color: var(--public-nav-accent);
  background: var(--public-nav-hover);
  font-weight: 600;
}
.public-navigation a.router-link-exact-active:not([href*="#"]) {
  color: var(--public-nav-accent);
  font-weight: 600;
}
.public-header-actions { display: flex; align-items: center; gap: 6px; }
.public-navigation-and-tools { display: contents; }
.public-search {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 154px;
  padding-inline: 10px;
  border: 1px solid var(--public-nav-line);
  border-radius: 999px;
  color: var(--public-nav-muted);
}
.public-search input {
  width: 100%;
  min-width: 0;
  padding: 6px 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--public-nav-ink);
  font-size: 12px;
  box-shadow: none;
}
.public-search:focus-within,
.public-header :is(a, button):focus-visible {
  outline: 2px solid #0071e3;
  outline-offset: 2px;
}
.public-icon-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 32px;
  height: 34px;
  border-radius: 999px;
  color: var(--public-nav-muted);
}
.public-icon-button:hover { background: var(--public-nav-hover); }
.public-header-primary {
  border-radius: 8px;
  background: #165dff;
  color: #fff;
  font-weight: 500;
}
.public-header-primary:hover { background: #0e42d2; color: #fff; }
.public-header-login { border-radius: 999px; color: var(--public-nav-muted); }
.public-menu-toggle, .public-navigation .mobile-register { display: none; }
.public-language :deep(button) { color: var(--public-nav-muted); }

@media (min-width: 761px) {
  .public-header:not(.landing-header) .public-header-inner { min-height: 64px; gap: clamp(16px, 1.8vw, 28px); }
  .public-header:not(.landing-header):not([data-compact]) .public-navigation { gap: clamp(4px, .65vw, 12px); }
  .public-header:not(.landing-header):not([data-compact]) .public-navigation > a, .more-trigger { padding-inline: 9px; }
}
.public-header-actions, .landing-menu-trigger { white-space: nowrap; }
.public-header:not([data-compact]) :is(.public-navigation, .public-header-actions, .public-search) { flex: none; }
.public-header[data-hide-search] .public-search { display: none; }
.public-header[data-compact] .more-trigger { display: none; }
.public-header[data-compact] .public-menu-toggle { display: inline-flex; }
.public-header[data-compact] .public-header-actions { margin-inline-start: auto; }
.public-header[data-compact] .public-navigation {
  position: absolute;
  top: 100%;
  inset-inline: 0;
  display: none;
  align-items: stretch;
  flex-direction: column;
  gap: 4px;
  max-height: calc(100dvh - 64px);
  overflow: auto;
  padding: 12px 16px 18px;
  border-bottom: 1px solid var(--public-nav-line);
  background: var(--public-nav-panel);
}
.public-header[data-compact] .public-navigation.is-open { display: flex; }
.public-header[data-compact] .public-more .more-links {
  display: grid;
  position: static;
  gap: 4px;
  width: auto;
  min-width: 0;
  margin: 4px 0 0;
  padding: 6px 0 0;
  border: none;
  border-top: 1px solid var(--public-nav-line);
  border-radius: 0;
  box-shadow: none;
}
.public-header[data-compact] .public-navigation a { min-height: 44px; padding-inline: 12px; }
.public-header[data-compact] .public-navigation a:hover { background: var(--public-nav-hover); }
@media (max-width: 480px) {
  .public-header-inner { gap: 6px; padding-inline: 12px; }
  .public-brand { flex: 1 1 0; gap: 6px; }
  .public-brand > span { min-width: 0; }
  .public-header-actions { flex: none; gap: 2px; }
  .public-header-actions :is(.public-header-primary, .public-header-login) { padding-inline: 8px; }
  .public-notifications { display: none; }
}
@media (max-width: 380px) {
  .public-header:not(.landing-header) .public-header-actions .public-header-login + .public-header-primary { display: none; }
  .public-navigation .mobile-register { display: inline-flex; }
}
.landing-header {
  top: 8px;
  margin: 8px 8px 0;
  border: 1px solid var(--gateway-line);
  border-radius: 17px;
  background: color-mix(in srgb, var(--gateway-surface) 88%, transparent);
  color: var(--gateway-ink);
  box-shadow: 0 1px 2px #00000006;
}
.landing-header .public-header-inner {
  gap: clamp(10px, 1.2vw, 16px);
  max-width: none;
  min-height: 68px;
  padding-inline: 19px;
}
.landing-header .public-brand { gap: 6px; font-size: 20px; font-weight: 700; }
.landing-header .public-brand img { width: 24px; height: 24px; }
.landing-header .public-navigation {
  column-gap: clamp(6px, 1vw, 18px);
  margin-inline: 0 auto;
}
.landing-header .public-navigation :is(a.router-link-exact-active, a, button) {
  color: var(--gateway-muted);
  font-weight: 450;
}
.landing-header .public-navigation :is(a, button):hover { color: var(--gateway-ink); }
.landing-menu-trigger {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 34px;
  padding-inline: 4px;
  border-radius: 8px;
  font-size: 13px;
}
.landing-menu-items {
  z-index: 45;
  min-width: 165px;
  padding: 5px;
  border: 1px solid var(--gateway-line);
  border-radius: 10px;
  background: var(--gateway-surface);
  color: var(--gateway-ink);
  box-shadow: 0 10px 24px #00000013;
  font-size: 13px;
}
.landing-menu-items a { display: block; padding: 8px 11px; border-radius: 6px; }
.landing-menu-items a[data-highlighted] { outline: none; background: var(--gateway-soft); }
.landing-header .public-search {
  width: clamp(125px, 13vw, 183px);
  min-height: 34px;
  border-color: var(--gateway-line);
  background: var(--gateway-surface);
  box-shadow: 0 1px 5px #0000000d;
}
.landing-search kbd {
  flex: none;
  padding: 2px 4px;
  border: 1px solid var(--gateway-line);
  border-radius: 5px;
  background: var(--gateway-soft);
  font-size: 10px;
  line-height: 1.25;
}
.landing-header .public-header-actions { gap: 8px; }
.landing-themes {
  display: flex;
  align-items: center;
  padding: 2px;
  border: 1px solid var(--gateway-line);
  border-radius: 999px;
  background: var(--gateway-surface);
}
.landing-themes button {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  color: var(--gateway-muted);
}
.landing-themes button[aria-pressed=true],
.landing-themes button:hover { background: var(--gateway-soft); color: var(--gateway-ink); }
.landing-header .public-header-primary {
  min-height: 36px;
  border-radius: 8px;
  background: var(--gateway-ink);
  color: var(--gateway-surface);
}
.landing-header .public-header-primary:hover { opacity: .88; }
.landing-header :is(a,button):focus-visible,
.landing-header .public-search:focus-within { outline-color: var(--gateway-accent); }
.landing-header[data-compact] .public-menu-toggle { display: inline-flex; }
.landing-header[data-compact] .public-header-inner { min-height: 48px; }
.landing-header[data-compact] .landing-website-status { margin-inline-start: auto; }
.landing-header[data-compact] .public-navigation-and-tools {
  position: absolute;
  top: calc(100% + 6px);
  inset-inline: 0;
  display: none;
  max-height: calc(100dvh - 76px);
  overflow: auto;
  padding: 9px;
  border: 1px solid var(--gateway-line);
  border-radius: 14px;
  background: var(--gateway-surface);
}
.landing-header[data-compact] .public-navigation-and-tools.is-open { display: block; }
.landing-header[data-compact] .public-navigation {
  position: static;
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 3px;
  padding: 0;
  margin: 0;
  border: 0;
  background: transparent;
}
.landing-header[data-compact] .public-navigation :is(a,.landing-menu-trigger) {
  justify-content: flex-start;
  min-height: 42px;
  padding-inline: 11px;
}
.landing-header[data-compact] .public-header-actions {
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 8px;
  padding: 9px 3px 2px;
  border-top: 1px solid var(--gateway-line);
}
@media (max-width: 600px) {
  .landing-header { border-radius: 13px; }
  .landing-header .public-header-inner { gap: 8px; padding-inline: 13px; }
  .landing-header .public-brand { font-size: 18px; }
  .landing-header .public-brand > span { max-width: 65vw; }
}
@media (max-width: 370px) {
  .landing-header .public-header-login { padding-inline: 4px; }
  .landing-header .public-header-actions { gap: 3px; }
}
</style>
