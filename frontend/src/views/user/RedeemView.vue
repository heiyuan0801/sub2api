<template>
  <AppLayout>
    <div class="mx-auto max-w-2xl space-y-6">
      <PageHeader :title="t('redeem.title')" :description="t('redeem.description')" />

      <!-- Current Balance Card -->
      <div class="rounded-2xl border border-border/80 bg-card p-6 shadow-sm">
        <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div class="flex items-center gap-4">
            <div
              class="flex size-12 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white shadow-sm"
            >
              <Icon name="creditCard" size="md" :stroke-width="2" />
            </div>
            <div>
              <p class="text-xs font-medium text-muted-foreground">
                {{ t('redeem.currentBalance') }}
              </p>
              <p class="mt-1 text-3xl font-bold tracking-tight tabular-nums text-foreground">
                ${{ user?.balance?.toFixed(2) || '0.00' }}
              </p>
            </div>
          </div>
          <div
            class="inline-flex w-fit items-center gap-2 rounded-full border border-border bg-muted/40 px-3.5 py-1.5 text-xs font-medium tabular-nums text-muted-foreground"
          >
            <Icon name="bolt" size="xs" class="text-sky-500" />
            <span>
              {{ t('redeem.concurrency') }}:
              <span class="font-semibold text-foreground">{{ user?.concurrency || 0 }}</span>
              {{ t('redeem.requests') }}
            </span>
          </div>
        </div>
      </div>

      <!-- Redeem Form -->
      <div class="rounded-2xl border border-border/80 bg-card p-6 shadow-sm">
        <form @submit.prevent="handleRedeem" class="space-y-4">
          <div>
            <label for="code" class="mb-1.5 block text-sm font-medium text-foreground">
              {{ t('redeem.redeemCodeLabel') }}
            </label>
            <div class="relative mt-1">
              <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3.5">
                <Icon name="gift" size="sm" class="text-muted-foreground" />
              </div>
              <input
                id="code"
                v-model="redeemCode"
                type="text"
                required
                :placeholder="t('redeem.redeemCodePlaceholder')"
                :disabled="submitting"
                class="h-11 w-full rounded-xl border border-border bg-background pl-10 pr-4 font-mono text-sm text-foreground placeholder:font-sans placeholder:text-muted-foreground transition-colors focus:border-ring focus:outline-none focus:ring-2 focus:ring-ring/20 disabled:cursor-not-allowed disabled:opacity-50"
              />
            </div>
            <p class="mt-1.5 text-xs text-muted-foreground">
              {{ t('redeem.redeemCodeHint') }}
            </p>
          </div>

          <button
            type="submit"
            :disabled="!redeemCode || submitting"
            class="btn btn-primary h-10 w-full text-sm"
          >
            <svg
              v-if="submitting"
              class="-ml-1 mr-1.5 size-4 animate-spin"
              fill="none"
              viewBox="0 0 24 24"
            >
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              ></circle>
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              ></path>
            </svg>
            <Icon v-else name="checkCircle" size="sm" />
            <span>{{ submitting ? t('redeem.redeeming') : t('redeem.redeemButton') }}</span>
          </button>
        </form>
      </div>

      <!-- Success Message -->
      <transition name="fade">
        <div
          v-if="redeemResult"
          class="rounded-2xl border border-emerald-500/30 bg-emerald-500/10 p-5 shadow-sm"
        >
          <div class="flex items-start gap-3.5">
            <div
              class="flex size-9 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white shadow-sm"
            >
              <Icon name="checkCircle" size="sm" :stroke-width="2" />
            </div>
            <div class="min-w-0 flex-1">
              <h3 class="text-sm font-semibold text-emerald-800 dark:text-emerald-300">
                {{ t('redeem.redeemSuccess') }}
              </h3>
              <div class="mt-1.5 text-sm text-emerald-700 dark:text-emerald-300/90">
                <p>{{ redeemResult.message }}</p>
                <div class="mt-2.5 space-y-1 tabular-nums">
                  <p v-if="redeemResult.type === 'balance'" class="font-medium">
                    {{ t('redeem.added') }}: ${{ redeemResult.value.toFixed(2) }}
                  </p>
                  <p v-else-if="redeemResult.type === 'concurrency'" class="font-medium">
                    {{ t('redeem.added') }}: {{ redeemResult.value }}
                    {{ t('redeem.concurrentRequests') }}
                  </p>
                  <p v-else-if="redeemResult.type === 'subscription'" class="font-medium">
                    {{ t('redeem.subscriptionAssigned') }}
                    <span v-if="redeemResult.group_name"> - {{ redeemResult.group_name }}</span>
                    <span v-if="redeemResult.validity_days">
                      ({{
                        t('redeem.subscriptionDays', { days: redeemResult.validity_days })
                      }})</span
                    >
                  </p>
                  <p v-if="redeemResult.new_balance !== undefined">
                    {{ t('redeem.newBalance') }}:
                    <span class="font-semibold">${{ redeemResult.new_balance.toFixed(2) }}</span>
                  </p>
                  <p v-if="redeemResult.new_concurrency !== undefined">
                    {{ t('redeem.newConcurrency') }}:
                    <span class="font-semibold"
                      >{{ redeemResult.new_concurrency }} {{ t('redeem.requests') }}</span
                    >
                  </p>
                </div>
              </div>
            </div>
          </div>
        </div>
      </transition>

      <!-- Error Message -->
      <transition name="fade">
        <div
          v-if="errorMessage"
          class="rounded-2xl border border-red-500/30 bg-red-500/10 p-5 shadow-sm"
        >
          <div class="flex items-start gap-3.5">
            <div
              class="flex size-9 shrink-0 items-center justify-center rounded-full bg-red-500 text-white shadow-sm"
            >
              <Icon name="exclamationCircle" size="sm" :stroke-width="2" />
            </div>
            <div class="min-w-0 flex-1">
              <h3 class="text-sm font-semibold text-red-800 dark:text-red-300">
                {{ t('redeem.redeemFailed') }}
              </h3>
              <p class="mt-1.5 text-sm text-red-700 dark:text-red-300/90">
                {{ errorMessage }}
              </p>
            </div>
          </div>
        </div>
      </transition>

      <!-- Information Card -->
      <div class="rounded-2xl border border-border/80 bg-muted/40 p-5">
        <div class="flex items-start gap-3.5">
          <div
            class="flex size-9 shrink-0 items-center justify-center rounded-full bg-sky-500 text-white shadow-sm"
          >
            <Icon name="infoCircle" size="sm" :stroke-width="2" />
          </div>
          <div class="min-w-0 flex-1">
            <h3 class="text-sm font-semibold text-foreground">
              {{ t('redeem.aboutCodes') }}
            </h3>
            <ul class="mt-2 list-inside list-disc space-y-1 text-sm text-muted-foreground">
              <li>{{ t('redeem.codeRule1') }}</li>
              <li>{{ t('redeem.codeRule2') }}</li>
              <li>
                {{ t('redeem.codeRule3') }}
                <span
                  v-if="contactInfo"
                  class="ml-1.5 inline-flex items-center rounded-md border border-border bg-background px-2 py-0.5 text-xs font-medium text-foreground"
                >
                  {{ contactInfo }}
                </span>
              </li>
              <li>{{ t('redeem.codeRule4') }}</li>
            </ul>
          </div>
        </div>
      </div>

      <!-- Recent Activity -->
      <div class="overflow-hidden rounded-2xl border border-border/80 bg-card shadow-sm">
        <div class="border-b border-border/80 px-6 py-4">
          <h2 class="text-base font-semibold tracking-tight text-foreground">
            {{ t('redeem.recentActivity') }}
          </h2>
        </div>
        <div class="p-6">
          <!-- Loading State -->
          <div v-if="loadingHistory" class="space-y-3">
            <div
              v-for="i in 3"
              :key="`redeem-sk-${i}`"
              class="flex items-center justify-between gap-4 rounded-xl border border-border/60 bg-muted/30 p-4"
            >
              <div class="flex items-center gap-3.5">
                <Skeleton class="size-9 shrink-0 rounded-full" />
                <div class="space-y-2">
                  <Skeleton class="h-3.5 w-36" />
                  <Skeleton class="h-3 w-28" />
                </div>
              </div>
              <div class="flex flex-col items-end space-y-1.5">
                <Skeleton class="h-3.5 w-16" />
                <Skeleton class="h-3 w-20" />
              </div>
            </div>
          </div>

          <!-- History List -->
          <div v-else-if="history.length > 0" class="divide-y divide-border/70 rounded-xl border border-border/70 bg-background">
            <div
              v-for="item in history"
              :key="item.id"
              class="flex items-center justify-between gap-4 px-4 py-3.5 transition-colors hover:bg-muted/30"
            >
              <div class="flex min-w-0 items-center gap-3.5">
                <div
                  :class="[
                    'flex size-9 shrink-0 items-center justify-center rounded-full text-white shadow-sm',
                    isBalanceType(item.type)
                      ? item.value >= 0
                        ? 'bg-emerald-500'
                        : 'bg-red-500'
                      : isSubscriptionType(item.type)
                        ? 'bg-violet-500'
                        : item.value >= 0
                          ? 'bg-sky-500'
                          : 'bg-amber-500'
                  ]"
                >
                  <!-- 余额类型图标 -->
                  <Icon v-if="isBalanceType(item.type)" name="dollar" size="sm" :stroke-width="2" />
                  <!-- 订阅类型图标 -->
                  <Icon v-else-if="isSubscriptionType(item.type)" name="badge" size="sm" :stroke-width="2" />
                  <!-- 并发类型图标 -->
                  <Icon v-else name="bolt" size="sm" :stroke-width="2" />
                </div>
                <div class="min-w-0">
                  <p class="truncate text-sm font-medium text-foreground">
                    {{ getHistoryItemTitle(item) }}
                  </p>
                  <p class="text-xs tabular-nums text-muted-foreground">
                    {{ formatDateTime(item.used_at) }}
                  </p>
                </div>
              </div>
              <div class="shrink-0 text-right">
                <p
                  :class="[
                    'text-sm font-semibold tabular-nums',
                    isBalanceType(item.type)
                      ? item.value >= 0
                        ? 'text-emerald-600 dark:text-emerald-400'
                        : 'text-red-600 dark:text-red-400'
                      : isSubscriptionType(item.type)
                        ? 'text-violet-600 dark:text-violet-400'
                        : item.value >= 0
                          ? 'text-sky-600 dark:text-sky-400'
                          : 'text-amber-600 dark:text-amber-400'
                  ]"
                >
                  {{ formatHistoryValue(item) }}
                </p>
                <p
                  v-if="!isAdminAdjustment(item.type) && !isInvoiceLedger(item.type)"
                  class="font-mono text-xs text-muted-foreground"
                >
                  {{ item.code.slice(0, 8) }}...
                </p>
                <p v-else-if="isAdminAdjustment(item.type)" class="text-xs text-muted-foreground">
                  {{ t('redeem.adminAdjustment') }}
                </p>
                <!-- Display notes for admin adjustments -->
                <p
                  v-if="item.notes && (invoiceEnabled || !isInvoiceLedger(item.type))"
                  class="mt-1 max-w-[200px] truncate text-xs italic text-muted-foreground"
                  :title="item.notes"
                >
                  {{ item.notes }}
                </p>
              </div>
            </div>
          </div>

          <!-- Empty State -->
          <div v-else class="flex flex-col items-center justify-center py-10 text-center">
            <div
              class="mb-3 flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground"
            >
              <Icon name="clock" size="lg" />
            </div>
            <p class="text-sm text-muted-foreground">
              {{ t('redeem.historyWillAppear') }}
            </p>
          </div>

          <div
            class="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-border/80 pt-4 text-sm text-muted-foreground"
          >
            <span class="tabular-nums">{{ t('common.total') }}: {{ historyTotal }} {{ t('pagination.results') }}</span>
            <div class="flex flex-wrap items-center gap-2.5">
              <label class="inline-flex items-center gap-2 text-xs text-muted-foreground">
                {{ t('pagination.perPage') }}
                <Select
                  v-model="historyPageSize"
                  :aria-label="t('pagination.perPage')"
                  :options="[20, 50, 100].map(value => ({ value, label: String(value) }))"
                  class="w-20 tabular-nums"
                  :disabled="loadingHistory || submitting"
                  @change="fetchHistory(1)"
                />
              </label>
              <button
                type="button"
                class="btn btn-secondary h-9 px-3 text-xs"
                :disabled="loadingHistory || submitting || historyPage <= 1"
                @click="fetchHistory(historyPage - 1)"
              >{{ t('pagination.previous') }}</button>
              <button
                type="button"
                class="btn btn-secondary h-9 px-3 text-xs"
                :disabled="loadingHistory || submitting || historyPage * historyPageSize >= historyTotal"
                @click="fetchHistory(historyPage + 1)"
              >{{ t('pagination.next') }}</button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { redeemAPI, authAPI, type RedeemHistoryItem } from '@/api'
