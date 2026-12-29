<template>
  <div class="status-page min-h-screen flex flex-col">
    <PublicSiteHeader />

    <main class="mx-auto w-full max-w-[1248px] flex-1 px-4 py-6 sm:px-6 lg:px-9 lg:py-8">
      <!-- Live Public Channel & Model Status Dashboard (Primary View) -->
      <section
        v-if="channelItems.length || !channelLoaded"
        data-testid="public-channel-status-section"
        class="space-y-4"
        :aria-label="t('publicPortal.status.title')"
      >
        <!-- Compact Header Bar -->
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex min-w-0 flex-wrap items-center gap-2.5">
            <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
              {{ t('publicPortal.status.title') }}
            </h1>
            <span
              v-if="channelSummary.total > 0"
              data-testid="public-channel-overall-badge"
              class="status-pill"
              :class="channelOverallPillClass"
            >
              <span class="size-2 shrink-0 rounded-full bg-current" aria-hidden="true" />
              {{ t(`channelStatus.overall.${channelOverallStatus}`) }}
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <!-- Window Switcher (7d / 15d / 30d) -->
            <div
              v-if="channelItems.length > 0"
              class="inline-flex rounded-lg border border-default bg-muted p-0.5 text-xs"
              role="group"
            >
              <button
                v-for="win in MONITOR_WINDOWS"
                :key="win"
                type="button"
                :data-testid="`public-window-${win}`"
                class="rounded-md px-2.5 py-1 font-medium transition-colors"
                :class="currentWindow === win
                  ? 'bg-default text-highlighted ring-1 ring-inset ring-default'
                  : 'text-toned hover:text-highlighted'"
                :aria-pressed="currentWindow === win"
                @click="handleWindowChange(win)"
              >
                {{ t(`channelStatus.windowTab.${win}`) }}
              </button>
            </div>

            <a
              v-if="statusPageUrl"
              :href="statusPageUrl"
              target="_blank"
              rel="noopener noreferrer"
              data-testid="status-external-monitor-link"
              class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-default bg-elevated px-3 text-xs font-medium text-highlighted transition-colors hover:border-primary hover:text-primary"
            >
              <span>{{ t('publicPortal.status.openExternalMonitor') }}</span>
              <UIcon name="i-kubai-arrow-up-right" class="size-3.5" aria-hidden="true" />
            </a>

            <UButton
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-kubai-rotate-cw"
              data-testid="status-refresh-btn"
              :loading="channelLoading"
              :disabled="channelLoading"
              @click="handleRefreshAll()"
            >
              {{ t('publicPortal.status.refresh') }}
            </UButton>
          </div>
        </div>

        <MonitorDashboard :board="board" />
      </section>

      <!-- Compact Readiness Fallback (only when no public channel monitors are configured) -->
      <section
        v-else
        data-testid="status-summary-card"
        class="status-hero"
        :class="`status-hero-${probeState}`"
      >
        <p v-if="board.loadFailed.value" role="alert" class="px-5 pt-4 text-sm text-amber-600">
          {{ t('channelStatus.loadError') }}
        </p>
        <div class="status-hero-top">
          <div class="min-w-0 space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <h1 class="text-xl font-semibold tracking-tight text-highlighted sm:text-2xl">
                {{ stateCopy.title }}
              </h1>
              <span
                data-testid="status-badge"
                class="status-pill"
                :class="statePillClass"
              >
                <span
                  class="size-2 shrink-0 rounded-full bg-current"
                  :class="{ 'animate-pulse': probeState === 'checking' }"
                  aria-hidden="true"
                />
                {{ stateCopy.badge }}
              </span>
              <UBadge v-if="scopeBadgeLabel" size="sm" color="neutral" variant="outline" data-testid="status-scope-badge">
                {{ scopeBadgeLabel }}
              </UBadge>
            </div>
          </div>

          <div class="flex shrink-0 flex-wrap items-center gap-2">
            <a
              v-if="statusPageUrl"
              :href="statusPageUrl"
              target="_blank"
              rel="noopener noreferrer"
              data-testid="status-external-monitor-link"
              class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-default bg-elevated px-3 text-xs font-medium text-highlighted transition-colors hover:border-primary hover:text-primary"
            >
              <span>{{ t('publicPortal.status.openExternalMonitor') }}</span>
              <UIcon name="i-kubai-arrow-up-right" class="size-3.5" aria-hidden="true" />
            </a>
            <UButton
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-kubai-rotate-cw"
              data-testid="status-refresh-btn"
              :loading="probeState === 'checking' || channelLoading"
              :disabled="probeState === 'checking' || channelLoading"
              @click="handleRefreshAll()"
            >
              {{
                probeState === 'checking'
                  ? t('publicPortal.status.checking')
                  : t('publicPortal.status.refresh')
              }}
            </UButton>
          </div>
        </div>

        <dl class="status-telemetry">
          <div class="status-telemetry-item">
            <dt>{{ t('publicPortal.status.probeTarget') }}</dt>
            <dd class="font-mono" data-testid="status-probe-target">
              {{ probedEndpoint || t('publicPortal.status.notAvailable') }}
            </dd>
          </div>
          <div class="status-telemetry-item">
            <dt>{{ t('publicPortal.status.httpStatus') }}</dt>
            <dd class="font-mono" data-testid="status-http-code">
              {{ httpStatus !== null ? String(httpStatus) : t('publicPortal.status.notAvailable') }}
            </dd>
          </div>
          <div class="status-telemetry-item">
            <dt>{{ t('publicPortal.status.latency') }}</dt>
            <dd class="font-mono">
              {{ latencyMs !== null ? `${latencyMs} ms` : t('publicPortal.status.notAvailable') }}
            </dd>
          </div>
          <div class="status-telemetry-item">
            <dt>{{ t('publicPortal.status.lastChecked') }}</dt>
            <dd>
              {{ lastCheckedDisplay || t('publicPortal.status.notAvailable') }}
            </dd>
          </div>
        </dl>
      </section>
    </main>

    <PublicSiteFooter />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PublicSiteHeader from '@/components/public/PublicSiteHeader.vue'
