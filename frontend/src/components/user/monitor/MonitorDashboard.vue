<template>
  <p v-if="loadFailed" role="alert" class="mb-3 text-sm text-amber-600">
    {{ t('channelStatus.loadError') }} {{ items.length ? t('channelStatus.lastSnapshot') : '' }}
  </p>
  <!-- KPI Summary Strip -->
  <section
    v-if="summary.total > 0"
    data-testid="monitor-kpi-strip"
    class="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4"
  >
    <!-- 1. Healthy Channels -->
    <div class="rounded-2xl border border-default bg-default px-4 py-3 shadow-none">
      <div class="flex items-center justify-between gap-2 text-xs font-medium text-muted">
        <span>{{ t('channelStatus.kpi.healthyChannels') }}</span>
        <button
          v-if="summary.issues > 0"
          type="button"
          data-testid="kpi-issues-btn"
          class="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2 py-0.5 text-[11px] font-semibold text-rose-700 ring-1 ring-inset ring-rose-200 transition-colors hover:bg-rose-100 dark:bg-rose-500/15 dark:text-rose-300 dark:ring-rose-500/30"
          @click="statusFilter = statusFilter === 'issues' ? 'all' : 'issues'"
        >
          <span class="h-1.5 w-1.5 rounded-full bg-rose-500" aria-hidden="true"></span>
          {{ t('channelStatus.kpi.issuesBadge', { n: summary.issues }) }}
        </button>
      </div>
      <div class="mt-1.5 flex items-baseline gap-1.5">
        <span
          class="font-mono text-2xl font-bold tabular-nums leading-none"
          :class="overallStatus === 'operational' ? 'text-emerald-600 dark:text-emerald-400' : 'text-highlighted'"
        >
          {{ summary.healthy }}
        </span>
        <span class="font-mono text-sm tabular-nums text-muted">
          / {{ summary.total }}
          <span v-if="summary.unknown" class="ml-1">{{ t('channelStatus.kpi.unknownCount', { n: summary.unknown }) }}</span>
        </span>
      </div>
    </div>

    <!-- 2. Avg Availability for active window -->
    <div class="rounded-2xl border border-default bg-default px-4 py-3 shadow-none">
      <div class="text-xs font-medium text-muted">
        {{ t('channelStatus.kpi.avgAvailability', { window: activeWindowLabel }) }}
      </div>
      <div class="mt-1.5 flex items-baseline gap-0.5">
        <span
          class="font-mono text-2xl font-bold tabular-nums leading-none"
          :style="avgAvailabilityStyle"
        >
          {{ avgAvailabilityText }}
        </span>
        <span
          v-if="avgAvailabilityValue !== null"
          class="font-mono text-sm font-semibold leading-none"
          :style="avgAvailabilityStyle"
        >%</span>
      </div>
    </div>

    <!-- 3. Avg Dialog Latency & PING -->
    <div class="rounded-2xl border border-default bg-default px-4 py-3 shadow-none">
      <div class="text-xs font-medium text-muted">
        {{ t('channelStatus.kpi.avgLatency') }}
      </div>
      <div class="mt-1.5 flex flex-wrap items-baseline justify-between gap-1.5">
        <div class="flex items-baseline gap-1">
          <span
            class="font-mono text-2xl font-bold tabular-nums leading-none"
            :class="latencyToneClass(avgDialogLatencyMs, 'dialog')"
          >
            {{ avgDialogLatencyMs != null ? Math.round(avgDialogLatencyMs) : '-' }}
          </span>
          <span
            v-if="avgDialogLatencyMs != null"
            class="font-mono text-xs text-muted"
          >ms</span>
        </div>
        <span
          v-if="avgPingLatencyMs != null"
          class="font-mono text-[11px] tabular-nums text-muted"
        >
          {{ t('channelStatus.kpi.avgPingSub', { ms: Math.round(avgPingLatencyMs) }) }}
        </span>
      </div>
    </div>

    <!-- 4. Latest Probe Time -->
    <div class="rounded-2xl border border-default bg-default px-4 py-3 shadow-none">
      <div class="text-xs font-medium text-muted">
        {{ t('channelStatus.kpi.lastChecked') }}
      </div>
      <div class="mt-1.5 flex flex-wrap items-baseline justify-between gap-1.5">
        <span class="font-mono text-lg font-bold tabular-nums leading-none text-highlighted sm:text-xl">
          {{ latestProbeIso ? formatShortDateTime(latestProbeIso) : '-' }}
        </span>
        <span class="text-[11px] text-muted">
          {{ latestProbeIso ? formatRelativeTime(latestProbeIso, nowMs) : t('channelStatus.kpi.noChecksYet') }}
        </span>
      </div>
    </div>
  </section>

  <!-- Filter, Search, Sort & View Mode Toolbar -->
  <section
    v-if="items.length > 0"
    data-testid="monitor-toolbar"
    class="mb-4 flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-default bg-default px-3.5 py-2.5 shadow-none sm:px-4"
  >
    <!-- Left: Provider pills + Status segmented control -->
    <div class="flex flex-wrap items-center gap-2">
      <!-- Provider quick pills (when > 1 provider exists) -->
      <div
        v-if="providerOptions.length > 1"
        class="flex flex-wrap items-center gap-1.5"
      >
        <button
          type="button"
          data-testid="provider-filter-all"
          class="inline-flex h-7 items-center gap-1 rounded-full border px-2.5 text-xs font-medium transition-colors"
          :class="selectedProvider === 'all'
            ? 'border-primary bg-primary/10 text-primary'
            : 'border-default bg-muted/70 text-toned hover:border-accented hover:text-highlighted'"
          @click="selectedProvider = 'all'"
        >
          {{ t('channelStatus.allProviders') }}
          <span class="tabular-nums opacity-75">{{ items.length }}</span>
        </button>
        <button
          v-for="opt in providerOptions"
          :key="opt.provider"
          type="button"
          :data-testid="`provider-filter-${opt.provider}`"
          class="inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-xs font-medium transition-colors"
          :class="selectedProvider === opt.provider
            ? 'border-primary bg-primary/10 text-primary'
            : 'border-default bg-muted/70 text-toned hover:border-accented hover:text-highlighted'"
          @click="selectedProvider = opt.provider"
        >
          <ProviderIcon
            :provider="opt.provider"
            :size="13"
            :class="providerIconTintClass(opt.provider)"
          />
          <span>{{ providerLabel(opt.provider) }}</span>
          <span class="tabular-nums opacity-75">{{ opt.count }}</span>
        </button>
      </div>

      <!-- Status Filter -->
      <div
        class="inline-flex rounded-lg border border-default bg-muted p-0.5 text-xs"
        role="group"
      >
        <button
          type="button"
          data-testid="status-filter-all"
          class="rounded-md px-2.5 py-1 font-medium transition-colors"
          :class="statusFilter === 'all'
            ? 'bg-default text-highlighted ring-1 ring-inset ring-default'
            : 'text-toned hover:text-highlighted'"
          @click="statusFilter = 'all'"
        >
          {{ t('channelStatus.toolbar.allStatus') }}
        </button>
        <button
          type="button"
          data-testid="status-filter-issues"
          class="inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors"
          :class="statusFilter === 'issues'
            ? 'bg-default text-rose-600 ring-1 ring-inset ring-default dark:text-rose-400'
            : 'text-toned hover:text-highlighted'"
          @click="statusFilter = 'issues'"
        >
          {{ t('channelStatus.toolbar.issuesOnly') }}
          <span
            v-if="summary.issues > 0"
            class="inline-flex min-w-[16px] items-center justify-center rounded-full bg-rose-100 px-1 text-[10px] font-semibold tabular-nums text-rose-700 dark:bg-rose-500/20 dark:text-rose-300"
          >
            {{ summary.issues }}
          </span>
        </button>
      </div>
    </div>

    <!-- Right: Search + Sort + View Mode Switcher -->
    <div class="flex flex-1 flex-wrap items-center justify-end gap-2 sm:flex-initial">
      <!-- Search -->
      <div class="relative min-w-[180px] flex-1 sm:w-52 sm:flex-initial">
        <Icon
          name="search"
          size="xs"
          class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted"
        />
        <input
          v-model.trim="searchQuery"
          type="text"
          data-testid="monitor-search-input"
          :aria-label="t('channelStatus.searchPlaceholder')"
          :placeholder="t('channelStatus.searchPlaceholder')"
          class="h-8 w-full rounded-lg border border-default bg-muted/60 pl-8 pr-7 text-xs text-highlighted placeholder:text-muted focus:border-primary focus:bg-default focus:outline-none"
        />
        <button
          v-if="searchQuery"
          type="button"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-muted hover:text-highlighted"
          :aria-label="t('common.clear')"
          @click="searchQuery = ''"
        >
          <Icon name="x" size="xs" />
        </button>
      </div>

      <!-- Sort Select -->
      <select
        v-model="sortBy"
        data-testid="monitor-sort-select"
        :aria-label="t('channelStatus.toolbar.sort')"
        class="h-8 rounded-lg border border-default bg-default px-2.5 text-xs font-medium text-toned focus:border-primary focus:outline-none"
      >
        <option value="default">{{ t('channelStatus.toolbar.sortDefault') }}</option>
        <option value="issues_first">{{ t('channelStatus.toolbar.sortIssuesFirst') }}</option>
        <option value="latency_asc">{{ t('channelStatus.toolbar.sortLatencyAsc') }}</option>
        <option value="availability_24h_desc">{{ t('channelStatus.sortBy24h') }}</option>
        <option value="availability_desc">{{ t('channelStatus.toolbar.sortAvailabilityDesc') }}</option>
      </select>

      <!-- View Mode Switcher (Rows / Cards) -->
      <div
        class="inline-flex rounded-lg border border-default bg-muted p-0.5"
        role="group"
      >
        <button
          type="button"
          data-testid="view-mode-rows"
          class="inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors"
          :class="viewMode === 'rows'
            ? 'bg-default text-primary ring-1 ring-inset ring-default'
            : 'text-toned hover:text-highlighted'"
          :title="t('channelStatus.toolbar.viewRows')"
          :aria-pressed="viewMode === 'rows'"
          @click="setViewMode('rows')"
        >
          <Icon name="menu" size="xs" />
          <span class="hidden md:inline">{{ t('channelStatus.toolbar.viewRows') }}</span>
        </button>
        <button
          type="button"
          data-testid="view-mode-cards"
          class="inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors"
          :class="viewMode === 'cards'
            ? 'bg-default text-primary ring-1 ring-inset ring-default'
            : 'text-toned hover:text-highlighted'"
          :title="t('channelStatus.toolbar.viewCards')"
          :aria-pressed="viewMode === 'cards'"
          @click="setViewMode('cards')"
        >
          <Icon name="grid" size="xs" />
          <span class="hidden md:inline">{{ t('channelStatus.toolbar.viewCards') }}</span>
        </button>
      </div>
    </div>
  </section>

  <MonitorCardGrid
    :items="filteredItems"
    :total-count="items.length"
    :has-active-filters="hasActiveFilters"
    :window="currentWindow"
    :countdown-seconds="countdown"
    :loading="loading && !items.length"
    :detail-cache="detailCache"
    :view-mode="viewMode"
    :group-rates="groupRates"
    @card-click="openDetail"
    @reset-filters="resetFilters"
  />

  <MonitorDetailDialog
    :show="showDetail"
    :monitor-id="detailTarget?.id ?? null"
    :monitor="detailTarget"
    :now-ms="nowMs"
    :title="detailTitle"
    :public-mode="publicMode"
    @close="closeDetail"
  />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { UserMonitorView } from '@/api/channelMonitor'
