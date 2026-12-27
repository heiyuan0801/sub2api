<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <RouterLink v-else :to="localizedPublicPath('/docs', locale)" :title="t('docs.title')" :aria-label="t('docs.title')" class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800">
            <Icon name="book" size="md" />
          </RouterLink>
          <RouterLink
            :to="localizedPublicPath('/download', locale)"
            :title="t('publicPortal.nav.download')"
            :aria-label="t('publicPortal.nav.download')"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            <Download class="size-4" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('publicPortal.nav.download') }}</span>
          </RouterLink>
          <RouterLink
            :to="localizedPublicPath('/blog', locale)"
            :title="t('blog.title')"
            :aria-label="t('blog.title')"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            <Newspaper class="size-4" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('blog.title') }}</span>
          </RouterLink>
          <router-link
            v-if="showModelPlazaEntry"
            :to="localizedPublicPath('/model-plaza', locale)"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
          <div v-if="annualTitle" class="mb-3">
            <RouterLink class="inline-flex items-center gap-2 rounded-full bg-indigo-50 px-4 py-2 text-sm font-medium text-indigo-700 dark:bg-indigo-950 dark:text-indigo-200" to="/annual-report">
              ✦ {{ annualTitle }} <ArrowRight :size="14" />
            </RouterLink>
          </div>
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default public home; custom and compact home settings take precedence. -->
  <div v-else class="public-home">
    <PublicSiteHeader variant="landing" />

    <main>
      <section class="gateway-hero" aria-labelledby="hero-heading">
        <div class="home-shell hero-layout">
          <div class="hero-copy">
            <div class="hero-news">
              <RouterLink v-if="annualTitle" class="news-link" to="/annual-report">
                <Sparkles :size="15" aria-hidden="true" /> {{ annualTitle }} <ArrowRight :size="14" aria-hidden="true" />
              </RouterLink>
              <RouterLink
                v-if="showModelPlazaEntry && featuredModel"
                :to="modelLink(featuredModel)"
                class="featured-model-announcement news-link"
                :aria-label="t('publicHome.announcement.label', { model: featuredModel })"
                @pointerenter="prefetchPath(modelLink(featuredModel))"
                @focus="prefetchPath(modelLink(featuredModel))"
              >
                <span class="news-badge"><Sparkles :size="14" aria-hidden="true" />{{ t('publicHome.announcement.newModel') }}</span>
                <span class="news-model">{{ featuredModel }}</span>
                <ArrowRight :size="14" aria-hidden="true" />
              </RouterLink>
              <RouterLink v-else-if="!annualTitle" class="news-link" :to="localizedPublicPath('/quickstart', locale)">
                <Terminal :size="15" aria-hidden="true" />{{ landing.guide }}<ArrowRight :size="14" aria-hidden="true" />
              </RouterLink>
            </div>

            <h1 id="hero-heading" :lang="locale">
              <span>{{ landing.title[0] }}</span>
              <span>{{ landing.title[1] }}<strong>{{ landing.title[2] }}</strong></span>
            </h1>
            <p class="hero-description">{{ heroSubtitle }}</p>
            <div class="hero-actions">
              <RouterLink
                to="/keys"
                class="hero-action hero-action-primary"
                @pointerenter="prefetchPath('/keys')"
                @focus="prefetchPath('/keys')"
              >
                {{ landing.getKey }} <ArrowRight :size="18" aria-hidden="true" />
              </RouterLink>
              <RouterLink
                :to="explorePath"
                class="hero-action"
                @pointerenter="prefetchPath(explorePath)"
                @focus="prefetchPath(explorePath)"
              >
                <Icon :name="showModelPlazaEntry ? 'grid' : 'terminal'" size="md" aria-hidden="true" />
                {{ showModelPlazaEntry ? t('publicSite.market.explore') : t('nav.playground') }}
              </RouterLink>
            </div>
            <button
              type="button"
              class="hero-endpoint"
              :aria-label="t('publicPortal.quickstart.copyBaseUrl')"
              :title="baseUrlV1"
              @click="copyToClipboard(baseUrlV1)"
            >
              <Terminal :size="16" aria-hidden="true" />
              <code>{{ baseUrlV1 }}</code>
              <Check v-if="copied" class="text-success" :size="15" aria-hidden="true" />
              <Copy v-else :size="15" aria-hidden="true" />
            </button>
          </div>
          <GatewayIllustration :providers="providers" />
        </div>
      </section>

      <nav v-if="providers.length" class="provider-band" :aria-label="t('publicSite.market.providers')">
        <div class="home-shell provider-row">
          <RouterLink class="model-count" :to="explorePath">
            <strong>{{ catalogModels.length.toLocaleString(locale) }}</strong>
            {{ t('publicSite.market.availableModels') }}
            <ArrowUpRight :size="16" aria-hidden="true" />
          </RouterLink>
          <ul>
            <li v-for="provider in providers.slice(0, 6)" :key="provider.name">
              <RouterLink :to="provider.path">
                <PlatformIcon :platform="(provider.name === 'claude' ? 'anthropic' : provider.name) as GroupPlatform" size="lg" aria-hidden="true" />
                {{ platformLabel(provider.name) }}
              </RouterLink>
            </li>
          </ul>
        </div>
      </nav>

      <section id="quick-start" class="home-shell connect-section" aria-labelledby="connect-title">
        <div class="connect-intro">
          <p class="section-tag"><Code2 :size="17" aria-hidden="true" />{{ t('publicHome.quickstart.eyebrow') }}</p>
          <h2 id="connect-title">{{ t('publicHome.quickstart.title') }}</h2>
          <ol class="connect-steps">
            <li v-for="step in connectionSteps" :key="step.label">
              <RouterLink :to="step.to">
                {{ step.label }} <ArrowUpRight :size="15" aria-hidden="true" />
              </RouterLink>
              <p>{{ step.description }}</p>
            </li>
          </ol>
        </div>
        <GatewayCodeTerminal
          :gateway-root="gatewayRoot"
          :featured-model="exampleModel"
          :claude-model="claudeModel"
          :show-model-plaza="showModelPlazaEntry"
          :stats="showModelPlazaEntry && marketData ? catalogStats : []"
        />
      </section>

      <GatewaySavingsCalculator
        v-if="canLoadFeaturedModel && marketGroups.length"
        :groups="marketGroups"
        :start-path="startPath"
        :is-authenticated="isAuthenticated"
      />

      <GatewayHomeFeatures
        :site-name="siteName"
        :groups="marketGroups"
        :show-model-plaza="showModelPlazaEntry"
        :show-monitor="showMonitor"
      >
        <details class="dashboard-preview">
          <summary>
            <LayoutDashboard :size="16" aria-hidden="true" />
            {{ demoTitle }}
            <ChevronDown :size="16" aria-hidden="true" />
          </summary>
          <GatewayDashboardDemo :start-path="startPath" :site-name="siteName" :site-logo="siteLogo" />
        </details>
      </GatewayHomeFeatures>
      <GatewayHomeDetails
        :site-name="siteName"
        :providers="providers"
        :model-count="catalogModels.length"
        :group-count="marketGroups.length"
        :show-models="showModelPlazaEntry"
        :show-monitor="showMonitor"
        :gateway-root="gatewayRoot"
        :start-path="startPath"
        :is-authenticated="isAuthenticated"
        :protocols="protocols"
        :request-examples="requestExamples"
      />
    </main>

    <PublicSiteFooter variant="landing" :providers="providers" />
  </div>