import PublicSiteFooter from '@/components/public/PublicSiteFooter.vue'
import MonitorDashboard from '@/components/user/monitor/MonitorDashboard.vue'
import type { MonitorWindow } from '@/components/user/monitor/MonitorHero.vue'
import { useChannelMonitorBoard } from '@/composables/useChannelMonitorBoard'
import { isLocaleCode } from '@/i18n/localeConfig'
import { useAppStore } from '@/stores/app'
import { indexablePublicQuery, writePageHead } from '@/utils/publicSeo'
import { sanitizeUrl } from '@/utils/url'
import {
  runReadinessProbe,
  type ProbeSource,
  type ReadinessProbeState,
} from '@/utils/readinessProbe'

const { t, locale } = useI18n()
const route = useRoute()
const appStore = useAppStore()

const MONITOR_WINDOWS: MonitorWindow[] = ['7d', '15d', '30d']
const board = useChannelMonitorBoard('public')
const {
  loaded: channelLoaded, loading: channelLoading, currentWindow, items: channelItems,
  summary: channelSummary, overallStatus: channelOverallStatus, handleWindowChange,
} = board
const probeState = ref<ReadinessProbeState>('checking')
const probeSource = ref<ProbeSource>('none')
const probedEndpoint = ref('')
const httpStatus = ref<number | null>(null)
const latencyMs = ref<number | null>(null)
const lastCheckedAt = ref<Date | null>(null)

const channelOverallPillClass = computed(() => {
  switch (channelOverallStatus.value) {
    case 'operational':
      return 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800/70 dark:bg-emerald-950/60 dark:text-emerald-300'
    case 'degraded':
      return 'border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-800/70 dark:bg-amber-950/60 dark:text-amber-300'
    case 'unavailable':
      return 'border-red-200 bg-red-50 text-red-700 dark:border-red-800/70 dark:bg-red-950/60 dark:text-red-300'
    default:
      return 'border-default bg-muted text-default'
  }
})

let refreshTimer: ReturnType<typeof setInterval> | undefined

async function handleRefreshAll(silent = false) {
  if (await board.refresh(silent) && !channelItems.value.length) await checkReadiness()
}

const DEFAULT_STATUS_PAGE_URL = 'https://status.weilai.chat/status/weilai'
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const statusPageUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.status_page_url ?? DEFAULT_STATUS_PAGE_URL))

const lastCheckedDisplay = computed(() => {
  if (!lastCheckedAt.value) return ''
  try {
    return lastCheckedAt.value.toLocaleString(locale.value)
  } catch {
    return lastCheckedAt.value.toISOString()
  }
})

const scopeBadgeLabel = computed(() => {
  if (probeSource.value === 'haIngress') return t('publicPortal.status.scopeBadges.haIngress')
  if (probeSource.value === 'nodeStatus') return t('publicPortal.status.scopeBadges.nodeStatus')
  return ''
})

const statePillClass = computed(() => {
  switch (probeState.value) {
    case 'ready':
      return 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800/70 dark:bg-emerald-950/60 dark:text-emerald-300'
    case 'notReady':
    case 'unreachable':
      return 'border-red-200 bg-red-50 text-red-700 dark:border-red-800/70 dark:bg-red-950/60 dark:text-red-300'
    case 'timeout':
      return 'border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-800/70 dark:bg-amber-950/60 dark:text-amber-300'
    default:
      return 'border-default bg-muted text-default'
  }
})