import type { useChannelMonitorBoard } from '@/composables/useChannelMonitorBoard'
import { channelHealth, hasItemIssue, primaryAvailability } from '@/utils/channelHealth'
import Icon from '@/components/icons/Icon.vue'
import MonitorDetailDialog from '@/components/user/MonitorDetailDialog.vue'
import ProviderIcon from './ProviderIcon.vue'
import MonitorCardGrid, { type MonitorViewMode } from './MonitorCardGrid.vue'
import {
  useChannelMonitorFormat,
  hslForPct,
  latencyToneClass,
  formatShortDateTime,
  providerIconTintClass,
} from '@/composables/useChannelMonitorFormat'

const VIEW_MODE_STORAGE_KEY = 'channel-status-view-mode'

type StatusFilter = 'all' | 'issues'
type SortOption = 'default' | 'issues_first' | 'latency_asc' | 'availability_desc' | 'availability_24h_desc'

function readStoredViewMode(): MonitorViewMode {
  try {
    const raw = localStorage.getItem(VIEW_MODE_STORAGE_KEY)
    if (raw === 'rows' || raw === 'cards') return raw
  } catch {
    // Ignore storage access errors
  }
  return 'rows'
}

const { t } = useI18n()

const props = withDefaults(defineProps<{
  board: ReturnType<typeof useChannelMonitorBoard>
  countdown?: number
}>(), { countdown: 0 })
const {
  publicMode, items, currentWindow, summary, overallStatus, nowMs, groupRates, detailCache, loading, loadFailed,
} = props.board
const { providerLabel, formatRelativeTime } = useChannelMonitorFormat()
const showDetail = ref(false)
const selectedId = ref<number | null>(null)
const detailTarget = computed(() => items.value.find(item => item.id === selectedId.value) ?? null)

