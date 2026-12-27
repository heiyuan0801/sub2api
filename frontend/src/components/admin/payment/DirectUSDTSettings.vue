<template>
  <section class="card space-y-4 p-5 text-sm">
    <div class="flex items-start justify-between gap-3">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <img :src="coin" alt="" class="size-5" />
          <h3 class="font-semibold">{{ t('usdt.title') }}</h3>
          <span v-if="report" class="rounded-full px-2 py-0.5 text-xs" :class="report.running && report.wallet_ready ? 'bg-emerald-500/10 text-emerald-600' : 'bg-muted text-muted-foreground'">
            {{ t(report.wallet_ready ? report.running ? 'usdt.admin.running' : 'usdt.admin.paused' : 'usdt.admin.locked') }}
          </span>
        </div>
        <p class="mt-1.5 text-xs leading-5 text-muted-foreground">{{ t('usdt.admin.intro') }}</p>
      </div>
      <button type="button" :aria-label="t('common.refresh')" class="p-2 hover:text-primary" :disabled="busy" @click="load">
        <RefreshCw :size="16" :class="{ 'animate-spin': busy }" />
      </button>
    </div>
    <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
    <p v-if="!report && !error && !busy" class="rounded-lg border border-dashed border-border p-4 text-xs leading-5 text-muted-foreground">{{ t('usdt.admin.setup') }}</p>
    <TotpStepUpDialog :controller="proof" funds />
    <p v-if="report?.running" class="text-xs" :class="report.ready ? 'text-emerald-600' : 'text-amber-600'">
      {{ zh ? '归集检查' : 'Sweep check' }} · {{ report.ready ? (zh ? '就绪' : 'Ready') : report.reason ? t('usdt.gate.' + report.reason, report.reason) : (zh ? '尚未就绪' : 'Not ready') }}
    </p>
    <fieldset v-if="report && form" class="min-w-0 space-y-4" :disabled="busy">
      <label class="flex items-center gap-2 font-medium">
        <input v-model="form.enabled" type="checkbox" class="rounded" :disabled="!report.wallet_ready && !form.enabled" />
        {{ t('usdt.admin.enabled') }}
      </label>
      <div class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
        <label v-for="item in report.networks" :key="item.chain" class="cursor-pointer space-y-2 rounded-lg border p-3"
          :class="form.chains.includes(item.chain) ? 'border-emerald-500 bg-emerald-500/5' : 'border-border'">
          <span class="flex flex-wrap items-center gap-2">
            <input v-model="form.chains" type="checkbox" :value="item.chain" class="rounded" />
            <span class="font-medium">{{ networks[item.chain] }}</span>
            <small v-if="item.state" :class="item.state === 'synced' ? 'text-emerald-600' : 'text-amber-600'">{{ t('usdt.status.' + item.state, item.state) }}</small>
          </span>
          <span class="block text-xs leading-5 text-muted-foreground">
            {{ t('usdt.admin.nodes', { count: item.nodes }) }} · {{ t('usdt.admin.confirm', { count: item.confirmations }) }}
            <span v-if="form.sweep_auto" class="block">{{ t('usdt.admin.single', { amount: item.sweep_minimum }) }}</span>
            <span class="block tabular-nums">RPC {{ item.latency_ms == null ? '—' : item.latency_ms + ' ms' }} · {{ zh ? '待扫区块' : 'Lag' }} {{ item.unscanned ?? '—' }} · {{ zh ? '待确认' : 'Pending' }} {{ item.pending ?? '—' }}</span>
            <span class="block break-all" :class="item.enough === false ? 'text-red-600' : ''">Gas {{ item.gas || '—' }} {{ item.enough === false ? (zh ? '不足' : 'Low') : '' }}</span>
            <span v-if="item.head != null" class="block break-all tabular-nums">{{ t('usdt.admin.block') }} {{ item.cursor ?? '—' }} / {{ item.head }}</span>
          </span>
        </label>
      </div>
      <p v-if="removing" class="text-xs text-amber-600">{{ t('usdt.admin.stop') }}</p>
      <div class="grid gap-3 sm:grid-cols-2">
        <label>{{ t('usdt.admin.min') }}<input v-model.number="form.credit_min_amount" type="number" min="0.01" step="0.01" class="input mt-1 w-full" /></label>
        <label>{{ t('usdt.admin.max') }}<input v-model.number="form.credit_max_amount" type="number" min="0.01" max="1000000" step="0.01" class="input mt-1 w-full" /></label>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('usdt.rate') }}</p>
      <div class="space-y-3 border-t border-border pt-4">
        <label class="flex items-center gap-2 font-medium">
          <input v-model="form.sweep_auto" type="checkbox" class="rounded" :disabled="!report.can_sweep || !form.enabled" />
          {{ t('usdt.admin.sweep') }}
        </label>
        <p class="text-xs leading-5 text-muted-foreground">{{ t(report.can_sweep ? 'usdt.admin.sweepHint' : 'usdt.admin.sweepLocked') }}</p>
        <template v-if="report.can_sweep">
          <div v-for="family in families" :key="family.name" class="space-y-1 rounded-lg bg-muted/50 p-3 text-xs">
            <p>{{ family.name }} · {{ t('usdt.admin.receiver') }}</p>
            <code class="block select-all break-all font-semibold">{{ family.to || '—' }}</code>
            <p>{{ t('usdt.admin.gas') }}</p>
            <code class="block select-all break-all">{{ family.gas || '—' }}</code>
          </div>
          <label v-if="form.sweep_auto" class="block">{{ t('usdt.admin.threshold') }}
            <input v-model.number="form.sweep_global_threshold" type="number" min="1" step="0.01" class="input mt-1 w-full" />
          </label>
          <label v-if="form.enabled && form.sweep_auto" class="flex items-start gap-2 text-xs leading-5 text-amber-700 dark:text-amber-400">
            <input v-model="approved" type="checkbox" class="mt-0.5 rounded" />
            {{ t('usdt.admin.confirmSweep') }}
          </label>
        </template>
      </div>
      <div class="flex flex-wrap items-center justify-end gap-3">
        <p v-if="invalid" class="text-xs text-amber-600">{{ t('usdt.admin.needNetwork') }}</p>
        <button type="button" class="btn btn-primary" :disabled="invalid || (form.enabled && form.sweep_auto && !approved)" @click="save">{{ t('usdt.admin.save') }}</button>
      </div>
      <details v-for="kind in eventKinds" :key="kind" class="border-t border-border pt-3">
        <summary class="cursor-pointer font-medium">{{ t(kind === 'sweeps' ? 'usdt.admin.records' : 'usdt.history') }}</summary>
        <p v-if="!report[kind].length" class="mt-2 text-xs text-muted-foreground">{{ t('usdt.empty') }}</p>
        <div v-for="(row, i) in report[kind]" :key="i" class="mt-3 grid gap-1 text-xs sm:grid-cols-2">
          <span>{{ networks[row.chain] }} · {{ row.amount }} USDT · {{ t('usdt.status.' + row.status, row.status) }}</span>
          <span class="text-muted-foreground sm:text-right">{{ new Date(row.time).toLocaleString() }}</span>
          <button v-if="kind === 'sweeps' && report.running && row.id && row.tx && row.status !== 'swept'" type="button" class="btn btn-secondary w-fit" @click="reconcile(row.id)">{{ zh ? '核对链上状态' : 'Reconcile' }}</button>
          <code class="select-all break-all text-muted-foreground sm:col-span-2">{{ row.tx }}</code>
        </div>
      </details>
    </fieldset>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RefreshCw } from '@/components/icons/siteGlyphs'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { usdtAPI, networks, type Policy, type USDTReport } from '@/api/usdt'
