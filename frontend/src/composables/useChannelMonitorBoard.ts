import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  list, publicList, status, publicStatus,
  type UserMonitorDetail, type UserMonitorView,
} from '@/api/channelMonitor'
import { getPublicGroups } from '@/api/modelPlaza'
import type { MonitorWindow } from '@/components/user/monitor/MonitorHero.vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { currentChannel, summarizeChannels } from '@/utils/channelHealth'

/** Both screens use the same freshness checks, but never share a snapshot or authenticated API calls. */
export function useChannelMonitorBoard(scope: 'public' | 'user') {
  const publicMode = scope === 'public'
  const loadList = publicMode ? publicList : list
  const loadDetail = publicMode ? publicStatus : status
  const appStore = useAppStore()
  const { t } = useI18n()
  const snapshot = shallowRef<UserMonitorView[]>([])
  const loaded = ref(false)
  const loading = ref(false)
  const loadFailed = ref(false)
  const currentWindow = ref<MonitorWindow>('7d')
  const detailCache = ref<Record<number, UserMonitorDetail>>({})
  const groupRates = shallowRef<Record<string, number>>({})
  const nowMs = ref(Date.now())
  const items = computed(() => snapshot.value.map(item => currentChannel(item, nowMs.value)))
  const summary = computed(() => summarizeChannels(items.value))
  const overallStatus = computed(() =>
    loadFailed.value || appStore.cachedPublicSettings?.channel_monitor_enabled === false
      ? 'unknown' : summary.value.overall
  )
  let clockOffset = 0
  let clock: ReturnType<typeof setInterval> | undefined
  let request: AbortController | undefined
  let details: AbortController | undefined
  let ratesRequested = false

  async function loadGroupRates() {
    if (ratesRequested) return
    ratesRequested = true
    try {
      const { groups } = await getPublicGroups()
      const rates: Record<string, number> = Object.create(null)
      for (const group of groups) {
        const rate = group.user_rate_multiplier ?? group.rate_multiplier
        const key = group.name?.trim().toLowerCase()
        if (key && typeof rate === 'number' && Number.isFinite(rate) && rate >= 0) {
          rates[key] = rate
        }
      }
      groupRates.value = rates
    } catch {
      // A missing price must not prevent the health dashboard from loading.
      ratesRequested = false
    }
  }

  // Both longer windows come from the same detail response. Limit concurrent
  // requests and discard work from the previous snapshot on refresh/unmount.
  async function ensureDetails() {
    if (currentWindow.value === '7d' || details) return
    const pending = snapshot.value.filter(item => !detailCache.value[item.id])
    if (!pending.length) return
    const ctrl = new AbortController()
    details = ctrl
    let index = 0
    let failed = false
    async function worker() {
      while (!ctrl.signal.aborted && index < pending.length) {
        const { id } = pending[index++]
        try {
          const detail = await loadDetail(id, { signal: ctrl.signal })
          if (!ctrl.signal.aborted) detailCache.value[id] = detail
        } catch {
          failed = true
        }
      }
    }
    await Promise.all(Array.from({ length: Math.min(pending.length, 4) }, worker))
    if (details !== ctrl) return
    details = undefined
    if (failed) appStore.showError(t('channelStatus.detailLoadError'))
  }

  function handleWindowChange(value: MonitorWindow) {
    currentWindow.value = value
    if (value === '7d') {
      details?.abort()
      details = undefined
    } else {
      void ensureDetails()
    }
  }

  async function refresh(silent = false) {
    request?.abort()
    const ctrl = new AbortController()
    request = ctrl
    loading.value = !silent
    try {
      const res = await loadList({ signal: ctrl.signal })
      if (ctrl.signal.aborted) return
      const serverTime = Date.parse(res.server_time ?? '')
      clockOffset = Number.isFinite(serverTime) ? serverTime - Date.now() : 0
      nowMs.value = Date.now() + clockOffset
      loadFailed.value = false
      details?.abort()
      details = undefined
      detailCache.value = {}
      snapshot.value = res.items ?? []
      if (snapshot.value.length) void loadGroupRates()
      void ensureDetails()
    } catch (err) {
      if (ctrl.signal.aborted) return
      loadFailed.value = true
      if (!publicMode && !silent) {
        appStore.showError(extractApiErrorMessage(err, t('channelStatus.loadError')))
      }
    } finally {
      if (request === ctrl) {
        loading.value = false
        loaded.value = true
        request = undefined
      }
    }
    return !ctrl.signal.aborted
  }

  onMounted(() => {
    clock = setInterval(() => { nowMs.value = Date.now() + clockOffset }, 5000)
  })
  onBeforeUnmount(() => {
    clearInterval(clock)
    request?.abort()
    details?.abort()
    details = undefined
  })

  return {
    publicMode, items, currentWindow, summary, overallStatus, nowMs,
    groupRates, detailCache, loaded, loading, loadFailed, refresh, handleWindowChange,
  }
}