import { useInvoiceAvailability } from '@/composables/useInvoiceAvailability'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import { Skeleton } from '@/components/ui/skeleton'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()
const { invoiceEnabled } = useInvoiceAvailability()

const user = computed(() => authStore.user)

const redeemCode = ref('')
const submitting = ref(false)
const redeemResult = ref<{
  message: string
  type: string
  value: number
  new_balance?: number
  new_concurrency?: number
  group_name?: string
  validity_days?: number
} | null>(null)
const errorMessage = ref('')

// History data
const history = ref<RedeemHistoryItem[]>([])
const loadingHistory = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(20)
const historyTotal = ref(0)
let historyRequest = 0
let loadedHistoryPageSize = 20
const contactInfo = ref('')

// Helper functions for history display
const isInvoiceLedger = (type: string) => type === 'invoice_fee' || type === 'invoice_fee_refund'

const isBalanceType = (type: string) => {
  return type === 'balance' || type === 'admin_balance' || isInvoiceLedger(type)
}

const isSubscriptionType = (type: string) => {
  return type === 'subscription'
}

const isAdminAdjustment = (type: string) => {
  return type === 'admin_balance' || type === 'admin_concurrency'
}

const getHistoryItemTitle = (item: RedeemHistoryItem) => {
  if (!invoiceEnabled.value && isInvoiceLedger(item.type)) return t('invoice.balanceAdjustment')
  if (item.type === 'invoice_fee') return t('invoice.feeDeducted')
  if (item.type === 'invoice_fee_refund') return t('invoice.feeRefunded')
  if (item.type === 'balance') {
    return t('redeem.balanceAddedRedeem')
  } else if (item.type === 'admin_balance') {
    return item.value >= 0 ? t('redeem.balanceAddedAdmin') : t('redeem.balanceDeductedAdmin')
  } else if (item.type === 'concurrency') {
    return t('redeem.concurrencyAddedRedeem')
  } else if (item.type === 'admin_concurrency') {
    return item.value >= 0 ? t('redeem.concurrencyAddedAdmin') : t('redeem.concurrencyReducedAdmin')
  } else if (item.type === 'subscription') {
    return t('redeem.subscriptionAssigned')
  }
  return t('common.unknown')
}

