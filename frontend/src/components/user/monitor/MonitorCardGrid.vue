<template>
  <div>
    <div
      v-if="loading && items.length === 0"
      class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4"
    >
      <div
        v-for="i in 6"
        :key="i"
        class="min-h-[260px] animate-pulse rounded-xl border border-[var(--app-border-subtle)] bg-[var(--app-surface-card)] p-5"
      >
        <div class="flex items-start gap-3">
          <div class="h-9 w-9 rounded-lg bg-[var(--app-surface-subtle)]"></div>
          <div class="flex-1 space-y-2">
            <div class="h-4 w-2/3 rounded bg-[var(--app-surface-subtle)]"></div>
            <div class="h-3 w-1/2 rounded bg-[var(--app-surface-subtle)]"></div>
          </div>
          <div class="h-6 w-16 rounded-full bg-[var(--app-surface-subtle)]"></div>
        </div>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <div class="h-16 rounded-lg bg-[var(--app-surface-subtle)]"></div>
          <div class="h-16 rounded-lg bg-[var(--app-surface-subtle)]"></div>
        </div>
        <div class="mt-6 h-5 w-full rounded bg-[var(--app-surface-subtle)]"></div>
      </div>
    </div>

    <div
      v-else-if="items.length === 0"
      class="rounded-2xl border border-dashed border-[var(--app-border-strong)] bg-[var(--app-surface-card)] py-10"
    >
      <EmptyState
        :title="t('channelStatus.empty.title')"
        :description="t('channelStatus.empty.description')"
      />
    </div>

    <div
      v-else
      class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4"
    >
      <MonitorCard
        v-for="item in items"
        :key="item.id"
        :item="item"
        :window="window"
        :availability-value="resolveAvailability(item)"
        :countdown-seconds="countdownSeconds"
        @click="emit('cardClick', item)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { UserMonitorView, UserMonitorDetail } from '@/api/channelMonitor'
import EmptyState from '@/components/common/EmptyState.vue'
import MonitorCard from './MonitorCard.vue'

const props = defineProps<{
  items: UserMonitorView[]
  window: '7d' | '15d' | '30d'
  countdownSeconds: number
  loading: boolean
  detailCache: Record<number, UserMonitorDetail>
}>()

const emit = defineEmits<{
  (e: 'cardClick', item: UserMonitorView): void
}>()

const { t } = useI18n()

function resolveAvailability(item: UserMonitorView): number | null {
  if (props.window === '7d') {
    return item.availability_7d ?? null
  }
  const detail = props.detailCache[item.id]
  if (!detail) return null
  const primary = detail.models.find(m => m.model === item.primary_model)
  if (!primary) return null
  return props.window === '15d' ? primary.availability_15d ?? null : primary.availability_30d ?? null
}
</script>