const stateCopy = computed(() => {
  if (probeState.value === 'ready') {
    const key = probeSource.value === 'haIngress' ? 'readyIngress' : 'readyNode'
    return {
      badge: t('publicPortal.status.states.ready.badge'),
      title: t(`publicPortal.status.states.${key}.title`),
    }
  }
  if (probeState.value === 'notReady') {
    const key = probeSource.value === 'haIngress' ? 'notReadyIngress' : 'notReadyNode'
    return {
      badge: t('publicPortal.status.states.notReady.badge'),
      title: t(`publicPortal.status.states.${key}.title`),
    }
  }
  return {
    badge: t(`publicPortal.status.states.${probeState.value}.badge`),
    title: t(`publicPortal.status.states.${probeState.value}.title`),
  }
})

let probeController: AbortController | null = null
let probeSeq = 0

async function checkReadiness() {
  probeController?.abort()
  const controller = new AbortController()
  probeController = controller
  const seq = ++probeSeq

  probeState.value = 'checking'
  probeSource.value = 'none'
  probedEndpoint.value = 'GET /ingress-ready'
  httpStatus.value = null
  latencyMs.value = null

  const result = await runReadinessProbe(controller.signal)
  if (!result || seq !== probeSeq) return

  probeSource.value = result.source
  probedEndpoint.value = result.endpoint
  httpStatus.value = result.httpStatus
  latencyMs.value = result.latencyMs
  lastCheckedAt.value = result.checkedAt
  probeState.value = result.state
}

watch(
  [locale, siteName, () => appStore.siteLogo, () => appStore.backendModeEnabled, () => route.fullPath],
  () => {
    const activeLocale = isLocaleCode(locale.value) ? locale.value : undefined
    const urlLocale = isLocaleCode(route.query.lang) ? route.query.lang : undefined
    writePageHead({
      title: `${t('seo.status.title')} · ${siteName.value}`,
      description: t('seo.status.description'),
      siteName: siteName.value,
      siteLogo: appStore.siteLogo,
      supportEmail: appStore.cachedPublicSettings?.support_email,
      supportDiscordUrl: appStore.cachedPublicSettings?.support_discord_url,
      path: '/status',
      type: 'WebPage',
      locale: activeLocale,
      urlLocale,
      translated: true,
      noIndex: appStore.backendModeEnabled || !indexablePublicQuery(route.query),
    })
  },
  { immediate: true }
)

onMounted(() => {
  if (!appStore.publicSettingsLoaded) {
    void appStore.fetchPublicSettings()
  }
  void handleRefreshAll()
  refreshTimer = setInterval(() => {
    if (!document.hidden && !channelLoading.value && channelItems.value.length) {
      void handleRefreshAll(true)
    }
  }, 60_000)
})

onBeforeUnmount(() => {
  clearInterval(refreshTimer)
  probeSeq++
  probeController?.abort()
})
</script>

<style scoped>
.status-page {
  background: var(--app-page-bg);
  color: var(--ui-text-highlighted);
}
.status-hero {
  border: 1px solid var(--ui-border);
  border-top-width: 3px;
  border-radius: 14px;
  background: var(--ui-bg);
  box-shadow: none;
  overflow: hidden;
}
.status-hero-ready { border-top-color: var(--ui-success); }
.status-hero-notReady,
.status-hero-unreachable { border-top-color: var(--ui-error); }
.status-hero-timeout { border-top-color: var(--ui-warning); }
.status-hero-unobserved,
.status-hero-checking { border-top-color: var(--ui-primary); }

.status-hero-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 1.25rem 1.5rem;
}
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: .4rem;
  border: 1px solid transparent;
  border-radius: 999px;
  padding: .15rem .65rem;
  font-size: .75rem;
  font-weight: 600;
}
.status-telemetry {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-top: 1px solid var(--ui-border);
  background: var(--ui-bg-muted);
}
@media (min-width: 768px) {
  .status-telemetry { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}
.status-telemetry-item {
  min-width: 0;
  padding: .85rem 1.25rem;
  border-right: 1px solid var(--ui-border);
  border-bottom: 1px solid var(--ui-border);
}
.status-telemetry-item:nth-child(2n) { border-right-color: transparent; }
@media (min-width: 768px) {
  .status-telemetry-item {
    padding: .9rem 1.5rem;
    border-bottom: 0;
    border-right-color: var(--ui-border);
  }
  .status-telemetry-item:nth-child(2n) { border-right-color: var(--ui-border); }
  .status-telemetry-item:last-child { border-right-color: transparent; }
}
.status-telemetry-item dt {
  font-size: .72rem;
  font-weight: 500;
  color: var(--ui-text-muted);
}
.status-telemetry-item dd {
  margin-top: .25rem;
  font-size: .8125rem;
  font-weight: 600;
  color: var(--ui-text-highlighted);
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
</style>
