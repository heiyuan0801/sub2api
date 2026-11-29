<template>
  <section
    :aria-label="t('admin.accounts.openKodo.query')"
    class="w-60 max-w-full space-y-2 whitespace-normal text-[11px] leading-tight text-gray-700 dark:text-gray-300"
  >
    <header class="flex flex-wrap items-center justify-between gap-1">
      <span class="min-w-0 break-words font-semibold text-gray-900 dark:text-gray-100">
        OpenKodo <span v-if="usage?.plan" class="ml-0.5 font-normal text-gray-500">{{ usage.plan }}</span>
      </span>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded px-1 py-0.5 text-[10px] font-medium text-blue-600 hover:bg-blue-50 disabled:opacity-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
        :aria-label="t('admin.accounts.openKodo.query')" :disabled="loading"
        @click.stop="emit('query')"
      >
        <Icon name="refresh" size="xs" :class="{ 'animate-spin': loading }" aria-hidden="true" />
        {{ t(loading ? 'common.loading' : 'admin.accounts.upstreamBalance.query') }}
      </button>
    </header>

    <div class="space-y-1.5">
      <p v-if="usage" class="text-[10px] text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openKodo.usedLimit') }}</p>
      <div v-for="row in windows" :key="row.key" :data-window="row.key">
        <UsageProgressBar
          :label="row.label" :color="row.color" :title="row.description"
          :utilization="row.percent ?? 0" :utilization-unknown="row.percent == null"
          :precise-percent="row.percent != null && row.percent > 0 && row.percent < 1"
          :resets-at="row.resetsAt" expanded
        />
        <div v-if="usage" class="mt-0.5 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5 tabular-nums">
          <span class="font-medium">{{ money(row.used) }} <span class="font-normal text-gray-500">/ {{ money(row.limit) }}</span></span>
          <span v-if="row.resetsAt" class="text-[10px] text-gray-500 dark:text-gray-400">
            {{ row.timeLabel }} <time :datetime="row.resetsAt" :title="localTime(row.resetsAt)">{{ shortDate(row.resetsAt) }}</time>
          </span>
        </div>
      </div>
    </div>

    <div v-if="requestRows.length" class="space-y-1.5 border-t border-gray-200 pt-1.5 dark:border-gray-700">
      <p class="text-[10px] text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openKodo.requestWindow') }}</p>
      <div v-for="row in requestRows" :key="row.key" :data-window="row.key">
        <UsageProgressBar
          :label="row.label" :title="row.description" color="purple" expanded
          :utilization="row.percent ?? 0" :utilization-unknown="row.percent == null"
          :precise-percent="row.percent != null && row.percent > 0 && row.percent < 1"
        />
        <div class="mt-0.5 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
          <span class="tabular-nums font-medium">{{ count(row.window.used) }} <span class="font-normal text-gray-500">/ {{ count(row.window.limit) }}</span></span>
          <span v-if="row.window.model" class="min-w-0 break-all text-[10px] text-gray-500 dark:text-gray-400">{{ row.window.model }}</span>
        </div>
      </div>
    </div>

    <footer class="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 border-t border-gray-200 pt-1.5 dark:border-gray-700">
      <span>{{ t('admin.accounts.upstreamBalance.wallet') }}
        <strong class="font-semibold tabular-nums" :class="{ 'text-gray-400': amount == null || stale }" data-testid="upstream-balance-value">USD {{ money(amount) }}</strong>
      </span>
      <time v-if="balance?.queried_at" :datetime="balance.queried_at" :title="localTime(balance.queried_at)" class="text-[10px] text-gray-500 dark:text-gray-400">
        {{ t('admin.accounts.upstreamBalance.queriedAt', { time: shortDate(balance.queried_at) }) }}
      </time>
    </footer>
    <p v-if="balance && balance.status !== 'ok'" role="status" class="text-red-600 dark:text-red-400">
      {{ t(`admin.accounts.upstreamBalance.${balance.status}`) }}
    </p>
    <p v-else-if="balance && stale" class="text-amber-600 dark:text-amber-400">
      {{ t('admin.accounts.upstreamBalance.stale') }}
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UpstreamBillingProbeSnapshot } from '@/types'
import UsageProgressBar from './UsageProgressBar.vue'

const props = defineProps<{
  balance?: UpstreamBillingProbeSnapshot['balance']
  amount?: number
  stale: boolean
  loading: boolean
}>()
const emit = defineEmits<{ query: [] }>()
const { t, locale } = useI18n()
const usage = computed(() => props.balance?.status === 'ok' ? props.balance.openkodo : undefined)
const formatter = computed(() => new Intl.NumberFormat(locale.value, {
  minimumFractionDigits: 2, maximumFractionDigits: 6,
}))
const dateFormatter = computed(() => new Intl.DateTimeFormat(locale.value, {
  month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
}))
const money = (amount?: number) => amount == null ? '—' : formatter.value.format(amount)
const count = (value?: number) => value?.toLocaleString(locale.value) ?? '—'
const localTime = (iso: string) => new Date(iso).toLocaleString(locale.value)
const shortDate = (iso: string) => Number.isFinite(Date.parse(iso)) ? dateFormatter.value.format(new Date(iso)) : '—'

function usedPercent(used?: number, limit?: number) {
  return used != null && limit != null && limit > 0 ? 100 * used / limit : null
}

const windows = computed(() => {
  const plan = usage.value
  const included = plan?.included_usd
  const monthlyUsed = included != null && props.amount != null ? Math.max(0, included - props.amount) : undefined
  const nextRelease = t('admin.accounts.openKodo.nextRelease')
  const rows = [
    { key: '5h', label: '5h', color: 'indigo', description: t('admin.accounts.openKodo.fiveHour'), timeLabel: nextRelease,
      used: plan?.five_hour.used_usd, limit: plan?.five_hour.limit_usd, resetsAt: plan?.five_hour.releases_at },
    { key: '7d', label: '7d', color: 'emerald', description: t('admin.accounts.openKodo.sevenDay'), timeLabel: nextRelease,
      used: plan?.seven_day.used_usd, limit: plan?.seven_day.limit_usd, resetsAt: plan?.seven_day.releases_at },
    { key: 'month', label: t('admin.accounts.openKodo.month'), color: 'indigo', description: t('admin.accounts.openKodo.included'),
      timeLabel: t('admin.accounts.openKodo.periodEnd'), used: monthlyUsed, limit: included, resetsAt: plan?.period_end },
  ] as const
  return rows.map(row => ({ ...row, percent: usedPercent(row.used, row.limit) }))
})

const requestRows = computed(() => {
  const rows = [
    { key: 'account', label: t('admin.accounts.openKodo.accountShort'), description: t('admin.accounts.openKodo.requests'), window: usage.value?.requests },
    { key: 'model', label: t('admin.accounts.openKodo.modelShort'), description: t('admin.accounts.openKodo.modelRequests'), window: usage.value?.model_window },
  ]
  return rows.flatMap(row => {
    const window = row.window
    if (!window || (window.used == null && window.limit == null && !window.model)) return []
    return [{ ...row, window, percent: usedPercent(window.used, window.limit) }]
  })
})
</script>