</template>

<script setup lang="ts">
import { getAnnualStatus } from '@/api/annual'
import { useClipboard } from '@/composables/useClipboard'
import { prefetchPath } from '@/composables/useRoutePrefetch'
import { isLocaleCode } from '@/i18n/localeConfig'
import { gatewayDemoCopy } from '@/components/public/home/gatewayDemoCopy'
import GatewayCodeTerminal from '@/components/public/home/GatewayCodeTerminal.vue'
import { ArrowRight, ArrowUpRight, Check, ChevronDown, Code2, Copy, Download, LayoutDashboard, Newspaper, Sparkles, Terminal } from '@/components/icons/siteGlyphs'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import GatewayIllustration from '@/components/public/home/GatewayIllustration.vue'
import type { GroupPlatform } from '@/types'

import { ref, computed, defineAsyncComponent, onMounted, onBeforeUnmount, watch } from 'vue'
import { getActivePinia } from 'pinia'
import { useI18n } from 'vue-i18n'
import { localizedPublicPath } from '@/i18n/localeConfig'
import { providerPricingPath } from '@/utils/providerPricing'
import { platformLabel } from '@/utils/platformColors'
import { useAuthStore, useAppStore } from '@/stores'
import { useThemeStore } from '@/stores/theme'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import PublicSiteHeader from '@/components/public/PublicSiteHeader.vue'
import PublicSiteFooter from '@/components/public/PublicSiteFooter.vue'
import GatewayDashboardDemo from '@/components/public/home/GatewayDashboardDemo.vue'
import GatewayHomeFeatures from '@/components/public/home/GatewayHomeFeatures.vue'
import GatewayHomeDetails from '@/components/public/home/GatewayHomeDetails.vue'
import { landingCopy } from '@/components/public/home/landingCopy'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { getModelPlaza, type ModelPlazaResponse, type PlazaModel } from '@/api/modelPlaza'
import { BILLING_MODE_TOKEN } from '@/constants/channel'

