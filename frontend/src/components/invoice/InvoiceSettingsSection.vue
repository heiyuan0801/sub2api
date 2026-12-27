<template>
  <section id="invoice-settings" class="card overflow-hidden" @keydown.enter="preventParentSave">
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4">
      <h2 class="text-lg font-semibold text-foreground">{{ t('invoice.settings') }}</h2>
      <RouterLink to="/admin/orders/invoices" class="text-sm font-medium text-primary-600 hover:underline">
        {{ t('invoice.adminTitle') }}
      </RouterLink>
    </div>
    <div class="space-y-5 px-5 py-4">
      <UAlert variant="subtle" v-if="error" color="error"><template #description>
        {{ error }}
        <ul v-if="scopeLockRows.length" class="mt-2 list-disc space-y-0.5 pl-4">
          <li v-for="[status, count] in scopeLockRows" :key="status">{{ t(`invoice.scopeLockedCounts.${status}`, { count }) }}</li>
        </ul>
      </template></UAlert>
      <p v-if="loading" class="text-sm text-muted-foreground" role="status">{{ t('common.loading') }}</p>
      <UButton color="neutral" variant="outline" v-else-if="!config" @click="load">{{ t('common.refresh') }}</UButton>
      <template v-if="config">
        <label class="flex items-center justify-between gap-3 text-sm font-medium">
          <span>
            {{ t('invoice.enabled') }}
            <span id="invoice-visibility-hint" class="mt-1 block text-xs font-normal text-muted-foreground">{{ t('invoice.customerVisibilityHint') }}</span>
          </span>
          <USwitch v-model="config.invoice_enabled" :disabled="pending" aria-describedby="invoice-visibility-hint" />
        </label>
        <UAlert variant="subtle" v-if="config.invoice_enabled && !providerConfigured" color="info"><template #description>{{ t('invoice.configurationRequiredHint') }}</template></UAlert>
        <div class="grid gap-4 sm:grid-cols-2">
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.providerUrl') }}</span>
            <UInput class="w-full" v-model="config.invoice_api_base_url" :placeholder="defaultBaseURL" :disabled="pending" />
          </label>
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.providerKey') }}</span>
            <UInput class="w-full" v-model="apiKey" type="password" autocomplete="new-password" :disabled="pending"
              :placeholder="t(config.invoice_has_api_key ? 'invoice.secretConfigured' : 'invoice.secretMissing')" />
          </label>
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.surcharge') }} (%)</span>
            <UInput class="w-full" v-model="config.invoice_fee_surcharge_percent" inputmode="decimal" :disabled="pending" />
          </label>
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.exchangeRate') }}</span>
            <UInput class="w-full" v-model="config.invoice_cny_to_balance_rate" inputmode="decimal" :disabled="pending" />
            <span class="block text-xs text-muted-foreground">{{ t('invoice.exchangeRateHint') }}</span>
          </label>
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.item') }}</span>
            <UInput class="w-full" v-model="config.invoice_default_item" :maxlength="120" :disabled="pending" />
            <span v-if="usesOpenV1" class="block text-xs text-muted-foreground">{{ t('invoice.productDefaultItemHint') }}</span>
          </label>
          <label class="space-y-1 text-sm">
            <span>{{ t('invoice.minAmount') }}</span>
            <UInput class="w-full" v-model="config.invoice_min_amount_cny" inputmode="decimal" :disabled="pending" />
          </label>
        </div>
        <p v-if="usesOpenV1" class="border-t border-border pt-4 text-sm text-muted-foreground">{{ t('invoice.openV1SyncHint') }}</p>
        <div v-else class="space-y-3 border-t border-border pt-4">
          <div class="grid gap-4 sm:grid-cols-2">
            <label class="space-y-1 text-sm">
              <span>{{ t('invoice.webhookUrl') }}</span>
              <UInput class="w-full" v-model="webhookUrl" :disabled="pending" />
            </label>
            <label class="space-y-1 text-sm">
              <span>{{ t('invoice.webhookSecret') }}</span>
              <UInput class="w-full" v-model="webhookSecret" type="password" autocomplete="new-password" :disabled="pending"
                :placeholder="t(config.invoice_has_webhook_secret ? 'invoice.secretConfigured' : 'invoice.secretMissing')" />
            </label>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <label class="flex items-center gap-2 text-sm">
              <USwitch v-model="webhookEnabled" :disabled="pending" />
              {{ t(webhookEnabled ? 'invoice.webhookEnabled' : 'invoice.webhookDisabled') }}
            </label>
          </div>
          <div class="flex flex-wrap gap-2">
            <UButton color="neutral" variant="outline" :disabled="pending || !config.invoice_has_api_key || !webhookUrl.trim()" @click="confirmWebhook = true">
              {{ t('invoice.webhookRegister') }}
            </UButton>
            <UButton color="neutral" variant="outline" :disabled="pending || !config.invoice_has_webhook_secret" @click="sendWebhookTest">
              {{ t('invoice.webhookTest') }}
            </UButton>
          </div>
        </div>
        <div class="flex flex-wrap gap-2 border-t border-border pt-4">
          <UButton color="primary" :loading="pending" :disabled="!canSave" @click="save">
            {{ t('invoice.saveSettings') }}
          </UButton>
          <UButton color="neutral" variant="outline" :disabled="pending || providerDraftChanged" @click="test">
            {{ t('invoice.testConnection') }}
          </UButton>
        </div>
        <p v-if="providerDraftChanged" class="text-xs text-muted-foreground">{{ t('invoice.saveBeforeTestingHint') }}</p>
        <InvoiceProviderDetails v-if="provider && !endpointChanged" :result="provider" />
      </template>
    </div>
    <BaseDialog v-if="!usesOpenV1" :show="confirmWebhook" :title="t('invoice.webhookRegister')" :close-label="t('common.close')"
      @close="confirmWebhook = false">
      <p class="text-sm">{{ t('invoice.webhookSaveHint') }}</p>
      <p class="mt-2 break-all text-sm text-muted-foreground">{{ webhookUrl }}</p>
      <template #footer>
        <UButton color="neutral" variant="outline" @click="confirmWebhook = false">{{ t('common.cancel') }}</UButton>
        <UButton color="primary" @click="registerWebhook">{{ t('common.confirm') }}</UButton>
      </template>
    </BaseDialog>
    <Teleport to="body">
      <TotpStepUpDialog class="!z-[3000]" :controller="stepUp" />
    </Teleport>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import InvoiceProviderDetails from './InvoiceProviderDetails.vue'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { adminInvoiceAPI } from '@/api/invoice'
