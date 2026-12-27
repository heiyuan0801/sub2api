<template>
  <div class="w-full min-w-0 space-y-3">
    <div class="rounded-xl bg-emerald-500/5 p-4 text-center">
      <p class="text-xs text-muted-foreground">{{ t('usdt.local.exact') }}</p>
      <button type="button" class="mt-1 inline-flex max-w-full items-center gap-2 rounded-md font-mono text-xl font-semibold text-emerald-700 dark:text-emerald-300 sm:text-2xl"
        :title="t('usdt.local.copyAmount')" @click="copyToClipboard(invoice.amount)">
        <span class="break-all">{{ invoice.amount }} USDT</span><Copy :size="17" class="shrink-0" />
      </button>
    </div>
    <div class="flex items-center gap-3 rounded-xl border border-border px-3 py-2">
      <code class="min-w-0 flex-1 select-all break-all text-sm leading-5">{{ invoice.address }}</code>
      <button type="button" :aria-label="t('usdt.copy')" :title="t('usdt.copy')" class="rounded-lg p-2 hover:bg-muted" @click="copyToClipboard(invoice.address)">
        <Copy :size="16" />
      </button>
    </div>
    <p class="rounded-xl bg-amber-500/10 px-4 py-3 text-xs leading-5 text-amber-800 dark:text-amber-300">
      {{ t('usdt.local.instruction', { network: networks[invoice.chain] }) }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { Copy } from '@/components/icons/siteGlyphs'
import { useI18n } from 'vue-i18n'
import { networks } from '@/api/usdt'
import { useClipboard } from '@/composables/useClipboard'
import type { LocalUSDTInvoice } from '@/types/payment'

defineProps<{ invoice: LocalUSDTInvoice }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
</script>