const formatHistoryValue = (item: RedeemHistoryItem) => {
  if (isInvoiceLedger(item.type)) {
    return new Intl.NumberFormat(undefined, {
      style: 'currency', currency: 'USD', signDisplay: 'always', currencyDisplay: 'narrowSymbol',
      minimumFractionDigits: 2, maximumFractionDigits: 8,
    }).format(item.value)
  }
  if (isBalanceType(item.type)) {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}$${item.value.toFixed(2)}`
  } else if (isSubscriptionType(item.type)) {
    // 订阅类型显示有效天数和分组名称
    const days = item.validity_days || Math.round(item.value)
    const groupName = item.group?.name || ''
    return groupName ? `${days}${t('redeem.days')} - ${groupName}` : `${days}${t('redeem.days')}`
  } else {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}${item.value} ${t('redeem.requests')}`
  }
}

const fetchHistory = async (page = 1) => {
  const request = ++historyRequest
  const pageSize = historyPageSize.value
  loadingHistory.value = true
  try {
    const result = await redeemAPI.getHistory(page, pageSize)
    if (request !== historyRequest) return
    history.value = result.items
    historyTotal.value = result.total
    historyPage.value = page
    historyPageSize.value = pageSize
    loadedHistoryPageSize = pageSize
  } catch (error) {
    if (request !== historyRequest) return
    historyPageSize.value = loadedHistoryPageSize
    appStore.showError(t('redeem.historyLoadFailed'))
    console.error('Failed to fetch history:', error)
  } finally {
    if (request === historyRequest) loadingHistory.value = false
  }
}