import { useAppStore } from '@/stores'
import { extractApiErrorCode, extractApiErrorMetadata, extractI18nErrorMessage } from '@/utils/apiError'
import type { InvoiceConfig, InvoiceConfigUpdate, InvoiceProviderStatus } from '@/types/invoice'

const { t } = useI18n()
const appStore = useAppStore()
const stepUp = useStepUp()
const defaultBaseURL = 'https://bill.aitokengw.com/api/v1/open/v1'
const config = ref<InvoiceConfig | null>(null)
const savedBaseURL = ref('')
const provider = ref<InvoiceProviderStatus | null>(null)
const apiKey = ref('')
const webhookSecret = ref('')
const webhookUrl = ref('')
const webhookEnabled = ref(false)
const confirmWebhook = ref(false)
const loading = ref(false)
const pending = ref(false)
const failure = ref<unknown>(null)
const error = computed(() => failure.value ? extractI18nErrorMessage(failure.value, t, 'invoice.errors', t('common.error')) : '')
const scopeLockRows = computed(() => {
  if (extractApiErrorCode(failure.value) !== 'INVOICE_SCOPE_LOCKED') return []
  const metadata = extractApiErrorMetadata(failure.value)
  return (['pending_review', 'unsettled', 'issued'] as const).flatMap(status => {
    const count = Number(metadata?.[status])
    return Number.isSafeInteger(count) && count > 0 ? [[status, count] as const] : []
  })
})

function preventParentSave(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement) event.preventDefault()
}

function validDecimal(value: string, fractionDigits: number, min: number, max = Infinity) {
  return new RegExp(`^\\d+(?:\\.\\d{1,${fractionDigits}})?$`).test(value) &&
    Number(value) >= min && Number(value) <= max
}

