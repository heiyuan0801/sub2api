<template>
  <section class="mx-auto w-full max-w-xl space-y-4 text-sm">
    <div v-if="loading" class="card p-8 text-center" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="!current" class="card space-y-4 p-6 text-center">
      <p role="alert">{{ t('usdt.unavailable') }}</p>
      <button type="button" class="btn btn-secondary" @click="load">{{ t('common.refresh') }}</button>
    </div>
    <template v-else-if="info">
      <div class="card space-y-5 p-5 sm:p-6">
        <div class="flex items-center justify-between gap-3">
          <div class="flex items-center gap-2">
            <img :src="coin" alt="" class="size-6" />
            <h2 class="font-semibold">{{ t('usdt.title') }}</h2>
          </div>
          <span class="text-right text-xs text-muted-foreground">{{ t('usdt.limit', { min: info.min_amount, max: info.max_amount }) }}</span>
        </div>
        <fieldset class="min-w-0">
          <legend class="mb-2 text-xs font-medium text-muted-foreground">{{ t('usdt.network') }}</legend>
          <div class="flex flex-wrap gap-2">
            <button v-for="item in info.chains" :key="item.chain" type="button" :aria-pressed="chain === item.chain"
              :disabled="busy" class="rounded-lg border px-3 py-2 text-xs font-medium transition-colors"
              :class="chain === item.chain ? 'border-emerald-500 bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300' : 'border-border hover:bg-muted'"
              @click="choose(item.chain)">{{ networks[item.chain] }}</button>
          </div>
        </fieldset>
        <div class="flex flex-col items-center gap-3 text-center">
          <div class="rounded-2xl border border-emerald-500 bg-emerald-50 p-3 dark:bg-emerald-950">
            <img v-if="qr" :src="qr" :alt="t('usdt.address')" width="224" height="224" class="block max-w-full rounded-lg" />
            <div v-else class="flex size-52 items-center justify-center bg-white text-gray-600">{{ qrFailed ? t('usdt.copy') : t('common.loading') }}</div>
          </div>
          <p class="text-xs text-muted-foreground">{{ t('usdt.scan') }}</p>
          <div class="flex w-full items-center gap-2 rounded-xl border border-border px-3 py-2">
            <code class="min-w-0 flex-1 select-all break-all text-left text-xs leading-5" dir="ltr">{{ current.address }}</code>
            <button type="button" class="shrink-0 rounded-md p-2 hover:bg-muted" :aria-label="t('usdt.copy')" :title="t('usdt.copy')" @click="copyToClipboard(current.address)">
              <Copy :size="16" />
            </button>
          </div>
        </div>
        <div class="space-y-1.5 text-xs leading-5">
          <p class="font-medium text-amber-700 dark:text-amber-400">{{ t('usdt.rule', { chain: networks[chain] }) }}</p>
          <p class="text-muted-foreground">{{ t('usdt.rate') }}</p>
        </div>
      </div>
      <div class="card space-y-4 p-5">
        <div class="flex items-center justify-center gap-2 text-xs text-muted-foreground" aria-live="polite">
          <span class="size-2 rounded-full" :class="historyError ? 'bg-amber-500' : 'bg-emerald-500'"></span>
          {{ historyError ? t('usdt.refreshFailed') : received || t('usdt.waiting') }}
        </div>
        <form class="space-y-2 border-t border-border pt-4" @submit.prevent="verify">
          <label for="usdt-tx" class="font-medium">{{ t('usdt.check') }}</label>
          <div class="flex flex-col gap-2 sm:flex-row">
            <input id="usdt-tx" v-model.trim="hash" :placeholder="t('usdt.hash')" :disabled="busy" class="input min-w-0 flex-1 font-mono text-xs" maxlength="128" autocomplete="off" spellcheck="false" required @input="result = ''" />
            <button class="btn btn-primary shrink-0" type="submit" :disabled="busy || !hash">{{ busy ? t('usdt.verifying') : t('usdt.verify') }}</button>
          </div>
          <p v-if="result" role="status" class="text-xs" :class="success ? 'text-emerald-600' : 'text-muted-foreground'">{{ result }}</p>
        </form>
      </div>
      <div class="card px-5">
        <div class="flex items-center justify-between py-4">
          <h3 class="font-semibold">{{ t('usdt.history') }}</h3>
          <button type="button" class="p-1 text-muted-foreground" :disabled="refreshing" :aria-label="t('common.refresh')" @click="refresh">
            <RefreshCw :size="15" :class="{ 'animate-spin': refreshing }" />
          </button>
        </div>
        <p v-if="!history.length" class="pb-5 text-center text-xs text-muted-foreground">{{ historyError ? t('usdt.refreshFailed') : t('usdt.empty') }}</p>
        <div v-for="(row, index) in history" :key="row.chain + row.tx_hash + index" class="flex items-start justify-between gap-2 border-t border-border py-3 text-xs">
          <div class="min-w-0 space-y-1">
            <p class="font-medium">{{ networks[row.chain] }} · {{ row.amount }} USDT</p>
            <button type="button" class="block max-w-full truncate font-mono text-muted-foreground hover:underline" :title="row.tx_hash" @click="copyToClipboard(row.tx_hash)">{{ row.tx_hash }}</button>
            <p class="text-muted-foreground">{{ new Date(row.created_at).toLocaleString() }}</p>
          </div>
          <div class="shrink-0 space-y-1 text-right tabular-nums">
            <span :class="row.status === 'credited' ? 'text-emerald-600' : 'text-amber-600'">{{ statusLabel(row.status) }}</span>
            <p v-if="row.status === 'credited' && row.credited_known !== false">+${{ row.credited.toFixed(2) }}</p>
            <p v-else-if="row.status === 'pending'">{{ row.confirmations }} / {{ row.required_confirmations }}</p>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, RefreshCw } from '@/components/icons/siteGlyphs'
