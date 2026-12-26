<template>
  <fieldset class="mt-4 min-w-0 border-t border-border pt-3">
    <legend class="sr-only">{{ t('usdt.network') }}</legend>
    <p class="mb-2 text-sm font-medium">{{ t('usdt.network') }}</p>
    <div class="flex flex-wrap gap-2">
      <label v-for="chain in choices" :key="chain"
        class="flex cursor-pointer items-center gap-2 rounded-xl border px-3 py-2 text-sm transition-colors"
        :class="chain === selected ? 'border-emerald-600 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'border-border hover:bg-muted'">
        <input v-model="selected" type="radio" name="local-usdt-network" :value="chain" class="accent-emerald-600" />
        {{ networks[chain] }}
      </label>
    </div>
    <p class="mt-2 text-xs leading-5 text-muted-foreground">{{ t('usdt.local.before') }}</p>
  </fieldset>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { networks } from '@/api/usdt'
defineProps<{ choices: string[] }>()
const selected = defineModel<string>({ required: true })
const { t } = useI18n()
</script>
