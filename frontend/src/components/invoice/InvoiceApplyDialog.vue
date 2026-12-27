<template>
  <BaseDialog
    :show="show"
    :title="t('invoice.applyTitle')"
    :close-label="t('common.close')"
    width="wide"
    @close="close"
  >
    <div :aria-busy="loadingOptions" class="block w-full">
      <UIcon v-if="loadingOptions" name="i-kubai-loader-circle" class="mx-auto block size-5 animate-spin" role="status" />
      <UAlert variant="subtle" v-if="optionsError" color="error" class="mb-4"><template #description>
        {{ optionsError }}
        <UButton size="xs" color="neutral" variant="ghost" @click="loadOptions">{{ t('common.refresh') }}</UButton>
      </template></UAlert>
      <div v-if="options" class="space-y-5">
        <section class="space-y-3" :aria-labelledby="`${fieldId}-buyer`">
          <h4 :id="`${fieldId}-buyer`" class="text-sm font-semibold">{{ t('invoice.buyerInfo') }}</h4>
          <div class="grid gap-3 sm:grid-cols-2">
            <label class="min-w-0 space-y-1 text-sm">
              <span class="font-medium">{{ t('invoice.buyer') }}</span>
              <UInput class="w-full" :model-value="form.buyer_name" @update:model-value="form.buyer_name = sliceCharacters(String($event ?? ''), product ? 200 : 255)" :disabled="formDisabled" :aria-invalid="Boolean(buyerName && buyerError)"
                :placeholder="product && !product.company_name_required ? t('invoice.optional') : undefined"
                v-bind="{ 'aria-required': product?.company_name_required ?? true }" />
              <span v-if="product && (product.company_name_required || buyerError)" class="block text-xs text-muted-foreground">
                {{ t('invoice.buyerNameLength') }}
              </span>
            </label>
            <label class="min-w-0 space-y-1 text-sm">
              <span class="font-medium">{{ t('invoice.taxId') }}</span>
              <UInput class="w-full" v-model="form.buyer_tax_id" :maxlength="product ? 20 : 64" :disabled="formDisabled"
                :aria-invalid="Boolean(buyerTaxId && taxIdError)" v-bind="{ 'aria-required': taxIdRequired }"
                :placeholder="taxIdRequired ? t('invoice.taxIdRequired') : product ? t('invoice.optional') : undefined" />
              <span v-if="product" class="block text-xs text-muted-foreground">
                {{ t(taxIdRequired ? 'invoice.taxIdRequiredFormat' : 'invoice.taxIdFormat') }}
              </span>
            </label>
          </div>
        </section>

        <section class="space-y-3 border-t border-border pt-4" :aria-labelledby="`${fieldId}-invoice`">
          <h4 :id="`${fieldId}-invoice`" class="text-sm font-semibold">{{ t('invoice.invoiceInfo') }}</h4>
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="min-w-0 space-y-1 text-sm">
              <label :for="`${fieldId}-amount`" class="block font-medium">{{ t('invoice.amount') }}</label>
              <output :id="`${fieldId}-amount`" class="flex min-h-9 items-center rounded-md border border-border bg-muted/40 px-3 font-semibold tabular-nums">
                {{ invoiceAmount }}
              </output>
              <p class="text-xs text-muted-foreground">{{ t('invoice.amountFromOrders', { count: orderIds.length }) }}</p>
            </div>
            <div class="min-w-0 space-y-1 text-sm">
              <label :for="`${fieldId}-type`" class="block font-medium">{{ t('invoice.invoiceType') }}</label>
              <Select v-if="product" :id="`${fieldId}-type`" v-model="form.invoice_option_id"
                :options="productChoices" :disabled="formDisabled" :searchable="false">
                <template #option="{ option }">
                  <span class="block whitespace-normal break-words">{{ option.label }}</span>
                </template>
              </Select>
              <Select v-else :id="`${fieldId}-type`" v-model="form.category"
                :options="categories" :disabled="formDisabled" :searchable="false" />
            </div>
            <template v-if="!product">
              <div class="min-w-0 space-y-1 text-sm">
                <label :for="`${fieldId}-seller`" class="block font-medium">{{ t('invoice.seller') }}</label>
                <Select :id="`${fieldId}-seller`" v-model="form.seller"
                  :options="sellers" :disabled="formDisabled" :searchable="false" />
              </div>
              <div class="min-w-0 space-y-1 text-sm">
                <label :for="`${fieldId}-tax-rate`" class="block font-medium">{{ t('invoice.taxRate') }}</label>
                <Select :id="`${fieldId}-tax-rate`" v-model="form.tax_rate"
                  :options="taxRates" :disabled="formDisabled" :searchable="false" />
              </div>
            </template>
            <dl v-else class="grid grid-cols-2 gap-x-4 gap-y-2 rounded-lg bg-muted/40 px-3 py-2 text-xs sm:col-span-2 sm:flex sm:flex-wrap sm:gap-x-8">
              <div class="min-w-0">
                <dt class="text-muted-foreground">{{ t('invoice.productCategory') }}</dt>
                <dd class="mt-0.5 break-words font-medium">{{ product.category_name || categoryName(product.invoice_category) }}</dd>
              </div>
              <div>
                <dt class="text-muted-foreground">{{ t('invoice.taxRate') }}</dt>
                <dd class="mt-0.5 font-medium tabular-nums">{{ formatRate(product.tax_rate_bps / 100) }}</dd>
              </div>
              <div v-if="product.issuance_timing">
                <dt class="text-muted-foreground">{{ t('invoice.processingDays') }}</dt>
                <dd class="mt-0.5 font-medium">{{ t(`invoice.issuanceTimings.${product.issuance_timing}`, product.issuance_timing) }}</dd>
              </div>
            </dl>
            <div class="min-w-0 space-y-1 text-sm sm:col-span-2">
              <label :for="`${fieldId}-item`" class="block font-medium">{{ t('invoice.item') }}</label>
              <Select v-if="product && !form.custom_item" :id="`${fieldId}-item`" v-model="form.listed_item"
                :options="itemChoices" :disabled="formDisabled || !itemChoices.length" :searchable="false" />
              <UInput class="w-full" v-else :model-value="form.item_name" v-bind="{ id: `${fieldId}-item` }"
                :placeholder="product ? undefined : options.default_item" @update:model-value="form.item_name = sliceCharacters(String($event ?? ''), 255)" :disabled="formDisabled" />
              <UButton v-if="product?.allow_custom_invoice_item && itemChoices.length" size="xs" color="neutral" variant="ghost"
                :disabled="formDisabled" @click="form.custom_item = !form.custom_item">
                {{ t(form.custom_item ? 'invoice.selectListedItem' : 'invoice.enterCustomItem') }}
              </UButton>
              <p v-if="product && !itemChoices.length && !product.allow_custom_invoice_item" class="text-xs text-muted-foreground">
                {{ t('invoice.noProductItems') }}
              </p>
            </div>
          </div>
        </section>

        <section class="space-y-3 border-t border-border pt-4" :aria-labelledby="`${fieldId}-optional`">
          <h4 :id="`${fieldId}-optional`" class="text-sm font-semibold">{{ t('invoice.optionalDetails') }}</h4>
          <div class="grid gap-3 sm:grid-cols-2">
            <label class="min-w-0 space-y-1 text-sm">
              <span class="font-medium">{{ t('invoice.specification') }}</span>
              <UInput class="w-full" :model-value="form.specification" @update:model-value="form.specification = sliceCharacters(String($event ?? ''), product ? 200 : 255)" :disabled="formDisabled" />
            </label>
            <label class="min-w-0 space-y-1 text-sm">
              <span class="font-medium">{{ t('invoice.unit') }}</span>
              <UInput class="w-full" :model-value="form.unit" @update:model-value="form.unit = sliceCharacters(String($event ?? ''), product ? 32 : 64)" :disabled="formDisabled" />
            </label>
            <label class="min-w-0 space-y-1 text-sm sm:col-span-2">
              <span class="font-medium">{{ t('invoice.remark') }}</span>
              <UTextarea class="w-full" :model-value="form.remark" @update:model-value="form.remark = sliceCharacters(String($event ?? ''), product ? 300 : 500)" autoresize :rows="2" :maxrows="4" :disabled="formDisabled" />
            </label>
          </div>
        </section>

        <section class="space-y-3" :aria-labelledby="`${fieldId}-quote`">
          <h4 :id="`${fieldId}-quote`" class="text-sm font-semibold">{{ t('invoice.quoteSummary') }}</h4>
          <p v-if="quoteLoading" class="text-sm text-muted-foreground" role="status">{{ t('common.loading') }}</p>
          <UAlert variant="subtle" v-if="quoteError" color="error"><template #description>
            {{ quoteError }}
            <UButton size="xs" color="neutral" variant="ghost" @click="retryPreview">{{ t('common.refresh') }}</UButton>
          </template></UAlert>
          <UAlert variant="subtle" v-if="quoteValidationError" color="error"><template #description>
            {{ quoteValidationError }}
            <UButton size="xs" color="neutral" variant="ghost" @click="loadOptions">{{ t('common.refresh') }}</UButton>
          </template></UAlert>
          <dl v-if="quote" class="grid grid-cols-2 gap-3 rounded-lg border border-border bg-muted/30 p-3 text-xs sm:grid-cols-3">
            <div v-for="[label, value] in quoteRows" :key="label">
              <dt class="text-muted-foreground">{{ t(`invoice.${label}`) }}</dt>
              <dd class="break-all font-semibold tabular-nums">{{ value }}</dd>
            </div>
          </dl>
          <UAlert variant="subtle" v-if="quote && !quote.sufficient_balance" color="warning"><template #description>{{ t('invoice.insufficient') }}</template></UAlert>
        </section>

        <section class="space-y-2 rounded-lg border border-border bg-muted/30 p-3 sm:p-4" :aria-labelledby="`${fieldId}-notice`">
          <h4 :id="`${fieldId}-notice`" class="text-sm font-semibold">{{ t('invoice.agreement.title') }}</h4>
          <template v-if="agreementVersion">
            <div class="space-y-2 text-sm leading-relaxed text-muted-foreground">
              <p>{{ t('invoice.agreement.issuer') }}</p>
              <p>{{ t('invoice.agreement.review') }}</p>
              <p>{{ t('invoice.agreement.outcome') }}</p>
            </div>
            <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm font-medium">
              <input v-model="agreementAccepted" type="checkbox" class="size-4 shrink-0 rounded accent-primary" :disabled="formDisabled" />
              {{ t('invoice.agreement.accept') }}
            </label>
          </template>
          <UAlert variant="subtle" v-else color="warning"><template #description>{{ t('invoice.agreement.unavailable') }}</template></UAlert>
        </section>
      </div>
      <UAlert variant="subtle" v-if="submitError" color="error" class="mt-3"><template #description>{{ submitError }}</template></UAlert>
    </div>
    <template #footer>
      <UButton color="neutral" variant="outline" :disabled="submitting" @click="close">{{ t('common.cancel') }}</UButton>
      <UButton color="primary" :loading="submitting" :disabled="!canSubmit" @click="submit">
        {{ t(retryQuote ? 'invoice.retrySubmission' : 'invoice.submit') }}
      </UButton>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import { useInvoicePresentation } from './presentation'