// ── Filter / Sort / View State ──
const selectedProvider = ref<string>('all')
const statusFilter = ref<StatusFilter>('all')
const searchQuery = ref('')
const sortBy = useLocalStorage<SortOption>(
  publicMode ? 'public-channel-status-sort' : 'channel-status-sort',
  publicMode ? 'issues_first' : 'default',
)
const viewMode = ref<MonitorViewMode>(publicMode ? 'rows' : readStoredViewMode())

function setViewMode(mode: MonitorViewMode) {
  viewMode.value = mode
  if (publicMode) return
  try {
    localStorage.setItem(VIEW_MODE_STORAGE_KEY, mode)
  } catch {
    // Ignore storage access errors
  }
}

// ── Helpers ──
function statusSeverityRank(it: UserMonitorView): number {
  return { unavailable: 0, degraded: 1, unknown: 2, operational: 3 }[channelHealth(it)]
}

function resolveItemAvailability(item: UserMonitorView): number | null {
  return primaryAvailability(item, currentWindow.value, detailCache.value)
}

const activeWindowLabel = computed(() => t(`channelStatus.windowTab.${currentWindow.value}`))

const avgAvailabilityValue = computed<number | null>(() => {
  const vals = items.value
    .filter(it => it.check_mode !== 'quota')
    .map(resolveItemAvailability)
    .filter((v): v is number => v !== null && !Number.isNaN(v))
  if (vals.length === 0) return null
  return vals.reduce((sum, v) => sum + v, 0) / vals.length
})