const GatewaySavingsCalculator = defineAsyncComponent(() => import('@/components/public/home/GatewaySavingsCalculator.vue'))

const { t, locale } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const landing = computed(() => landingCopy(locale.value))
// Custom and compact home options retain their existing priority and behavior.
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || t('publicHome.siteSubtitle'))
const heroSubtitle = computed(() => {
  const subtitle = appStore.cachedPublicSettings?.site_subtitle?.trim()
  return subtitle && subtitle !== 'Subscription to API Conversion Platform' ? subtitle : landing.value.description
})
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(() => appStore.cachedPublicSettings?.model_plaza_require_auth === true)
const showModelPlazaEntry = computed(() => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value))
const dashboardPath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const registrationEnabled = computed(() => appStore.cachedPublicSettings?.registration_enabled === true)
const startPath = computed(() => isAuthenticated.value ? dashboardPath.value : registrationEnabled.value ? '/register' : '/login')
const explorePath = computed(() => showModelPlazaEntry.value ? localizedPublicPath('/model-plaza', locale.value) : '/playground')
const connectionSteps = computed(() => {
  const account = isAuthenticated.value ? 'dashboard' : registrationEnabled.value ? 'register' : 'login'
  return [
    { to: startPath.value, label: t(`publicHome.quickstart.${account}.title`), description: t(`publicHome.quickstart.${account}.description`) },
    { to: '/keys', label: t('publicHome.quickstart.createKey.title'), description: t('publicHome.quickstart.createKey.description') },
    { to: localizedPublicPath('/quickstart', locale.value), label: t('publicHome.quickstart.connectApp.title'), description: t('publicHome.quickstart.connectApp.description') },
  ]
})
const currentYear = computed(() => new Date().getFullYear())
const featuredModel = ref('')
const marketData = ref<ModelPlazaResponse | null>(null)
const marketGroups = computed(() => marketData.value?.groups ?? [])
const catalogModels = computed(() => {
  const models = new Map<string, PlazaModel>()
  for (const group of marketGroups.value) {
    for (const model of group.models) models.set(`${model.platform}:${model.name}`, model)
  }
  return [...models.values()]
})
const providers = computed(() => {
  const counts = new Map<string, number>()
  for (const model of catalogModels.value) counts.set(model.platform, (counts.get(model.platform) ?? 0) + 1)
  return [...counts].map(([name, count]) => ({
    name,
    count,
    path: modelPlazaRequiresAuth.value || appStore.backendModeEnabled
      ? localizedPublicPath(`/model-plaza?${new URLSearchParams({ search: platformLabel(name) })}`, locale.value)
      : providerPricingPath(name, locale.value),
  })).sort((a, b) => b.count - a.count)
})
const showMonitor = computed(() => isFeatureFlagEnabled(FeatureFlags.channelMonitor))
const catalogStats = computed(() => [
  { value: marketGroups.value.length, label: t('publicSite.market.groups') },
  { value: new Set(marketGroups.value.flatMap(group => group.models.map(model => model.pricing?.billing_mode || BILLING_MODE_TOKEN))).size, label: landing.value.billingModes },
  { value: catalogModels.value.length, label: t('publicSite.market.availableModels') },
  { value: providers.value.length, label: t('publicSite.market.providers') },
])
const modelLink = (name: string) => localizedPublicPath(`/models/${encodeURIComponent(name)}`, locale.value)
const canLoadFeaturedModel = computed(() =>
  !hasHomeContent.value && !compactHomeEnabled.value && showModelPlazaEntry.value &&
  (!appStore.backendModeEnabled || authStore.isAdmin)
)
const featuredModelRefreshInterval = 60_000
let featuredModelMounted = false
let featuredModelRequest: AbortController | null = null
let featuredModelTimer: ReturnType<typeof setTimeout> | null = null
let featuredModelGeneration = 0
let refreshFeaturedModelAfterRequest = false