import { invoiceAPI } from '@/api/invoice'
import type { InvoiceCreateInput, InvoiceOptions, InvoicePreview, InvoicePreviewInput } from '@/types/invoice'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'

const props = defineProps<{ show: boolean; orderIds: number[]; userId?: number; selectedAmountCny?: number }>()
const emit = defineEmits<{ close: []; submitted: []; disabled: [] }>()
const { t, locale } = useI18n()
const { cny, balance, category: categoryName, seller: sellerName, taxRate: taxRateName } = useInvoicePresentation()
const fieldId = `invoice-${useId()}`
const supportedAgreementVersion = 'invoice-notice-v1'

const form = reactive({
  category: '', seller: '', tax_rate: '', buyer_name: '', buyer_tax_id: '',
  invoice_option_id: '', listed_item: '', custom_item: false, item_name: '', specification: '', unit: '', remark: '',
})
const options = ref<InvoiceOptions | null>(null)
const agreementAccepted = ref(false)
const agreementVersion = computed(() => options.value?.agreement_version === supportedAgreementVersion ? supportedAgreementVersion : undefined)
const quote = ref<InvoicePreview | null>(null)
const loadingOptions = ref(false)
const quoteLoading = ref(false)
const submitting = ref(false)
const optionsError = ref('')
const quoteError = ref('')
const quoteErrorCode = ref('')
const submitError = ref('')
const ambiguousQuote = ref<{ payload: string; fingerprint: string }>()
const lifetime = new AbortController()
let optionsRequest = 0
let quoteRequest: AbortController | undefined
let quoteTimer: ReturnType<typeof setTimeout> | undefined
let retry: { payload: string; key: string; storageKey?: string } | undefined