const avgAvailabilityText = computed(() => {
  if (avgAvailabilityValue.value === null) return '-'
  return avgAvailabilityValue.value.toFixed(2)
})

const avgAvailabilityStyle = computed(() => {
  const colour = hslForPct(avgAvailabilityValue.value)
  return colour ? { color: colour } : { color: 'var(--ui-text-muted)' }
})

const avgDialogLatencyMs = computed<number | null>(() => {
  const vals = items.value
    .filter(it => it.check_mode !== 'quota')
    .filter(it => it.primary_status === 'operational' || it.primary_status === 'degraded')
    .map(it => it.primary_latency_ms)
    .filter((v): v is number => v != null && !Number.isNaN(v))
  if (vals.length === 0) return null
  return vals.reduce((sum, v) => sum + v, 0) / vals.length
})

const avgPingLatencyMs = computed<number | null>(() => {
  const vals = items.value
    .filter(it => it.check_mode !== 'quota')
    .map(it => it.primary_ping_latency_ms)
    .filter((v): v is number => v != null && !Number.isNaN(v))
  if (vals.length === 0) return null
  return vals.reduce((sum, v) => sum + v, 0) / vals.length
})

const latestProbeIso = computed<string | null>(() => {
  let latestTs = 0
  let latestIso: string | null = null
  for (const it of items.value) {
    for (const iso of [it.primary_checked_at ?? it.timeline?.[0]?.checked_at, ...(it.extra_models ?? []).map(m => m.checked_at)]) {
      if (iso && Date.parse(iso) > latestTs) {
        latestTs = Date.parse(iso)
        latestIso = iso
      }
    }
  }
  return latestIso
})

