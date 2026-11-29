<template>
  <div v-if="account.type === 'apikey'" class="mt-1 space-y-0.5 text-xs">
    <div v-if="account.openkodo_usage_eligible" class="font-medium text-gray-800 dark:text-gray-200">
      OpenKodo<span v-if="usage?.plan"> · {{ usage.plan }}</span>
    </div>
    <div class="flex items-center gap-1">
      <span>{{ t(`admin.accounts.upstreamBalance.${balance?.kind || 'wallet'}`) }}</span>
      <span class="font-mono" :class="valid && !stale ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-400'" data-testid="upstream-balance-value">{{ valid ? (usage ? usd(balance?.amount) : `$${balance!.amount!.toFixed(2)}`) : '—' }}</span>
      <button type="button" :disabled="loading" class="rounded-full border border-gray-300 px-2 py-0.5 disabled:opacity-50 dark:border-dark-500" :aria-label="t(queryLabel)" @click.stop="query">{{ t(loading ? 'common.loading' : queryLabel) }}</button>
    </div>
    <template v-if="usage">
      <div v-if="usage.included_usd != null">{{ t('admin.accounts.openKodo.included') }} · {{ usd(usage.included_usd) }}</div>
      <div v-for="row in spendWindows" :key="row.label">
        {{ t(row.label) }} · {{ usd(row.window.used_usd) }} / {{ usd(row.window.limit_usd) }}
      </div>
      <details v-if="hasUsageDetails" class="max-w-72">
        <summary class="cursor-pointer text-blue-600 dark:text-blue-400">{{ t('admin.accounts.openKodo.details') }}</summary>
        <dl class="mt-1 space-y-1">
          <div v-if="usage.requests.used != null || usage.requests.limit != null">
            <dt>{{ t('admin.accounts.openKodo.requests') }}</dt>
            <dd>{{ requestPair(usage.requests) }}</dd>
          </div>
          <div v-if="usage.model_window">
            <dt class="break-words">{{ t('admin.accounts.openKodo.modelRequests') }} · {{ usage.model_window.model || '—' }}</dt>
            <dd>{{ requestPair(usage.model_window) }}</dd>
          </div>
          <template v-for="row in spendWindows" :key="row.label">
            <div v-if="row.window.releases_at">
              <dt>{{ t(row.label) }} · {{ t('admin.accounts.openKodo.nextRelease') }}</dt>
              <dd><time :datetime="row.window.releases_at">{{ localTime(row.window.releases_at) }}</time></dd>
            </div>
          </template>
          <div v-if="usage.period_end">
            <dt>{{ t('admin.accounts.openKodo.periodEnd') }}</dt>
            <dd><time :datetime="usage.period_end">{{ localTime(usage.period_end) }}</time></dd>
          </div>
        </dl>
      </details>
    </template>
    <div v-if="balance" class="text-gray-400">
      <span v-if="balance.status !== 'ok'">{{ t(`admin.accounts.upstreamBalance.${balance.status}`) }} · </span>
      <span v-else-if="stale">{{ t('admin.accounts.upstreamBalance.stale') }} · </span>
      {{ t('admin.accounts.upstreamBalance.queriedAt', { time: queriedAt }) }}
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { probeUpstreamBalance } from '@/api/admin/accounts'
import { useAppStore } from '@/stores/app'
import type { Account, OpenKodoRequestWindow, UpstreamBillingProbeSnapshot } from '@/types'
const props = defineProps<{ account: Account; now?: number }>()
const emit = defineEmits<{ updated: [snapshot: UpstreamBillingProbeSnapshot] }>()
const { t, locale } = useI18n()
const app = useAppStore()
const loading = ref(false)
const balance = computed(() => props.account.extra?.upstream_billing_probe?.balance)
const valid = computed(() => balance.value?.status === 'ok' && balance.value.unit === 'USD' && typeof balance.value.amount === 'number' && Number.isFinite(balance.value.amount))
const usage = computed(() => props.account.openkodo_usage_eligible && balance.value?.status === 'ok' ? balance.value.openkodo : undefined)
const spendWindows = computed(() => usage.value ? [
  { label: 'admin.accounts.openKodo.fiveHour', window: usage.value.five_hour },
  { label: 'admin.accounts.openKodo.sevenDay', window: usage.value.seven_day },
].filter(({ window }) => window.used_usd != null || window.limit_usd != null || window.releases_at) : [])
const queryLabel = computed(() => props.account.openkodo_usage_eligible
  ? 'admin.accounts.openKodo.query' : 'admin.accounts.upstreamBalance.query')
const hasUsageDetails = computed(() => usage.value && (
  usage.value.period_end || usage.value.model_window || usage.value.requests.used != null ||
  usage.value.requests.limit != null || spendWindows.value.some(({ window }) => window.releases_at)
))
const usdFormatter = computed(() => new Intl.NumberFormat(locale.value, {
  style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol',
  minimumFractionDigits: 2, maximumFractionDigits: 6,
}))
const usd = (value?: number) => value == null ? '—' : usdFormatter.value.format(value)
const localTime = (iso: string) => new Date(iso).toLocaleString(locale.value)
const requestPair = (window: OpenKodoRequestWindow) =>
  [window.used, window.limit].map(value => value?.toLocaleString(locale.value) ?? '—').join(' / ')
const timestamp = computed(() => Date.parse(balance.value?.queried_at ?? ''))
const stale = computed(() => !Number.isFinite(timestamp.value) || (props.now ?? Date.now()) - timestamp.value > 30 * 60 * 1000 || timestamp.value > (props.now ?? Date.now()) + 300000)
const queriedAt = computed(() => Number.isFinite(timestamp.value) ? new Date(timestamp.value).toLocaleString() : '—')
async function query() {
  if (loading.value) return
  loading.value = true
  try {
    const id = props.account.id
    const result = await probeUpstreamBalance(id)
    if (props.account.id === id && result.snapshot) emit('updated', result.snapshot)
  } catch {
    app.showError(t('admin.accounts.upstreamBalance.failed'))
  } finally { loading.value = false }
}
</script>