const products = computed(() => options.value?.products ?? [])
const product = computed(() => products.value.find(value => value.invoice_option_id === form.invoice_option_id))
const percentFormatter = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 2 }))
const productChoices = computed(() => products.value.map(value => {
  const type = categoryName(value.invoice_category)
  const productLabel = value.label.trim()
  const label = !productLabel ? type : productLabel.includes(type) ? productLabel : `${type} · ${productLabel}`
  return { value: value.invoice_option_id, label: withTotalRate(label, value.user_fee_rate_bps / 100) }
}))
const itemChoices = computed(() => [...new Set(product.value?.allowed_invoice_items ?? [])].map(value => ({ value, label: value })))
const invoiceAmount = computed(() => {
  const amount = quote.value?.invoice_amount_cny ?? props.selectedAmountCny
  return amount == null ? '—' : cny(amount)
})
const buyerName = computed(() => form.buyer_name.trim())
const buyerTaxId = computed(() => form.buyer_tax_id.trim())
const itemName = computed(() => product.value && !form.custom_item ? form.listed_item : form.item_name.trim())
const formDisabled = computed(() => submitting.value || loadingOptions.value)
const buyerError = computed(() => {
  if (!product.value) return !buyerName.value
  if (!buyerName.value) return product.value.company_name_required
  const length = characterCount(buyerName.value)
  return length < 2 || length > 200
})
const taxIdRequired = computed(() => (product.value?.invoice_category ?? form.category) === 'special')
const taxIdError = computed(() => !buyerTaxId.value
  ? taxIdRequired.value
  : Boolean(product.value && !/^[A-Z0-9]{15,20}$/i.test(buyerTaxId.value)))