import QRCode from 'qrcode'
import { networks, usdtAPI, type AddressInfo, type Deposit } from '@/api/usdt'
import { useClipboard } from '@/composables/useClipboard'
import coin from '@/assets/icons/bepusdt.svg'

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const emit = defineEmits<{ credited: [] }>()
const loading = ref(true)
const busy = ref(false)
const refreshing = ref(false)
const historyError = ref(false)
const info = ref<AddressInfo>()
const chain = ref('')
const current = computed(() => info.value?.chains.find(item => item.chain === chain.value))
const qr = ref('')
const qrFailed = ref(false)
const hash = ref('')
const result = ref('')
const success = ref(false)
const received = ref('')
const history = ref<Deposit[]>([])
let closed = false
let timer: ReturnType<typeof setInterval> | undefined
let baseline: Set<string> | undefined

function statusLabel(status: string) {
  return t('usdt.status.' + status, status)
}
function choose(value: string) {
  if (value === chain.value) return
  received.value = ''
  chain.value = value
  result.value = ''
  hash.value = ''
}
watch(current, async (value, _, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  qr.value = ''
  qrFailed.value = false
  if (!value) return
  try {
    const image = await QRCode.toDataURL(value.address, { width: 448, margin: 4, errorCorrectionLevel: 'M' })
    if (active) qr.value = image
  } catch {
    if (active) qrFailed.value = true
  }
}, { flush: 'sync' })

async function load() {
  loading.value = true
  info.value = undefined
  choose('')
  try {
    const { data } = await usdtAPI.addresses()
    if (closed) return
    const chains = data.chains.filter(item => item.address && Object.prototype.hasOwnProperty.call(networks, item.chain) && item.tokens.includes('USDT'))
    if (!data.enabled || !chains.length) return
    info.value = { ...data, chains }
    choose(chains[0].chain)
    void refresh()
  } catch {
    info.value = undefined
  } finally {
    loading.value = false
  }
}

async function refresh(suppressEmit: boolean | Event = false) {
  if (closed || !current.value || refreshing.value || document.hidden) return
  refreshing.value = true
  try {
    const { data } = await usdtAPI.history()
    if (closed) return
    const shown = info.value
    if (!data.enabled || !data.chains.includes(chain.value) || data.min_amount !== shown?.min_amount || data.max_amount !== shown.max_amount) {
      info.value = undefined
      return
    }
    // Never offer a removed network while other chains remain active.
    shown.chains = shown.chains.filter(item => data.chains.includes(item.chain))
    history.value = data.deposits ?? []
    const credited = history.value.filter(row => row.status === 'credited')
    const key = (row: Deposit) => [row.chain, row.tx_hash, row.credited_at, row.credited].join('|')
    const previous = baseline
    const updates = previous ? credited.filter(row => !previous.has(key(row))) : []
    baseline = new Set(credited.map(key))
    if (updates.length) {
      if (suppressEmit !== true) emit('credited')
      const latest = updates.find(row => row.chain === chain.value)
      if (latest) {
        received.value = statusLabel('credited') + (latest.credited_known === false ? '' : ' +$' + latest.credited.toFixed(2))
      }
      const normalize = (id: string) => chain.value === 'solana' ? id : id.toLowerCase()
      if (hash.value && updates.some(row => row.chain === chain.value && normalize(row.tx_hash) === normalize(hash.value))) {
        success.value = true
        result.value = statusLabel('credited')
      }
    }
    historyError.value = false
  } catch (error) {
    historyError.value = true
    if ((error as { status?: number }).status === 403) info.value = undefined
  } finally {
    refreshing.value = false
  }
}
async function verify() {
  if (busy.value || !current.value || !hash.value) return
  busy.value = true
  result.value = ''
  success.value = false
  try {
    const { data } = await usdtAPI.verify(chain.value, hash.value)
    if (closed || !current.value) return
    success.value = ['credited', 'already_credited'].includes(data.status)
    result.value = statusLabel(data.status)
    if (data.status === 'pending' && data.required_confirmations) result.value += ' · ' + (data.confirmations ?? 0) + '/' + data.required_confirmations
    const alreadyCredited = success.value
    if (alreadyCredited) emit('credited')
    await refresh(alreadyCredited)
  } catch (error) {
    const code = (error as { status?: number }).status
    if (code === 403) info.value = undefined
    result.value = t(code === 400 ? 'usdt.invalid' : code === 429 ? 'usdt.throttled' : 'usdt.failed')
  } finally {
    busy.value = false
  }
}
onMounted(() => {
  void load()
  timer = setInterval(refresh, 15000)
  document.addEventListener('visibilitychange', refresh)
})
onUnmounted(() => {
  closed = true
  clearInterval(timer)
  document.removeEventListener('visibilitychange', refresh)
})
</script>