const endpoint = computed(() => {
  try {
    const url = new URL(config.value?.invoice_api_base_url.trim() ?? '')
    if (url.protocol === 'https:' && !url.username && !url.password && !url.search && !url.hash) return url
  } catch { /* Invalid/incomplete input. */ }
  return undefined
})
const endpointChanged = computed(() => config.value?.invoice_api_base_url.trim() !== savedBaseURL.value)
const providerConfigured = computed(() => Boolean(endpoint.value &&
  (apiKey.value.trim() || (!endpointChanged.value && config.value?.invoice_has_api_key))))
const providerDraftChanged = computed(() => !config.value?.invoice_has_api_key || endpointChanged.value || Boolean(apiKey.value.trim()))
const usesOpenV1 = computed(() => endpointChanged.value || !config.value?.invoice_protocol
  ? endpoint.value?.pathname.replace(/\/+$/, '') === '/api/v1/open/v1'
  : config.value.invoice_protocol === 'open_v1')

const canSave = computed(() => {
  if (!config.value || pending.value) return false
  if (config.value.invoice_enabled && !providerConfigured.value) return false
  return validDecimal(config.value.invoice_fee_surcharge_percent, 2, 0, 100) &&
    validDecimal(config.value.invoice_cny_to_balance_rate, 8, 0) &&
    validDecimal(config.value.invoice_min_amount_cny, 2, 0.01) &&
    ((!config.value.invoice_enabled && !config.value.invoice_api_base_url.trim()) || Boolean(endpoint.value))
})

function setConfig(value: InvoiceConfig) {
  savedBaseURL.value = value.invoice_api_base_url
  config.value = { ...value }
  if (!value.invoice_api_base_url && !value.invoice_has_api_key) config.value.invoice_api_base_url = defaultBaseURL
  webhookUrl.value = value.invoice_webhook_url || `${window.location.origin}/api/v1/payment/webhook/invoice`
  webhookEnabled.value = Boolean(value.invoice_webhook_enabled)
}

async function load() {
  loading.value = true
  failure.value = null
  try {
    setConfig(await adminInvoiceAPI.config())
  } catch (cause) {
    failure.value = cause
  } finally {
    loading.value = false
  }
}

async function run(action: () => Promise<void>) {
  if (pending.value) return
  pending.value = true
  failure.value = null
  try {
    await action()
  } catch (cause) {
    if (!isStepUpCancelled(cause)) failure.value = cause
  } finally {
    pending.value = false
  }
}

async function save() {
  if (!canSave.value || !config.value) return
  const value = config.value
  const input: InvoiceConfigUpdate = {
    invoice_enabled: value.invoice_enabled,
    invoice_api_base_url: value.invoice_api_base_url.trim(),
    invoice_fee_surcharge_percent: value.invoice_fee_surcharge_percent,
    invoice_cny_to_balance_rate: value.invoice_cny_to_balance_rate,
    invoice_default_item: value.invoice_default_item.trim(),
    invoice_min_amount_cny: value.invoice_min_amount_cny,
  }
  if (apiKey.value.trim()) input.invoice_api_key = apiKey.value.trim()
  if (!usesOpenV1.value && webhookSecret.value.trim()) input.invoice_webhook_secret = webhookSecret.value.trim()
  await run(async () => {
    setConfig(await stepUp.run(() => adminInvoiceAPI.updateConfig(input)))
    apiKey.value = ''
    webhookSecret.value = ''
    provider.value = null
    appStore.showSuccess(t('common.success'))
  })
}

function test() {
  return run(async () => {
    provider.value = null
    provider.value = await adminInvoiceAPI.testConfig()
  })
}

function registerWebhook() {
  confirmWebhook.value = false
  return run(async () => {
    const url = webhookUrl.value.trim()
    const enabled = webhookEnabled.value
    setConfig(await stepUp.run(() => adminInvoiceAPI.registerWebhook(url, enabled)))
    webhookSecret.value = ''
    appStore.showSuccess(t('common.success'))
  })
}

function sendWebhookTest() {
  return run(async () => {
    await stepUp.run(adminInvoiceAPI.testWebhook)
    appStore.showSuccess(t('common.success'))
  })
}

onMounted(load)
onBeforeUnmount(stepUp.onCancel)
</script>