function clearFeaturedModelTimer() {
  if (featuredModelTimer !== null) {
    clearTimeout(featuredModelTimer)
    featuredModelTimer = null
  }
}

function resetFeaturedModel() {
  clearFeaturedModelTimer()
  featuredModel.value = ''
  marketData.value = null
  featuredModelGeneration++
  refreshFeaturedModelAfterRequest = false
  featuredModelRequest?.abort()
}

async function refreshFeaturedModel() {
  if (!featuredModelMounted || !canLoadFeaturedModel.value || document.visibilityState !== 'visible') return
  clearFeaturedModelTimer()
  // Wait for cancellation/completion before starting another request.
  if (featuredModelRequest) {
    refreshFeaturedModelAfterRequest = true
    return
  }

  const controller = new AbortController()
  const generation = featuredModelGeneration
  featuredModelRequest = controller
  try {
    const data = await getModelPlaza({ signal: controller.signal })
    if (controller.signal.aborted || !featuredModelMounted || generation !== featuredModelGeneration || !canLoadFeaturedModel.value) return
    marketData.value = data
    const latestModel = data.latest_models?.[0]?.name
    featuredModel.value = typeof latestModel === 'string' ? latestModel.trim() : ''
  } catch {
    if (!controller.signal.aborted && featuredModelMounted && generation === featuredModelGeneration) {
      featuredModel.value = ''
      marketData.value = null
    }
  } finally {
    if (featuredModelRequest === controller) featuredModelRequest = null
    if (featuredModelMounted && canLoadFeaturedModel.value && document.visibilityState === 'visible') {
      if (refreshFeaturedModelAfterRequest) {
        refreshFeaturedModelAfterRequest = false
        void refreshFeaturedModel()
      } else {
        featuredModelTimer = setTimeout(() => void refreshFeaturedModel(), featuredModelRefreshInterval)
      }
    }
  }
}

function handleFeaturedModelVisibility() {
  clearFeaturedModelTimer()
  if (document.visibilityState !== 'visible') {
    featuredModelGeneration++
    refreshFeaturedModelAfterRequest = false
    featuredModelRequest?.abort()
    return
  }
  void refreshFeaturedModel()
}

watch(
  [canLoadFeaturedModel, modelPlazaRequiresAuth, isAuthenticated, () => authStore.user?.id, () => authStore.token],
  () => {
    // Anonymous and signed-in catalogs may contain different private models.
    resetFeaturedModel()
    void refreshFeaturedModel()
  },
  { flush: 'sync' }
)

const protocols = computed(() => [
  { id: 'chat', label: t('publicHome.examples.protocols.chat') },
  { id: 'responses', label: t('publicHome.examples.protocols.responses') },
  { id: 'claude', label: t('publicHome.examples.protocols.claude') },
  { id: 'gemini', label: t('publicHome.examples.protocols.gemini') }
] as const)
type Protocol = typeof protocols.value[number]['id']
const gatewayRoot = computed(() => {
  const configured = sanitizeUrl(appStore.cachedPublicSettings?.api_base_url || appStore.apiBaseUrl || '')
  return (configured || window.location.origin).replace(/\/+$/, '').replace(/\/v1$/, '')
})