const validItem = computed(() => Boolean(itemName.value) && (form.custom_item
  ? product.value?.allow_custom_invoice_item && characterCount(itemName.value) <= 255
  : itemChoices.value.some(choice => choice.value === itemName.value)))

// The API groups tax rates by seller and category. Labels may be localized
// while all selectable values come from the provider.
const pairs = computed(() => Object.entries(options.value?.tax_rates ?? {}).flatMap(([name, rates]) => {
  const separator = name.lastIndexOf('_')
  if (separator < 1 || separator === name.length - 1 || !rates.length) return []
  return [{ seller: name.slice(0, separator), category: name.slice(separator + 1), rates }]
}))
const categories = computed(() => [...new Set(pairs.value.map(pair => pair.category))]
  .map(value => {
    const rates = new Set(pairs.value.filter(pair => pair.category === value)
      .flatMap(pair => pair.rates.map(rate => Number(options.value?.user_rates?.[rate]))))
    const [rate] = rates
    return { value, label: withTotalRate(categoryName(value), rates.size === 1 ? rate : NaN) }
  }))
const sellers = computed(() => [...new Set(pairs.value.filter(pair => pair.category === form.category).map(pair => pair.seller))]
  .map(value => ({ value, label: sellerName(value) })))
const taxRates = computed(() => (pairs.value.find(pair => pair.category === form.category && pair.seller === form.seller)?.rates ?? [])
  .map(value => ({ value, label: withTotalRate(taxRateName(value), Number(options.value?.user_rates?.[value])) })))

const quoteInput = computed<InvoicePreviewInput>(() => {
  const payment_order_ids = [...props.orderIds].sort((left, right) => left - right)
  if (product.value) return { payment_order_ids, invoice_option_id: product.value.invoice_option_id, item_name: itemName.value }
  return { payment_order_ids, category: form.category, seller: form.seller, tax_rate: form.tax_rate }
})
const submitInput = computed<Omit<InvoiceCreateInput, 'agreement_version'>>(() => ({
  ...quoteInput.value,
  buyer_name: buyerName.value,
  buyer_tax_id: product.value ? buyerTaxId.value.toUpperCase() : buyerTaxId.value,
  item_name: itemName.value,
  specification: form.specification.trim(),
  unit: form.unit.trim(),
  remark: form.remark.trim(),
}))
const submitPayload = computed(() => JSON.stringify(submitInput.value))
const retryQuote = computed(() => quoteErrorCode.value === 'INVOICE_ORDER_OCCUPIED' &&
  ambiguousQuote.value?.payload === submitPayload.value ? ambiguousQuote.value.fingerprint : '')
