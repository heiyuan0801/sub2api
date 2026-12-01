<template>
  <div class="w-28" data-testid="usage-cache-rate">
    <APopover
      v-if="breakdown"
      v-model:popup-visible="open"
      trigger="click"
      position="bl"
      content-class="!p-0 !border-0 !bg-transparent !shadow-none"
    >
      <button
        type="button"
        class="w-full rounded-md px-1 py-1 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        :aria-label="t('usage.cacheDetails.open', { rate: breakdown.percent.toFixed(1) })"
      >
        <span class="flex items-center justify-between gap-2">
          <strong class="text-sm tabular-nums" :class="breakdown.read > 0 ? 'text-primary' : 'text-muted-foreground'">{{ breakdown.percent.toFixed(1) }}%</strong>
          <Icon name="infoCircle" size="sm" class="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
        </span>
        <span class="mt-1.5 flex h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <span class="bg-primary" :style="{ width: `${breakdown.read / breakdown.total * 100}%` }" />
          <span class="bg-amber-400" :style="{ width: `${breakdown.write / breakdown.total * 100}%` }" />
          <span class="bg-slate-400 dark:bg-slate-500" :style="{ width: `${breakdown.input / breakdown.total * 100}%` }" />
        </span>
      </button>

      <template #content>
        <div
          class="w-80 max-w-[calc(100vw-2rem)] rounded-xl border border-border bg-popover p-4 text-popover-foreground shadow-xl"
          :aria-label="t('usage.cacheDetails.title')"
        >
          <div class="flex items-center justify-between gap-3">
            <h4 class="text-sm font-semibold">{{ t('usage.cacheDetails.title') }}</h4>
            <button
              type="button"
              :aria-label="t('common.close')"
              class="rounded px-2 py-1 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              @click="open = false"
            >
              ×
            </button>
          </div>
          <dl class="mt-3 space-y-2.5 text-xs">
            <div class="flex justify-between gap-4"><dt class="text-primary">{{ t('usage.cacheDetails.read') }}</dt><dd class="tabular-nums">{{ number(breakdown.read) }}</dd></div>
            <div class="flex justify-between gap-4"><dt class="text-amber-600 dark:text-amber-400">{{ t('usage.cacheDetails.write') }}</dt><dd class="tabular-nums">{{ number(breakdown.write) }}</dd></div>
            <div class="flex justify-between gap-4"><dt class="text-muted-foreground">{{ t('usage.cacheDetails.uncached') }}</dt><dd class="tabular-nums">{{ number(breakdown.input) }}</dd></div>
            <div class="flex justify-between gap-4 border-t border-border pt-2"><dt>{{ t('usage.cacheDetails.totalInput') }}</dt><dd class="tabular-nums">{{ number(breakdown.total) }}</dd></div>
          </dl>
          <p class="mt-3 border-t border-border pt-3 text-xs leading-relaxed text-muted-foreground">{{ t('usage.cacheDetails.formula') }}</p>
        </div>
      </template>
    </APopover>
    <span v-else class="px-1 text-muted-foreground" :title="t('usage.cacheDetails.unavailable')">—</span>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import APopover from '@arco-design/web-vue/es/popover'
import '@arco-design/web-vue/es/popover/style/css.js'
import Icon from '@/components/icons/Icon.vue'
import { usageCacheBreakdown, type UsageCacheRateRow } from '@/utils/usageCacheRate'

const props = defineProps<{ row: UsageCacheRateRow }>()
const { t, locale } = useI18n()
const open = ref(false)
const breakdown = computed(() => usageCacheBreakdown(props.row))
const number = (value: number) => new Intl.NumberFormat(locale.value).format(value)
watch(() => props.row, () => { open.value = false })
</script>