import coin from '@/assets/icons/bepusdt.svg'

import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useStepUp, StepUpCancelledError } from '@/composables/useStepUp'
const proof = useStepUp()
const { t, locale } = useI18n()
const zh = computed(() => locale?.value?.startsWith('zh') ?? true)
const app = useAppStore()
const eventKinds = ['deposits', 'sweeps'] as const
const report = ref<USDTReport>()
const form = ref<Policy>()
const busy = ref(false)
const approved = ref(false)
const error = ref('')
const removing = computed(() => report.value?.policy.enabled && report.value.policy.chains.some(key => !form.value?.enabled || !form.value.chains.includes(key)))
const families = computed(() => {
  const r = report.value
  const selected = form.value?.chains ?? []
  if (!r) return []
  const list = []
  if (selected.some(n => n !== 'solana')) list.push({ name: 'EVM', to: r.evm, gas: r.gas_evm })
  if (selected.includes('solana')) list.push({ name: 'Solana', to: r.solana, gas: r.gas_solana })
  return list
})
const invalid = computed(() => {
  const p = form.value
  if (!p) return true
  if (!p.enabled) return false
  return !p.chains.length || p.credit_min_amount < 0.01 || p.credit_max_amount < p.credit_min_amount || p.credit_max_amount > 1000000 ||
    (p.sweep_auto && (!report.value?.can_sweep || p.sweep_global_threshold < 1 || families.value.some(f => !f.to || !f.gas)))
})
watch(form, () => { approved.value = false }, { deep: true })
async function load() {
  busy.value = true
  error.value = ''
  try {
    const { data } = await usdtAPI.report()
    report.value = data.report
    form.value = data.report && { ...data.report.policy, chains: [...data.report.policy.chains] }
  } catch {
    error.value = t('usdt.admin.error')
  } finally {
    busy.value = false
  }
}
async function reconcile(id: number) {
  if (busy.value || !confirm(zh.value ? '核对链上交易并更新本地记录？本次不会广播交易，解除预留后，后续自动归集可重新计划。' : 'Reconcile sweep state without broadcasting?')) return
  busy.value = true
  try {
    const { data } = await proof.run(() => usdtAPI.reconcile(id))
    app.showSuccess(t('usdt.gate.' + data.action, data.action) + ' · ' + t('usdt.status.' + data.status, data.status))
    await load()
  } catch (err) {
    if (!(err instanceof StepUpCancelledError)) app.showError(t('usdt.admin.error'))
  } finally {
    busy.value = false
  }
}
async function save() {
  if (busy.value || !form.value || !report.value || invalid.value) return
  const p = form.value
  if (p.enabled && p.sweep_auto && !approved.value) return
  busy.value = true
  error.value = ''
  try {
    const payload = p.enabled ? { ...p, chains: [...p.chains] } : { ...report.value.policy, enabled: false, sweep_auto: false }
    await proof.run(() => usdtAPI.save(payload))
    app.showSuccess(t('usdt.admin.saved'))
    await load()
  } catch (err) {
    if (!(err instanceof StepUpCancelledError)) error.value = t('usdt.admin.error')
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>
