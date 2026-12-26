<template>
  <AppLayout>
    <div class="space-y-5">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold">{{ t('nav.billingCenter') }}</h1>
          <p class="mt-1 text-sm text-muted-foreground">
            {{
              zh ? '按来源查看收支、调用费用和退差凭据' : 'Review payments, usage and corrections by source'
            }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <RouterLink to="/usage" class="btn btn-secondary">{{ t('nav.usage') }}</RouterLink>
          <RouterLink v-if="payments" to="/orders" class="btn btn-secondary">{{
            t('nav.myOrders')
          }}</RouterLink>
          <RouterLink v-if="payments" to="/purchase" class="btn btn-primary">{{
            zh ? '充值' : 'Top up'
          }}</RouterLink>
        </div>
      </header>
      <section class="grid gap-3 sm:grid-cols-3">
        <div v-for="v in summary" :key="v.label" class="rounded-2xl border bg-card p-5">
          <p class="text-sm text-muted-foreground">{{ v.label }}</p>
          <p class="mt-2 text-2xl font-semibold tabular-nums">{{ v.value }}</p>
        </div>
      </section>
      <section class="overflow-hidden rounded-2xl border bg-card">
        <nav class="flex flex-wrap gap-2 border-b p-3">
          <button
            v-for="v in tabs"
            :key="v.id"
            :aria-pressed="tab === v.id"
            :class="tab === v.id ? 'bg-muted font-medium' : 'text-muted-foreground'"
            class="rounded-lg px-3 py-2 text-sm hover:bg-muted"
            @click="choose(v.id)"
          >
            {{ v.label }}
          </button>
          <button :disabled="busy" class="btn btn-secondary ms-auto" @click="refresh">
            {{ zh ? '刷新' : 'Refresh' }}
          </button>
        </nav>
        <p class="p-4 text-xs text-muted-foreground">
          {{
            zh
              ? '订单按支付币种列示，充值、兑换和用量之间可能有关联，不应累加。退差单独入账，保留原始消费记录。'
              : 'Orders use their payment currency. Related transactions may overlap. Credits are listed separately from original usage.'
          }}
        </p>
        <div v-if="error" class="px-4 pb-4 text-red-600" role="alert">
          {{ zh ? '本页账单暂时无法加载，请刷新。' : 'Billing records unavailable. Please refresh.' }}
        </div>
        <div v-else-if="busy || !rows.length" class="p-10 text-center text-sm text-muted-foreground">
          {{ busy ? t('common.loading') : zh ? '暂无记录' : 'No entries' }}
        </div>
        <div v-else class="overflow-auto">
          <table class="w-full whitespace-nowrap text-left text-sm tabular-nums">
            <thead class="bg-muted/50 text-xs text-muted-foreground">
              <tr>
                <th
                  v-for="h in zh
                    ? ['时间', '类型', '订单或请求', '状态 / 方式', '金额']
                    : ['Time', 'Type', 'Reference', 'Status / method', 'Amount']"
                  :key="h"
                >
                  {{ h }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr class="border-t" v-for="r in rows" :key="r.id">
                <td>{{ new Date(r.at).toLocaleString() }}</td>
                <td class="font-medium">{{ r.kind }}</td>
                <td class="max-w-64 truncate select-all" :title="r.item">{{ r.item }}</td>
                <td>{{ r.status }}</td>
                <td :class="tab === 'credits' ? 'text-emerald-600' : ''">{{ r.amount }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="flex flex-wrap items-center justify-end gap-3 border-t p-3 text-sm">
          <span v-if="tab === 'usdt'">{{ zh ? '最近 30 笔' : 'Latest 30' }}</span>
          <span v-if="tab === 'credits'">{{ zh ? '最近 100 笔' : 'Latest 100' }}</span>
          <span>{{ page }} / {{ Math.max(1, Math.ceil(total / size)) }}</span>
          <button class="btn btn-secondary" :disabled="page === 1 || busy" @click="go(-1)">
            {{ zh ? '上一页' : 'Previous' }}
          </button>
          <button class="btn btn-secondary" :disabled="page * size >= total || busy" @click="go(1)">
            {{ zh ? '下一页' : 'Next' }}
          </button>
        </div>
      </section>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import AppLayout from '@/components/layout/AppLayout.vue'
import { usdtAPI, networks } from '@/api/usdt'
import { paymentAPI } from '@/api/payment'
import { usageAPI, type UsageStatsWithSavings } from '@/api/usage'
import { redeemAPI } from '@/api/redeem'
import { invoiceAPI } from '@/api/invoice'
import { ops } from '@/api/operations'
const app = useAppStore(),
  auth = useAuthStore()
const { t, locale } = useI18n(),
  zh = computed(() => locale.value.startsWith('zh'))
const payments = computed(() => app.cachedPublicSettings?.payment_enabled === true)
const invoice = ref(false),
  direct = ref(false)
const tabs = computed(() => [
  { id: 'usage', label: zh.value ? '调用费用' : 'Usage' },
  ...(payments.value ? [{ id: 'orders', label: t('nav.myOrders') }] : []),
  ...(payments.value && direct.value
    ? [{ id: 'usdt', label: zh.value ? 'USDT 直充' : 'USDT deposits' }]
    : []),
  { id: 'redeem', label: zh.value ? '兑换与调整' : 'Redemptions' },
  { id: 'credits', label: zh.value ? '退差入账' : 'Credits' },
  ...(payments.value && invoice.value ? [{ id: 'invoice', label: t('invoice.myInvoices') }] : [])
])
const stats = ref<UsageStatsWithSavings>()
const usd = (n: number | undefined) =>
  n == null
    ? '—'
    : new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 8 }).format(
        n
      )
const summary = computed(() => [
  { label: zh.value ? '账户余额' : 'Balance', value: usd(auth.user?.balance) },
  { label: zh.value ? '今日调用费用' : 'Usage today', value: usd(stats.value?.total_actual_cost) },
  { label: zh.value ? '今日请求' : 'Requests today', value: stats.value?.total_requests ?? '—' }
])
const page = ref(1),
  size = 20,
  total = ref(0),
  tab = ref('usage'),
  busy = ref(false),
  error = ref(false)
type Row = { id: number; at: string; kind: string; item: string; status: string; amount: string }
const rows = ref<Row[]>([])
const kind = (s: string) => {
  const names: Record<string, string> = {
    balance: '余额',
    subscription: '订阅',
    concurrency: '并发',
    admin_balance: '余额调整',
    admin_concurrency: '并发调整',
    recharge: '充值'
  }
  return zh.value ? names[s] || s : s
}
let version = 0
async function load() {
  const current = ++version
  const params = { page: page.value, page_size: size }
  busy.value = true
  error.value = false
  rows.value = []
  total.value = 0
  function display(items: Row[], count: number) {
    if (current === version) {
      rows.value = items
      total.value = count
    }
  }
  try {
    switch (tab.value) {
      case 'orders': {
        const { data } = await paymentAPI.getMyOrders(params)
        display(
          data.items.map((r) => ({
            id: r.id,
            at: r.created_at,
            kind: kind(r.order_type),
            item: r.out_trade_no,
            status: t('payment.status.' + r.status.toLowerCase(), r.status),
            amount: r.pay_amount + ' ' + (r.currency || '')
          })),
          data.total
        )
        break
      }
      case 'usdt': {
        const { data } = await usdtAPI.history()
        const deposits = data.deposits || []
        display(
          deposits.slice((page.value - 1) * size, page.value * size).map((r, i) => ({
            id: i,
            at: r.created_at,
            kind: networks[r.chain] || r.chain,
            item: r.tx_hash,
            status: t('usdt.status.' + r.status, r.status),
            amount:
              r.amount +
              ' USDT' +
              (r.status === 'credited' && r.credited_known !== false ? ' · +' + usd(r.credited) : '')
          })),
          deposits.length
        )
        break
      }
      case 'redeem': {
        const data = await redeemAPI.getHistory(page.value, size)
        display(
          data.items.map((r) => ({
            id: r.id,
            at: r.used_at || r.created_at,
            kind: kind(r.type),
            item: '#' + r.id,
            status: r.status,
            amount: r.type.includes('balance') ? usd(r.value) : String(r.value)
          })),
          data.total
        )
        break
      }
      case 'credits': {
        const { data } = await ops.entries(false)
        display(
          data.slice((page.value - 1) * size, page.value * size).map((r, i) => ({
            id: i,
            at: r.at,
            kind: zh.value ? '倍率退差' : 'Correction',
            item: r.item,
            status: zh.value ? '已入账' : 'Credited',
            amount: '+$' + r.amount
          })),
          data.length
        )
        break
      }
      case 'invoice': {
        const data = await invoiceAPI.list(params)
        display(
          data.items.map((r) => ({
            id: r.id,
            at: r.created_at,
            kind: t('invoice.myInvoices'),
            item: r.invoice_no,
            status: r.status,
            amount: r.invoice_amount_cny + ' CNY'
          })),
          data.total
        )
        break
      }
      default: {
        const data = await usageAPI.list(page.value, size)
        display(
          data.items.map((r) => ({
            id: r.id,
            at: r.created_at,
            kind: r.model,
            item: r.request_id,
            status: kind(r.subscription_id ? 'subscription' : 'balance'),
            amount: usd(r.actual_cost)
          })),
          data.total
        )
      }
    }
  } catch {
    if (current === version) error.value = true
  } finally {
    if (current === version) busy.value = false
  }
}
function choose(v: string) {
  page.value = 1
  tab.value = v
  void load()
}
function go(n: number) {
  page.value += n
  void load()
}
function refresh() {
  void auth.refreshUser().catch(() => undefined)
  void usageAPI
    .getStats('today')
    .then((v) => {
      stats.value = v
    })
    .catch(() => {
      stats.value = undefined
    })
  if (payments.value)
    void paymentAPI
      .getCheckoutInfo()
      .then(({ data }) => {
        direct.value = !!data.usdt_direct && !data.balance_disabled
      })
      .catch(() => {
        direct.value = false
      })
  if (payments.value)
    void invoiceAPI
      .availability()
      .then((v) => {
        invoice.value = v.enabled
      })
      .catch(() => {
        invoice.value = false
      })
  void load()
}
onMounted(refresh)
</script>
<style scoped>
th,
td {
  padding: 14px 16px;
}
th:last-child,
td:last-child {
  text-align: right;
}
</style>
