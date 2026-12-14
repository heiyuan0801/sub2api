<template>
  <div class="space-y-3">
    <label class="block">
      <span class="input-label flex items-center justify-between">
        {{ t('admin.groups.videoPricing.museUnitPrice') }}
        <span class="font-mono text-xs text-gray-500 dark:text-gray-400">muse-video</span>
      </span>
      <input
        v-model.number="price"
        type="number"
        inputmode="decimal"
        step="0.000001"
        min="0"
        class="input"
        :placeholder="t('admin.groups.videoPricing.notConfigured')"
      />
    </label>
    <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.groups.videoPricing.museUnsetHint') }}</p>
    <dl class="grid grid-cols-2 gap-3 rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-800">
      <div v-for="example in examples" :key="example.label">
        <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t(example.label) }}</dt>
        <dd class="mt-1 font-medium tabular-nums">{{ preview(example.seconds) }}</dd>
      </div>
    </dl>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoModelPricesForm } from './groupsVideoModelPricing'

const props = defineProps<{ multiplier: number }>()
const prices = defineModel<VideoModelPricesForm>({ required: true })
const { t } = useI18n()
const examples = [
  { label: 'admin.groups.videoPricing.museEffectivePrice', seconds: 1 },
  { label: 'admin.groups.videoPricing.museExample', seconds: 5 }
]
const price = computed({
  get: () => prices.value['muse-video']?.default ?? '',
  set: (value: string | number) => {
    prices.value = {
      ...prices.value,
      'muse-video': { ...prices.value['muse-video'], default: value }
    }
  }
})

function preview(seconds: number) {
  const amount = Number(price.value) * props.multiplier * seconds
  if (price.value === '' || !Number.isFinite(amount) || amount < 0) {
    return t('admin.groups.videoPricing.notConfigured')
  }
  return '$' + Number(amount.toFixed(10))
}
</script>
