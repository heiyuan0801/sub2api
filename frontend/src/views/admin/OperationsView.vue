<template>
  <AppLayout>
    <div class="space-y-5">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-semibold">{{ tr('title') }}</h1>
          <p v-if="snapshot" class="mt-1 text-xs text-muted-foreground">
            {{ tr('updated') }} {{ local(snapshot.at) }} · {{ tr('interval') }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <button class="btn btn-secondary" :disabled="loading" @click="load()">
            <RefreshCw :size="15" :class="{ 'animate-spin': loading }" />{{ tr('refresh') }}
          </button>
          <button class="btn btn-primary" :disabled="!dirty || saving" @click="save">{{ tr('save') }}</button>
        </div>
      </header>
      <p v-if="error" role="alert" class="rounded-xl bg-destructive/10 p-3 text-sm text-destructive">
        {{ error }}
      </p>
      <template v-if="snapshot">
        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <div v-for="card in cards" :key="card.label" class="rounded-2xl border bg-card p-4">
            <p class="text-xs text-muted-foreground">{{ card.label }}</p>
            <div class="mt-2 text-xl font-semibold tabular-nums" :class="{ 'text-amber-600': card.warn }">
              {{ card.value }}
            </div>
          </div>
        </div>
        <p class="text-xs leading-5 text-muted-foreground">{{ tr('notes') }}</p>
        <OperationsToolkit :snapshot="snapshot" @refresh="load()" />
        <section class="overflow-hidden rounded-2xl border bg-card">
          <div class="flex flex-wrap items-center gap-3 border-b p-4">
            <div class="flex gap-1 rounded-lg bg-muted p-1">
              <button
                v-for="tab in tabs"
                :key="tab"
                class="rounded-md px-3 py-1.5 text-sm"
                :class="mode === tab && 'bg-background font-medium shadow-sm'"
                :aria-pressed="mode === tab"
                @click="mode = tab"
              >
                {{ tr(tab) }}
              </button>
            </div>
            <select
              v-model="site"
              class="input max-w-48"
              :aria-label="tr('sites')"
              :disabled="mode === 'groups'"
            >
              <option value="">{{ tr('sites') }}</option>
              <option v-for="item in sites" :key="item" :value="item">{{ item }}</option>
            </select>
            <input
              v-model.trim="filter"
              type="search"
              class="input max-w-56"
              :placeholder="tr('search')"
              :aria-label="tr('search')"
            />
            <div class="ml-auto flex gap-1 text-xs">
              <button
                v-for="w in [5, 15, 60]"
                :key="w"
                class="rounded-lg px-3 py-2 tabular-nums"
                :class="windowMinutes === w && 'bg-foreground text-background'"
                :aria-pressed="windowMinutes === w"
                @click="windowMinutes = w"
              >
                {{ w }}m
              </button>
            </div>
          </div>
          <div class="max-h-[62vh] overflow-auto">
            <table class="w-full whitespace-nowrap text-right text-sm tabular-nums">
              <thead class="sticky top-0 z-10 bg-muted text-xs text-muted-foreground">
                <tr>
                  <th class="text-left">{{ tr(mode) }} · {{ rows.length }}</th>
                  <template v-if="mode === 'accounts'"
                    ><th>{{ tr('balance') }}</th>
                    <th>{{ tr('left') }}</th></template
                  >
                  <th>{{ tr('requests') }}</th>
                  <th>{{ tr('cache') }}</th>
                  <th>TTFT</th>
                  <th :title="tr('speed')">TPS</th>
                  <th :title="tr('generationHint')">{{ tr('generation') }}</th>
                  <th>{{ tr('cost') }}</th>
                  <th>{{ tr('margin') }}</th>
                  <template v-if="mode === 'accounts'"
                    ><th>{{ tr('wallet') }}</th>
                    <th>{{ tr('breaker') }}</th></template
                  >
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in rows" :key="r.id" class="border-t hover:bg-muted/30">
                  <td class="text-left">
                    <p class="max-w-60 truncate font-medium" :title="r.name">{{ r.name }}</p>
                    <p class="mt-1 text-xs text-muted-foreground">
                      {{ r.site || r.platform }} · {{ r.rate }}×
                    </p>
                  </td>
                  <template v-if="mode === 'accounts'">
                    <td>
                      <span
                        v-if="r.balance?.amount != null"
                        :class="!freshWallet(r, now) && 'text-muted-foreground'"
                        >{{ r.balance.unit }} {{ num(r.balance.amount, 3) }}</span
                      >
                      <span v-else>{{ r.balance?.status || '—' }}</span>
                      <button
                        class="ml-2 text-xs text-primary underline"
                        :disabled="checking.has(r.id)"
                        @click="probe(r)"
                      >
                        {{ checking.has(r.id) ? '…' : tr('probe') }}
                      </button>
                      <p v-if="r.balance" class="mt-1 text-xs text-muted-foreground">
                        {{ r.balance.kind || '' }} · {{ local(r.balance.queried_at) }}
                      </p>
                      <details v-if="r.history?.length" class="mt-1 text-xs text-muted-foreground">
                        <summary class="cursor-pointer">{{ tr('history') }}</summary>
                        <p v-for="v in r.history" :key="v.at" class="mt-1">
                          {{ local(v.at) }} · {{ v.unit }} {{ num(v.amount, 3) }} · {{ v.rate ?? 1 }}×
                        </p>
                      </details>
                    </td>
                    <td :class="(summary.minutes.get(r.id) ?? Infinity) <= 60 && 'text-amber-600'">
                      {{ duration(summary.minutes.get(r.id)) }}
                    </td>
                  </template>
                  <td>{{ r.metrics[windowMinutes]?.requests || 0 }}</td>
                  <td>{{ num(r.metrics[windowMinutes]?.cache, 1, '%') }}</td>
                  <td>{{ num(r.metrics[windowMinutes]?.ttft, 0, ' ms') }}</td>
                  <td>{{ num(r.metrics[windowMinutes]?.tps, 1) }}</td>
                  <td>{{ num(r.metrics[windowMinutes]?.generation, 1) }}</td>
                  <td>{{ money(r.cost) }}</td>
                  <td :class="r.revenue < r.cost && 'text-destructive'">{{ money(r.revenue - r.cost) }}</td>
                  <template v-if="mode === 'accounts'">
                    <td>
                      <input
                        v-model="policy.wallets[r.id]"
                        maxlength="32"
                        :disabled="!r.site"
                        :aria-label="tr('wallet') + r.name"
                        :placeholder="tr('independent')"
                        class="input !w-28 text-xs"
                        @input="dirty = true"
                      />
                    </td>
                    <td>
                      <input
                        v-model="policy.breakers[r.id]"
                        type="checkbox"
                        :aria-label="tr('breaker') + r.name"
                        @change="dirty = true"
                      />
                    </td>
                  </template>
                </tr>
                <tr v-if="!rows.length">
                  <td colspan="13" class="text-center text-muted-foreground">{{ tr('empty') }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="border-t p-4 text-xs leading-5 text-muted-foreground">
            {{ mode === 'accounts' ? tr('policyHint') : tr('generationHint') }}
          </p>
        </section>
        <section class="rounded-2xl border bg-card p-5">
          <div class="mb-4 grid gap-3 border-b pb-4 text-sm">
            <label class="flex items-center gap-2"
              ><input v-model="policy.probe_balances" type="checkbox" @change="dirty = true" />{{
                tr('probeBalances')
              }}</label
            >
            <label class="flex items-center gap-2"
              ><input v-model="policy.runway_alerts" type="checkbox" @change="dirty = true" />{{
                tr('runwayAlerts')
              }}</label
            >
          </div>
          <h2 class="font-semibold">{{ tr('guard') }}</h2>
          <p class="mt-1 text-xs leading-5 text-muted-foreground">{{ tr('guardHint') }}</p>
          <div class="mt-4 grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-[1fr_1.5fr_1fr_1.5fr_auto]">
            <label
              >{{ tr('global')
              }}<select v-model="policy.pricing" class="input" @change="dirty = true">
                <option v-for="v in guards" :key="v" :value="v">{{ tr(v) }}</option>
              </select></label
            >
            <label
              >{{ tr('groups')
              }}<select v-model="group" class="input">
                <option v-for="r in snapshot.groups" :key="r.id" :value="r.id">{{ r.name }}</option>
              </select></label
            >
            <label
              >{{ tr('override')
              }}<select v-model="groupMode" class="input" :disabled="!group">
                <option value="">{{ tr('inherit') }}</option>
                <option v-for="v in guards" :key="v" :value="v">{{ tr(v) }}</option>
              </select></label
            >
            <label
              >{{ tr('model')
              }}<input
                v-model.trim="model"
                class="input"
                maxlength="256"
                :placeholder="tr('scan')"
                @keyup.enter="review"
            /></label>
            <button class="btn btn-secondary" :disabled="!group || reviewing" @click="review">
              {{ tr('check') }}
            </button>
          </div>
          <div v-if="prices" class="mt-4 overflow-auto">
            <table class="w-full whitespace-nowrap text-left text-sm">
              <thead>
                <tr>
                  <th>{{ tr('model') }}</th>
                  <th>{{ tr('upstream') }}</th>
                  <th>{{ tr('billed') }}</th>
                  <th>{{ tr('source') }}</th>
                  <th>{{ tr('multiplier') }}</th>
                  <th>{{ tr('unit') }}</th>
                  <th>{{ tr('status') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="v in prices" :key="v.model" class="border-t">
                  <td>{{ v.model }}</td>
                  <td>{{ v.upstream }}</td>
                  <td>{{ v.billed || '—' }}</td>
                  <td>{{ v.source || '—' }} {{ v.mode }}</td>
                  <td>{{ v.rate }} × {{ v.time_rate }}</td>
                  <td>{{ v.per_request ?? (v.input != null ? v.input + ' / ' + v.output : '—') }}</td>
                  <td :class="v.status === 'missing' ? 'text-destructive' : 'text-emerald-600'">
                    {{ tr(v.status) }}
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-if="!prices.length" class="py-4 text-sm text-muted-foreground">{{ tr('empty') }}</p>
          </div>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import OperationsToolkit from '@/components/admin/OperationsToolkit.vue'
import { computed, ref, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw } from '@/components/icons/siteGlyphs'
import AppLayout from '@/components/layout/AppLayout.vue'
import { probeUpstreamBalance } from '@/api/admin/accounts'
import {
  checkPrices,
  freshWallet,
  getAssets,
  savePolicy,
  walletSummary,
  type AssetRow,
  type Guard,
  type Policy,
  type Price,
  type Snapshot
} from '@/api/admin/upstreamAssets'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const tr = (key: string) => t('upstreamAssets.' + key)
const app = useAppStore()
const snapshot = ref<Snapshot>()
const policy = ref<Policy>({
  probe_balances: false,
  runway_alerts: false,
  pricing: 'warn',
  groups: {},
  wallets: {},
  breakers: {}
})
const dirty = ref(false)
const saving = ref(false)
const error = ref('')
const loading = ref(false)
const tabs = ['accounts', 'groups'] as const
const guards: Guard[] = ['off', 'warn', 'block']
const mode = ref<(typeof tabs)[number]>('accounts')
const windowMinutes = ref(15)
const site = ref('')
const filter = ref('')
const now = ref(Date.now())
const checking = ref(new Set<number>())
const group = ref<number>()
const model = ref('')
const reviewing = ref(false)
const prices = ref<Price[]>()
const groupMode = computed<Guard | ''>({
  get: () => (group.value ? (policy.value.groups[group.value] ?? '') : ''),
  set(v) {
    if (!group.value) return
    if (v) policy.value.groups[group.value] = v
    else delete policy.value.groups[group.value]
    dirty.value = true
  }
})
watch([group, model], () => {
  prices.value = undefined
})
const sites = computed(() =>
  Array.from(new Set(snapshot.value?.accounts.map((r) => r.site).filter((s): s is string => !!s))).sort()
)
const accounts = computed(
  () =>
    snapshot.value?.accounts.filter((r) => !site.value || mode.value === 'groups' || r.site === site.value) ??
    []
)
const rows = computed(() =>
  (mode.value === 'groups' ? snapshot.value?.groups || [] : accounts.value).filter((r) =>
    [r.name, r.platform, r.site].some((s) => s?.toLowerCase().includes(filter.value.toLowerCase()))
  )
)
const summary = computed(() => walletSummary(accounts.value, policy.value.wallets, now.value))
const cards = computed(() => {
  const cost = accounts.value.reduce((v, r) => v + r.cost, 0)
  const revenue = accounts.value.reduce((v, r) => v + r.revenue, 0)
  return [
    { label: tr('total'), value: money(summary.value.total) },
    { label: tr('cost'), value: money(cost) },
    { label: tr('margin'), value: money(revenue - cost), warn: revenue < cost },
    { label: tr('low'), value: summary.value.low, warn: summary.value.low > 0 }
  ]
})

function local(value: string) {
  return new Date(value).toLocaleString()
}
function num(value: number | null | undefined, decimals: number, suffix = '') {
  return value == null ? '—' : value.toFixed(decimals) + suffix
}
function money(value: number) {
  return '$' + value.toFixed(3)
}
function duration(m?: number) {
  return m == null
    ? '—'
    : m < 60
      ? Math.ceil(m) + ' min'
      : m < 1440
        ? (m / 60).toFixed(1) + ' h'
        : (m / 1440).toFixed(1) + ' d'
}
async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  try {
    const { data } = await getAssets()
    snapshot.value = data.snapshot
    now.value = Date.now()
    if (!dirty.value) {
      const p = data.policy
      policy.value = {
        pricing: p.pricing,
        probe_balances: !!p.probe_balances,
        runway_alerts: !!p.runway_alerts,
        groups: p.groups || {},
        wallets: p.wallets || {},
        breakers: p.breakers || {}
      }
    }
    group.value ??= data.snapshot.groups[0]?.id
  } catch {
    error.value = tr('failed')
  } finally {
    loading.value = false
  }
}
async function save() {
  if (saving.value) return
  const p = policy.value
  const body = { ...p, wallets: Object.fromEntries(Object.entries(p.wallets).filter(([, v]) => v.trim())) }
  const before = JSON.stringify(p)
  saving.value = true
  try {
    await savePolicy(body)
    dirty.value = before !== JSON.stringify(policy.value)
    app.showSuccess(tr('saved'))
  } catch {
    app.showError(tr('failed'))
  } finally {
    saving.value = false
  }
}
async function probe(row: AssetRow) {
  checking.value.add(row.id)
  try {
    const data = await probeUpstreamBalance(row.id)
    const target = snapshot.value?.accounts.find((v) => v.id === row.id)
    if (target && data.snapshot?.balance) target.balance = data.snapshot.balance
    now.value = Date.now()
  } catch {
    app.showError(tr('failed'))
  } finally {
    checking.value.delete(row.id)
  }
}
async function review() {
  if (!group.value || reviewing.value) return
  const id = group.value
  const query = model.value
  reviewing.value = true
  try {
    const { data } = await checkPrices(id, query)
    if (id === group.value && query === model.value) prices.value = data
  } catch {
    app.showError(tr('failed'))
  } finally {
    reviewing.value = false
  }
}
let timer: ReturnType<typeof setInterval>
onMounted(() => {
  void load()
  timer = setInterval(() => {
    if (!document.hidden) void load()
  }, 60000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
th,
td {
  padding: 0.875rem 1rem;
}
th {
  font-weight: 500;
}
label {
  font-size: 0.8125rem;
}
label .input {
  display: block;
  width: 100%;
  margin-top: 0.375rem;
}
</style>