const handleRedeem = async () => {
  if (!redeemCode.value.trim()) {
    appStore.showError(t('redeem.pleaseEnterCode'))
    return
  }

  submitting.value = true
  errorMessage.value = ''
  redeemResult.value = null

  try {
    const result = await redeemAPI.redeem(redeemCode.value.trim())

    redeemResult.value = result

    // Refresh user data to get updated balance/concurrency
    try {
      await authStore.refreshUser()
    } catch (error) {
      console.error('Failed to refresh user after redeem:', error)
      appStore.showWarning(t('redeem.userRefreshFailed'))
    }

    // If subscription type, immediately refresh subscription status
    if (result.type === 'subscription') {
      try {
        await subscriptionStore.fetchActiveSubscriptions(true) // force refresh
      } catch (error) {
        console.error('Failed to refresh subscriptions after redeem:', error)
        appStore.showWarning(t('redeem.subscriptionRefreshFailed'))
      }
    }

    // Clear the input
    redeemCode.value = ''

    // Refresh history
    await fetchHistory()

    // Show success toast
    appStore.showSuccess(t('redeem.codeRedeemSuccess'))
  } catch (error: any) {
    errorMessage.value = error.response?.data?.detail || t('redeem.failedToRedeem')

    appStore.showError(t('redeem.redeemFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  fetchHistory()
  try {
    const settings = await authAPI.getPublicSettings()
    contactInfo.value = settings.contact_info || ''
  } catch (error) {
    console.error('Failed to load contact info:', error)
  }
})
</script>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: all 0.3s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