const quoteValidationError = computed(() => {
  const selection = product.value
  const value = quote.value
  if (!selection || !value) return ''
  const cent = receiptCents(value.receipt_amount_cent)
  if (cent == null || cent <= 0n || cent > BigInt(Number.MAX_SAFE_INTEGER) ||
      !value.quote_fingerprint || value.invoice_option_id !== selection.invoice_option_id) {
    return t('invoice.invalidProductQuote')
  }
  const minimum = receiptCents(selection.min_amount_cent)
  const maximum = receiptCents(selection.max_amount_cent)
  if ((minimum != null && cent < minimum) || (maximum != null && cent > maximum)) return t('invoice.productAmountRange')
  return ''
})
const canSubmit = computed(() => props.show && !formDisabled.value && !quoteLoading.value &&
  agreementAccepted.value && agreementVersion.value !== undefined &&
  !buyerError.value && !taxIdError.value && (Boolean(retryQuote.value) || (quote.value?.sufficient_balance && !quoteValidationError.value)))
const quoteRows = computed(() => {
  const value = quote.value
  if (!value) return []
  return [
    ['balanceFee', balance(value.fee_balance_amount)], ['feeCny', cny(value.fee_amount_cny)], ['userRate', formatRate(Number(value.user_fee_rate))],
    ['currentBalance', balance(value.user_balance)], ['unsettledBalance', balance(value.unsettled_balance)],
    ['availableBalance', balance(value.available_balance)], ['remainingBalance', balance(value.remaining_balance)],
  ]
})

function formatRate(percent: number) {
  return percentFormatter.value.format(percent / 100)
}

function withTotalRate(label: string, percent: number) {
  return Number.isFinite(percent) && percent >= 0
    ? t('invoice.optionWithTotalRate', { option: label, rate: formatRate(percent) })
    : label
}

function errorMessage(error: unknown, fallback = t('common.error')) {
  return extractI18nErrorMessage(error, t, 'invoice.errors', fallback)
}

function characterCount(value: string) { return Array.from(value).length }
function sliceCharacters(value: string, limit: number) { return Array.from(value).slice(0, limit).join('') }

function receiptCents(value?: string) {
  return value && /^\d{1,19}$/.test(value) ? BigInt(value) : undefined
}

function requiresNewOptions(code?: string) {
  return code === 'INVOICE_OPTIONS_CHANGED' || code === 'INVOICE_PRODUCT_INACTIVE' ||
    code === 'INVOICE_INVALID_PRODUCT' || code === 'INVOICE_INVALID_ITEM'
}

function retryPreview() {
  if (requiresNewOptions(quoteErrorCode.value)) void loadOptions()
  else refreshQuote()
}

watch(categories, values => {
  if (!values.some(option => option.value === form.category)) form.category = values[0]?.value ?? ''
}, { flush: 'sync' })
watch(sellers, values => {
  if (!values.some(option => option.value === form.seller)) form.seller = values[0]?.value ?? ''
}, { flush: 'sync' })
watch(taxRates, values => {
  if (!values.some(option => option.value === form.tax_rate)) form.tax_rate = values[0]?.value ?? ''
}, { flush: 'sync' })
watch(products, values => {
  if (values.length && !values.some(value => value.invoice_option_id === form.invoice_option_id)) {
    form.invoice_option_id = values[0].invoice_option_id
  }
}, { flush: 'sync' })
watch(product, (value, previous) => {
  if (!value) return
  const allowed = value.allowed_invoice_items ?? []
  if (previous?.invoice_option_id !== value.invoice_option_id) {
    form.item_name = !allowed.length && value.allow_custom_invoice_item ? options.value?.default_item ?? '' : ''
  }
  if (previous?.invoice_option_id !== value.invoice_option_id || !value.allow_custom_invoice_item || !allowed.length) {
    form.custom_item = !allowed.length && value.allow_custom_invoice_item
  }
  if (!allowed.includes(form.listed_item)) {
    const preferred = options.value?.default_item ?? ''
    form.listed_item = allowed.includes(preferred) ? preferred : allowed[0] ?? ''
  }
}, { flush: 'sync' })

async function loadOptions() {
  const request = ++optionsRequest
  loadingOptions.value = true
  optionsError.value = ''
  try {
    const result = await invoiceAPI.options(lifetime.signal)
    if (request !== optionsRequest) return
    if (result.enabled === false) {
      emit('disabled')
      return
    }
    const hasSelection = result.protocol === 'open_v1' || result.products?.length
      ? Boolean(result.products?.length)
      : Object.values(result.tax_rates ?? {}).some(rates => rates.length)
    if (result.enabled && hasSelection) options.value = result
    else {
      options.value = null
      optionsError.value = t('invoice.noOptions')
    }
  } catch (error) {
    if (request === optionsRequest) {
      options.value = null
      if (extractApiErrorCode(error) === 'INVOICE_DISABLED') emit('disabled')
      else optionsError.value = errorMessage(error, t('invoice.noOptions'))
    }
  } finally {
    if (request === optionsRequest) loadingOptions.value = false
  }
}