const baseUrlV1 = computed(() => `${gatewayRoot.value}/v1`)
const { copied, copyToClipboard } = useClipboard()
const demoTitle = computed(() => gatewayDemoCopy[isLocaleCode(locale.value) ? locale.value : 'en'].title)
const exampleModel = computed(() => catalogModels.value.find(model =>
  model.platform === 'openai' && !/image|video|audio|embed|sora|whisper|tts/i.test(model.name)
)?.name)
const claudeModel = computed(() => catalogModels.value.find(model =>
  ['anthropic', 'claude'].includes(model.platform) && /^claude-/i.test(model.name)
)?.name)
const requestExamples = computed<Record<Protocol, string>>(() => ({
  chat: `curl ${gatewayRoot.value}/v1/chat/completions \\\n  -H "Authorization: Bearer YOUR_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "MODEL_ID",\n    "messages": [\n      { "role": "user", "content": ${JSON.stringify(t('publicHome.examples.prompt'))} }\n    ]\n  }'`,
  responses: `curl ${gatewayRoot.value}/v1/responses \\\n  -H "Authorization: Bearer YOUR_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "MODEL_ID",\n    "input": ${JSON.stringify(t('publicHome.examples.prompt'))}\n  }'`,
  claude: `curl ${gatewayRoot.value}/v1/messages \\\n  -H "x-api-key: YOUR_API_KEY" \\\n  -H "anthropic-version: 2023-06-01" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "MODEL_ID",\n    "max_tokens": 1024,\n    "messages": [\n      { "role": "user", "content": ${JSON.stringify(t('publicHome.examples.prompt'))} }\n    ]\n  }'`,
  gemini: `curl ${gatewayRoot.value}/v1beta/models/MODEL_ID:generateContent \\\n  -H "x-goog-api-key: YOUR_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "contents": [\n      { "parts": [{ "text": ${JSON.stringify(t('publicHome.examples.prompt'))} }] }\n    ]\n  }'`
}))

// The compact variant keeps its existing theme control, synced with themeStore when Pinia is active.
const themeStore = getActivePinia() ? useThemeStore() : null
const fallbackIsDark = ref(document.documentElement.classList.contains('dark'))
const isDark = computed(() => (themeStore ? themeStore.isDark : fallbackIsDark.value))
function toggleTheme() {
  if (themeStore) {
    themeStore.toggleDark()
    return
  }
  fallbackIsDark.value = !fallbackIsDark.value
  document.documentElement.classList.toggle('dark', fallbackIsDark.value)
  if (fallbackIsDark.value) document.body.setAttribute('arco-theme', 'dark')
  else document.body.removeAttribute('arco-theme')
  localStorage.setItem('theme', fallbackIsDark.value ? 'dark' : 'light')
}
function initTheme() {
  if (themeStore) {
    themeStore.init()
    return
  }
  const savedTheme = localStorage.getItem('theme')
  if (savedTheme === 'dark' || (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)) {
    fallbackIsDark.value = true
    document.documentElement.classList.add('dark')
    document.body.setAttribute('arco-theme', 'dark')
  }
}
const annualTitle = ref('')
onMounted(() => {
  void getAnnualStatus().then(s => {
    if (s.enabled && s.entry) annualTitle.value = s.year + ' 年度报告 · ' + (s.open ? '查看我的 AI 足迹' : '开启倒计时')
  }).catch(() => { /* optional */ })
  initTheme()
  authStore.checkAuth()
  if (!appStore.publicSettingsLoaded) appStore.fetchPublicSettings()
  featuredModelMounted = true
  document.addEventListener('visibilitychange', handleFeaturedModelVisibility)
  void refreshFeaturedModel()
})
onBeforeUnmount(() => {
  featuredModelMounted = false
  resetFeaturedModel()
  document.removeEventListener('visibilitychange', handleFeaturedModelVisibility)
})
</script>

