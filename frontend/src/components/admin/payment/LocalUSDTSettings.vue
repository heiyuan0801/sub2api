<template>
  <section class="card min-w-0 space-y-4 p-5 text-sm">
    <div class="flex items-start justify-between gap-3">
      <div>
        <h3 class="flex items-center gap-2 font-semibold">
          <img :src="coin" alt="" class="size-5" />
          {{ t('usdt.local.title') }}
        </h3>
        <p class="mt-1.5 text-xs leading-5 text-muted-foreground">{{ t('usdt.local.intro') }}</p>
      </div>
      <button type="button" :aria-label="t('common.refresh')" class="rounded-lg p-2 hover:bg-muted" :disabled="busy" @click="load">
        <RefreshCw :size="16" :class="{ 'animate-spin': busy }" />
      </button>
    </div>
    <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
    <p v-if="ready === false" class="rounded-xl bg-amber-500/10 p-3 text-xs text-amber-700 dark:text-amber-300">{{ t('usdt.local.key') }}</p>
    <div v-if="rows.length" class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
      <button v-for="row in rows" :key="row.chain" type="button" :disabled="busy" :aria-pressed="draft?.chain === row.chain"
        class="min-w-0 rounded-xl border p-3 text-left transition-colors"
        :class="draft?.chain === row.chain ? 'border-emerald-500 bg-emerald-500/5' : 'border-border hover:bg-muted/40'"
        @click="edit(row)">
        <span class="flex flex-wrap items-center justify-between gap-1">
          <span class="font-medium">{{ networks[row.chain] }}</span>
          <span class="inline-flex items-center gap-1.5 text-xs"
            :class="!row.enabled ? 'text-muted-foreground' : row.healthy ? 'text-emerald-600' : 'text-red-600'">
            <span class="size-1.5 rounded-full bg-current" />
            {{ t(!row.enabled ? 'usdt.status.disabled' : row.healthy ? 'usdt.status.healthy' : 'usdt.status.error') }}
          </span>
        </span>
        <span v-if="row.revision" class="mt-1 block truncate font-mono text-xs text-muted-foreground">{{ row.address }}</span>
        <span v-if="row.watching" class="mt-1 block text-xs text-amber-700 dark:text-amber-400">{{ t('usdt.local.watching', { count: row.watching }) }}</span>
      </button>
    </div>
    <fieldset v-if="draft && current" :disabled="busy || !ready" class="min-w-0 space-y-3 rounded-xl border border-border p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <strong>{{ networks[current.chain] }}</strong>
        <label class="inline-flex items-center gap-2">
          <input v-model="draft.enabled" type="checkbox" class="rounded accent-emerald-600" />
          {{ t('usdt.local.enable') }}
        </label>
      </div>
      <div class="space-y-1 break-all text-xs leading-5 text-muted-foreground">
        <p>{{ t('usdt.local.contract') }} <code>{{ current.contract }}</code></p>
        <p>{{ current.chain === 'tron' ? t('usdt.local.solid') : t('usdt.admin.confirm', { count: current.confirmations }) }}</p>
        <p v-if="current.checked_at">{{ t('usdt.admin.block') }} {{ current.last_height }} · {{ new Date(current.checked_at).toLocaleString() }}</p>
      </div>
      <label class="block">{{ t('usdt.local.receive') }}
        <input v-model.trim="draft.address" class="input mt-1 w-full font-mono text-sm" autocomplete="off" spellcheck="false"
          :readonly="current.watching > 0" :placeholder="current.chain === 'tron' ? 'T…' : '0x…'" />
      </label>
      <label class="block">{{ current.chain === 'tron' ? 'TronGrid HTTPS' : 'HTTPS JSON-RPC' }}
        <input v-model.trim="draft.endpoint" class="input mt-1 w-full" type="password" autocomplete="new-password"
          spellcheck="false" :placeholder="current.revision ? t('usdt.local.keep') : current.chain === 'tron' ? 'https://api.trongrid.io' : 'https://…'" />
      </label>
      <label v-if="current.chain === 'tron'" class="block">TRON-PRO-API-KEY
        <input v-model.trim="draft.api_key" class="input mt-1 w-full" type="password" autocomplete="new-password" :placeholder="t('usdt.local.tronKey')" />
      </label>
      <p class="text-xs leading-5 text-muted-foreground">{{ t('usdt.local.hint') }}</p>
      <label v-if="needsApproval" class="flex items-start gap-2 text-xs leading-5 text-amber-800 dark:text-amber-300">
        <input v-model="approved" type="checkbox" class="mt-0.5 rounded" />
        {{ t('usdt.local.approve') }}
      </label>
      <div class="flex justify-end">
        <button type="button" class="btn btn-primary" :disabled="!canSave" @click="save">
          {{ busy ? t('common.processing') : t('usdt.local.save') }}
        </button>
      </div>
    </fieldset>
    <TotpStepUpDialog :controller="proof" funds />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RefreshCw } from '@/components/icons/siteGlyphs'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { networks, usdtAPI, type LocalUSDTConfig, type LocalUSDTNetwork } from '@/api/usdt'
import { useStepUp, StepUpCancelledError } from '@/composables/useStepUp'
import { extractI18nErrorMessage } from '@/utils/apiError'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import coin from '@/assets/icons/bepusdt.svg'

const { t } = useI18n()
const proof = useStepUp()
const app = useAppStore()
const rows = ref<LocalUSDTNetwork[]>([])
const draft = ref<LocalUSDTConfig>()
const ready = ref<boolean>()
const busy = ref(false)
const approved = ref(false)
const error = ref('')
const current = computed(() => rows.value.find(row => row.chain === draft.value?.chain))
const needsApproval = computed(() => draft.value?.enabled || draft.value?.endpoint || draft.value?.address !== current.value?.address)
const canSave = computed(() => {
  const row = draft.value
  return !!row?.address && (!!row.endpoint || (!!row.revision && !row.api_key)) && (!needsApproval.value || approved.value)
})
watch(draft, () => { approved.value = false }, { deep: true })

function edit(row: LocalUSDTNetwork) {
  const { chain, address, revision, enabled } = row
  draft.value = { chain, address, revision, enabled, endpoint: '', api_key: '' }
  error.value = ''
}
async function load() {
  busy.value = true
  error.value = ''
  try {
    const { data } = await usdtAPI.localReport()
    rows.value = data.networks || []
    ready.value = data.ready
    const target = current.value || rows.value.find(row => row.enabled) || rows.value[0]
    if (target) edit(target)
  } catch {
    error.value = t('usdt.admin.error')
  } finally {
    busy.value = false
  }
}
async function save() {
  if (!draft.value || busy.value || !ready.value || !canSave.value) return
  const payload = { ...draft.value }
  busy.value = true
  error.value = ''
  try {
    await proof.run(() => usdtAPI.saveLocal(payload))
    draft.value.endpoint = ''
    draft.value.api_key = ''
    app.showSuccess(t('usdt.admin.saved'))
    await load()
  } catch (err) {
    if (!(err instanceof StepUpCancelledError)) error.value = extractI18nErrorMessage(err, t, 'usdt.local.errors', t('usdt.admin.error'))
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>