function refreshQuote() {
  quoteRequest?.abort()
  clearTimeout(quoteTimer)
  quote.value = null
  quoteError.value = ''
  quoteErrorCode.value = ''
  quoteLoading.value = false
  const input = quoteInput.value
  if (!props.show || loadingOptions.value || !options.value ||
      !input.payment_order_ids.length || input.payment_order_ids.length > 100) return
  if (input.invoice_option_id ? !validItem.value : !input.category || !input.seller || !input.tax_rate) return
  quoteLoading.value = true
  const request = new AbortController()
  quoteRequest = request
  quoteTimer = setTimeout(async () => {
    try {
      const result = await invoiceAPI.preview(input, request.signal)
      if (!request.signal.aborted) quote.value = result
    } catch (error) {
      if (!request.signal.aborted) {
        const code = extractApiErrorCode(error)
        if (code === 'INVOICE_DISABLED') emit('disabled')
        else {
          quoteErrorCode.value = code ?? ''
          quoteError.value = errorMessage(error)
        }
      }
    } finally {
      if (!request.signal.aborted) quoteLoading.value = false
    }
  }, 220)
}

watch([() => props.show, quoteInput, options, loadingOptions], refreshQuote, { flush: 'sync' })
watch(() => options.value?.agreement_version, () => { agreementAccepted.value = false }, { flush: 'sync' })
watch(() => props.show, show => {
  optionsRequest++
  agreementAccepted.value = false
  if (show) {
    submitError.value = ''
    void loadOptions()
  } else {
    options.value = null
  }
}, { immediate: true })

async function idempotencyKey(payload: string) {
  if (retry?.payload === payload) return retry
  let storageKey: string | undefined
  if (props.userId && window.crypto.subtle) {
    const hash = await window.crypto.subtle.digest('SHA-256', new TextEncoder().encode(payload))
    storageKey = `invoice-retry:${props.userId}:${[...new Uint8Array(hash)].map(byte => byte.toString(16).padStart(2, '0')).join('')}`
  }
  let key: string | null = null
  if (storageKey) {
    try { key = sessionStorage.getItem(storageKey) } catch { /* storage may be disabled */ }
  }
  key ??= Array.from(window.crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
  retry = { payload, key, storageKey }
  if (storageKey) {
    try { sessionStorage.setItem(storageKey, key) } catch { /* retry remains available in memory */ }
  }
  return retry
}

async function submit() {
  const version = agreementVersion.value
  if (!canSubmit.value || !version) return
  submitting.value = true
  submitError.value = ''
  const payload = submitPayload.value
  const fingerprint = retryQuote.value || quote.value?.quote_fingerprint
  const input: InvoiceCreateInput = { ...submitInput.value, agreement_version: version, quote_fingerprint: fingerprint }
  try {
    const { key, storageKey } = await idempotencyKey(payload)
    if (lifetime.signal.aborted) return
    await invoiceAPI.create(input, key, lifetime.signal)
    if (lifetime.signal.aborted) return
    // The same orders may become eligible after rejection. Clear the token
    // after the current application receipt has been confirmed.
    if (storageKey) {
      try { sessionStorage.removeItem(storageKey) } catch { /* storage may be disabled */ }
    }
    retry = undefined
    ambiguousQuote.value = undefined
    emit('submitted')
  } catch (error) {
    if (lifetime.signal.aborted) return
    const code = extractApiErrorCode(error)
    if (code === 'INVOICE_DISABLED') {
      emit('disabled')
      return
    }
    submitError.value = errorMessage(error)
    if (code === 'INVOICE_AGREEMENT_REQUIRED') {
      agreementAccepted.value = false
      void loadOptions()
      return
    }
    const status = (error as { status?: number } | null)?.status ?? 0
    if (fingerprint && retry?.payload === payload && (status === 0 || status >= 500)) {
      ambiguousQuote.value = { payload, fingerprint }
    } else {
      ambiguousQuote.value = undefined
    }
    if (requiresNewOptions(code)) void loadOptions()
    else refreshQuote()
  } finally {
    submitting.value = false
  }
}

function close() {
  if (!submitting.value) emit('close')
}

onBeforeUnmount(() => {
  lifetime.abort()
  optionsRequest++
  quoteRequest?.abort()
  clearTimeout(quoteTimer)
})
</script>