// ── Filter & Sort Computeds ──
const providerOptions = computed(() => {
  const counts = new Map<string, number>()
  for (const it of items.value) {
    if (!it.provider) continue
    counts.set(it.provider, (counts.get(it.provider) ?? 0) + 1)
  }
  return Array.from(counts.entries()).map(([provider, count]) => ({ provider, count }))
})

const hasActiveFilters = computed(() =>
  selectedProvider.value !== 'all' ||
  statusFilter.value !== 'all' ||
  searchQuery.value.length > 0
)

function resetFilters() {
  selectedProvider.value = 'all'
  statusFilter.value = 'all'
  searchQuery.value = ''
}

const filteredItems = computed<UserMonitorView[]>(() => {
  const query = searchQuery.value.trim().toLowerCase()
  const matched = items.value.filter(it => {
    if (selectedProvider.value !== 'all' && it.provider !== selectedProvider.value) {
      return false
    }
    if (statusFilter.value === 'issues' && !hasItemIssue(it)) {
      return false
    }
    if (query) {
      const haystacks = [
        it.name || '',
        it.group_name || '',
        it.primary_model || '',
        it.provider || '',
        providerLabel(it.provider || ''),
        ...(it.extra_models ?? []).map(m => m.model),
      ]
      const hit = haystacks.some(s => s.toLowerCase().includes(query))
      if (!hit) return false
    }
    return true
  })

  if (sortBy.value === 'default') return matched

  const sorted = [...matched]
  if (sortBy.value === 'issues_first') {
    sorted.sort((a, b) => statusSeverityRank(a) - statusSeverityRank(b))
  } else if (sortBy.value === 'latency_asc') {
    sorted.sort((a, b) => {
      const la = a.primary_latency_ms ?? Number.POSITIVE_INFINITY
      const lb = b.primary_latency_ms ?? Number.POSITIVE_INFINITY
      return la - lb
    })
  } else if (sortBy.value === 'availability_24h_desc') {
    // Missing checks rank below a measured zero. Equal rates keep server order.
    sorted.sort((a, b) => (b.availability_24h ?? -1) - (a.availability_24h ?? -1))
  } else if (sortBy.value === 'availability_desc') {
    sorted.sort((a, b) => {
      const aa = resolveItemAvailability(a) ?? -1
      const ab = resolveItemAvailability(b) ?? -1
      return ab - aa
    })
  }
  return sorted
})

const detailTitle = computed(() => {
  return detailTarget.value?.name || t('channelStatus.detailTitle')
})

function openDetail(row: UserMonitorView) {
  selectedId.value = row.id
  showDetail.value = true
}

function closeDetail() {
  showDetail.value = false
  selectedId.value = null
}

watch(items, (rows) => {
  if (showDetail.value && !detailTarget.value) closeDetail()
  if (selectedProvider.value !== 'all' && !rows.some(item => item.provider === selectedProvider.value)) {
    selectedProvider.value = 'all'
  }
})
</script>
