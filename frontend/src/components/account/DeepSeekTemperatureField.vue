<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const enabled = defineModel<boolean>({ default: false })
const { t } = useI18n()
</script>

<template>
  <label class="flex cursor-pointer items-start gap-2">
    <input
      v-model="enabled"
      data-testid="deepseek-temperature-compat"
      type="checkbox"
      class="mt-1 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600"
    />
    <span>
      <span class="input-label">{{ t('admin.accounts.deepSeekTemperatureCompat') }}</span>
      <span class="input-hint block">{{ t('admin.accounts.deepSeekTemperatureCompatHint') }}</span>
    </span>
  </label>
</template>
