<template>
  <AppLayout>
    <MonitorHero
      :overall-status="overallStatus"
      :interval-seconds="DEFAULT_INTERVAL_SECONDS"
      :window="currentWindow"
      :loading="loading"
      :auto-refresh="autoRefresh"
      @update:window="handleWindowChange"
      @refresh="refresh()"
    />

    <MonitorDashboard :board="board" :countdown="autoRefresh.countdown.value" />
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import MonitorHero from '@/components/user/monitor/MonitorHero.vue'
import MonitorDashboard from '@/components/user/monitor/MonitorDashboard.vue'
import { useAutoRefresh } from '@/composables/useAutoRefresh'
import { useChannelMonitorBoard } from '@/composables/useChannelMonitorBoard'
import { DEFAULT_INTERVAL_SECONDS } from '@/constants/channelMonitor'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
const board = useChannelMonitorBoard('user')
const { overallStatus, currentWindow, loading, handleWindowChange } = board
const autoRefresh = useAutoRefresh({
  storageKey: 'channel-status-auto-refresh',
  intervals: [30, 60, 120] as const,
  defaultInterval: DEFAULT_INTERVAL_SECONDS,
  defaultEnabled: true,
  onRefresh: () => refresh(true),
  shouldPause: () => document.hidden || loading.value,
})

async function refresh(silent = false) {
  if (await board.refresh(silent) && autoRefresh.enabled.value) autoRefresh.resetCountdown()
}

watch(
  () => appStore.cachedPublicSettings?.channel_monitor_enabled,
  (enabled) => {
    if (enabled === false) autoRefresh.stop()
    else if (autoRefresh.enabled.value) autoRefresh.start()
  },
)

onMounted(() => {
  void refresh()
  if (appStore.cachedPublicSettings?.channel_monitor_enabled !== false && autoRefresh.enabled.value) {
    autoRefresh.start()
  }
})
</script>
