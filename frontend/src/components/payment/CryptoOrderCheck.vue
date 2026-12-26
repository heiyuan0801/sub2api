<template>
  <div class="text-center">
    <button
      type="button"
      class="text-sm font-medium text-primary underline underline-offset-4"
      @click="open = true"
    >
      {{ t('payment.qr.checkTx') }}
    </button>
    <BaseDialog :show="open" :title="t('payment.qr.checkTx')" width="narrow" @close="close">
      <form class="space-y-4" @submit.prevent="check">
        <p class="break-all text-sm">{{ t('payment.orders.orderNo') }} · {{ trade }}</p>
        <label class="block text-sm"
          >TxID
          <input
            v-model.trim="tx"
            class="input mt-2 w-full font-mono"
            required
            maxlength="128"
            autocomplete="off"
            spellcheck="false"
            :disabled="busy"
            @input="state = ''"
          />
        </label>
        <p class="text-sm text-muted-foreground" role="status">
          {{ t('payment.qr.' + (state || 'txHelp')) }}
        </p>
        <button type="submit" class="btn btn-primary w-full" :disabled="busy || !tx">
          {{ t(busy ? 'common.processing' : 'payment.qr.checkTx') }}
        </button>
      </form>
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { paymentAPI } from '@/api/payment'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{ trade: string }>()
const emit = defineEmits<{ checked: [] }>()
const { t } = useI18n()
const auth = useAuthStore()
const open = ref(false)
const busy = ref(false)
const tx = ref('')
const state = ref('')
let request = 0
function close() {
  request++
  open.value = busy.value = false
  state.value = tx.value = ''
}
watch(() => props.trade, close)

async function check() {
  if (busy.value) return
  if (!/^(?:(?:0[xX])?[a-fA-F0-9]{64}|[1-9A-HJ-NP-Za-km-z]{86,88})$/.test(tx.value)) {
    state.value = 'invalidTx'
    return
  }
  const id = ++request
  busy.value = true
  try {
    const { data } = await paymentAPI.checkCrypto(props.trade, tx.value)
    if (id !== request) return
    state.value = data.state === 'expired' ? 'txExpired' : data.state
    if (data.state === 'credited' || data.state === 'matched') {
      void auth.refreshUser().catch(() => {})
      emit('checked')
    }
  } catch {
    if (id === request) state.value = 'checkFailed'
  } finally {
    if (id === request) busy.value = false
  }
}
</script>