<style scoped>
.public-home {
  --gateway-ink: #10182b;
  --gateway-muted: #54627a;
  --gateway-accent: #195ff5;
  --gateway-line: #e1e8f2;
  --gateway-surface: #fff;
  --gateway-soft: #f5f8fe;
  --gateway-width: 1216px;
  --gateway-gutter: clamp(20px, 5vw, 64px);
  min-block-size: 100vh;
  color: var(--gateway-ink);
  background: var(--gateway-surface);
}
.dark .public-home {
  --gateway-ink: #f5f8ff;
  --gateway-muted: #a5b3c9;
  --gateway-accent: #76adff;
  --gateway-line: #223049;
  --gateway-surface: #090f1c;
  --gateway-soft: #101b2d;
}
.home-shell {
  inline-size: min(calc(100% - 2 * var(--gateway-gutter)), var(--gateway-width));
  margin-inline: auto;
}
.home-shell :is(a, button, summary):focus-visible {
  outline: 3px solid var(--gateway-accent);
  outline-offset: 4px;
}
.gateway-hero {
  background: radial-gradient(ellipse 60% 90% at 86% 48%, color-mix(in srgb, var(--gateway-accent) 6%, transparent), transparent);
}
.hero-layout {
  display: grid;
  grid-template-columns: minmax(0, 47fr) minmax(0, 53fr);
  align-items: center;
  padding-block: clamp(48px, 5.3vw, 86px);
}
.hero-layout .gateway-map { margin-inline: -4% -6%; }
.hero-copy { min-inline-size: 0; }
.hero-news, .hero-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.news-link {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 6px 13px;
  min-block-size: 34px;
  max-inline-size: 100%;
  border-radius: 99px;
  border: 1px solid color-mix(in srgb, var(--gateway-accent) 19%, var(--gateway-surface));
  background: color-mix(in srgb, var(--gateway-accent) 4%, var(--gateway-surface));
  color: var(--gateway-accent);
  font-size: 13px;
  font-weight: 550;
}
.news-link:hover { border-color: var(--gateway-accent); }
.news-badge { display: inline-flex; align-items: center; gap: 5px; flex: none; }
.news-model {
  min-inline-size: 0;
  border-inline-start: 1px solid color-mix(in srgb, var(--gateway-accent) 24%, transparent);
  padding-inline-start: 10px;
  line-height: 1.1;
  color: var(--gateway-ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.hero-copy h1 {
  margin: 26px 0 20px;
  font-size: clamp(2.6rem, 4.7vw, 4.3rem);
  font-weight: 730;
  letter-spacing: -.046em;
  line-height: 1.17;
  text-wrap: balance;
  overflow-wrap: anywhere;
}
.hero-copy h1:not(:lang(zh), :lang(ko), :lang(ja)) { font-size: clamp(2.2rem, 4vw, 3.65rem); }
.hero-copy h1 > span { display: block; }
.hero-copy h1 strong { font-weight: inherit; color: var(--gateway-accent); }
.hero-description {
  max-inline-size: 28em;
  font-size: clamp(1rem, 1.25vw, 1.125rem);
  color: var(--gateway-muted);
  line-height: 1.85;
  text-wrap: balance;
  overflow-wrap: anywhere;
}
.hero-actions { margin-block-start: 32px; }
.hero-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-block-size: 48px;
  padding: 10px 22px;
  border: 1px solid var(--gateway-line);
  border-radius: 11px;
  font-size: 15px;
  font-weight: 600;
  background: var(--gateway-surface);
  box-shadow: 0 2px 4px #10182b08;
  transition: background .18s, border-color .18s;
}
.hero-action:hover { background: var(--gateway-soft); border-color: var(--gateway-muted); }
.hero-action-primary {
  border-color: #195ff5;
  background: #195ff5;
  box-shadow: 0 5px 14px #195ff528, inset 0 1px #ffffff30;
  color: #fff;
}
.hero-action-primary:hover { border-color: #114bd0; background: #114bd0; }
.hero-endpoint {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding-block: 10px;
  margin-top: 13px;
  max-inline-size: 100%;
  font-size: 13px;
  color: var(--gateway-muted);
}
.hero-endpoint code { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.hero-endpoint:hover, .provider-row a:hover, .connect-steps a:hover { color: var(--gateway-accent); }
.provider-band { border-block: 1px solid var(--gateway-line); }
.provider-row { display: flex; align-items: center; gap: clamp(30px, 5vw, 80px); padding-block: 28px; }
.provider-row a { display: flex; align-items: center; gap: 10px; min-height: 42px; transition: color .2s; }
.model-count {
  flex: none;
  padding-inline-end: clamp(30px, 4vw, 64px);
  border-inline-end: 1px solid var(--gateway-line);
  font-size: 14px;
  font-weight: 500;
  color: var(--gateway-muted);
}
.model-count strong { font-size: 27px; letter-spacing: -.04em; color: var(--gateway-ink); }
.provider-row ul {
  flex: 1;
  min-inline-size: 0;
  display: flex;
  align-items: center;
  justify-content: space-around;
  flex-wrap: wrap;
  gap: 10px 20px;
}
.provider-row li a { font-size: clamp(1rem, 1.55vw, 1.375rem); font-weight: 640; letter-spacing: -.04em; }
.provider-row li svg { width: 1.38em; height: 1.38em; }
.connect-section {
  display: grid;
  grid-template-columns: minmax(0, 4fr) minmax(0, 6fr);
  scroll-margin-top: 80px;
  align-items: center;
  gap: clamp(24px, 4.5vw, 76px);
  padding-block: clamp(60px, 7.5vw, 108px);
}
.section-tag { display: flex; gap: 8px; align-items: center; color: var(--gateway-accent); font-weight: 600; font-size: 14px; }
.connect-intro h2 { margin: 14px 0 30px; font-size: clamp(28px, 3.25vw, 44px); line-height: 1.25; font-weight: 680; letter-spacing: -.04em; text-wrap: balance; }
.connect-steps { counter-reset: step; }
.connect-steps li { position: relative; counter-increment: step; padding-inline-start: 46px; }
.connect-steps li:not(:last-child) { padding-block-end: 23px; }
.connect-steps li:not(:last-child)::after {
  content: '';
  position: absolute;
  inset: 35px auto 5px 14px;
  border-left: 1px dashed var(--gateway-line);
}
.connect-steps li::before {
  content: counter(step, decimal-leading-zero);
  display: grid;
  place-items: center;
  position: absolute;
  left: 0;
  top: 0;
  width: 30px;
  aspect-ratio: 1;
  border-radius: 9px;
  background: var(--gateway-soft);
  font: 600 13px var(--font-mono, monospace);
  color: var(--gateway-accent);
}
.connect-steps a { display: inline-flex; align-items: center; gap: 7px; font-size: 16px; font-weight: 600; line-height: 1.65; }
.connect-steps p { margin-top: 3px; color: var(--gateway-muted); font-size: 14px; line-height: 1.7; }
.dashboard-preview { margin-block-start: 32px; }
.dashboard-preview summary {
  display: flex;
  gap: 9px;
  align-items: center;
  width: fit-content;
  margin-inline: auto;
  min-height: 44px;
  padding: 8px 18px;
  border-radius: 10px;
  background: var(--gateway-soft);
  color: var(--gateway-accent);
  cursor: pointer;
  font-size: 14px;
  font-weight: 550;
}
.dashboard-preview summary::-webkit-details-marker { display: none; }
.dashboard-preview[open] summary { margin-block-end: 22px; }
.dashboard-preview[open] summary > :last-child { transform: rotate(180deg); }
@media (max-width: 950px) {
  .hero-layout { grid-template-columns: minmax(0, 1fr) minmax(0, .93fr); }
  .hero-layout .gateway-map { margin-inline: 0 -5%; }
  .hero-action { padding-inline: 15px; }
  .provider-row { gap: 24px; }
  .provider-row ul { gap: 8px 16px; }
  .connect-section { grid-template-columns: minmax(0, 1fr); }
  .connect-steps { display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); gap: 18px; }
  .connect-steps li::after { display: none; }
  .connect-steps li:not(:last-child) { padding-block-end: 0; }
}
@media (min-width: 761px) and (max-width: 1040px) {
  .provider-row ul:has(li:nth-child(5)) { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .provider-row li a { justify-content: center; }
}
@media (max-width: 760px) {
  .hero-layout { grid-template-columns: minmax(0,1fr); padding-block: 44px 12px; text-align: center; }
  .hero-copy h1 { margin-block: 21px 15px; font-size: clamp(2.35rem, 10.6vw, 3.6rem); }
  .hero-copy h1:not(:lang(zh), :lang(ko), :lang(ja)) { font-size: clamp(2rem, 9vw, 3.5rem); }
  .hero-description { margin-inline: auto; }
  .hero-actions, .hero-news { justify-content: center; gap: 10px; }
  .hero-actions { margin-block-start: 23px; }
  .hero-action { font-size: 14px; gap: 7px; padding-inline: 15px; min-block-size: 45px; }
  .hero-endpoint { margin-top: 8px; }
  .hero-layout .gateway-map { width: 100%; max-width: 495px; margin: 6px auto 0; }
  .provider-row { flex-direction: column; gap: 10px; padding-block: 16px 18px; }
  .model-count { padding-inline-end: 0; border: none; }
  .model-count strong { font-size: 22px; }
  .provider-row ul { justify-content: center; gap: 0 18px; }
  .provider-row li a { gap: 6px; font-size: 16px; }
  .provider-row ul:has(li:nth-child(5)) { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .provider-row ul:has(li:nth-child(5)) a { font-size: clamp(13px, 3.55vw, 16px); gap: 4px; justify-content: center; }
  .provider-row li svg { width: 20px; height: 20px; }
}
@media (max-width: 600px) {
  .connect-steps { display: block; }
  .connect-steps li:not(:last-child) { padding-block-end: 20px; }
  .connect-steps li:not(:last-child)::after { display: block; }
}
@media (max-width: 360px) {
  .hero-action { padding-inline: 10px; font-size: 13px; }
  .provider-row ul:has(li:nth-child(5)) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
