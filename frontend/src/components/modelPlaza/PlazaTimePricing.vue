<template>
  <div v-if="periods.peak.length || periods.discounts.length" class="flex flex-wrap gap-1" data-testid="plaza-time-pricing">
    <span
      v-if="periods.peak.length"
      class="inline-flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs leading-4 text-muted"
      data-testid="plaza-peak-hours"
      :title="schedule.timezone"
    >
      <span class="whitespace-nowrap font-medium text-amber-700 dark:text-amber-300">
        {{ t(schedule.weekdays_only ? 'modelPlaza.table.peakWeekdays' : 'modelPlaza.table.peakDaily') }}
      </span>
      <span v-for="window in periods.peak" :key="window" class="whitespace-nowrap font-mono">{{ window }}</span>
    </span>
    <span
      v-for="discount in periods.discounts"
      :key="discount.multiplier"
      data-testid="plaza-time-chip"
      class="inline-flex flex-wrap items-center gap-x-1 rounded-md bg-emerald-50 px-1.5 py-0.5 text-xs font-medium leading-4 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300"
      :title="discountHint(discount)"
    >
      <span class="font-mono font-bold">{{ discount.rate }}x</span>
      <span v-if="schedule.weekdays_only">{{ t('modelPlaza.table.timePricingWeekdays') }}</span>
      <span class="font-mono">{{ discount.windows.join(' · ') }}</span>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaTimePricing as Schedule } from '@/api/modelPlaza'

const props = defineProps<{
  schedule: Schedule
  effectiveRate: number
  peakWindow?: string
  peakRateMultiplier?: number | null
}>()

const { t } = useI18n()

interface Discount {
  multiplier: number
  rate: number
  windows: string[]
}

function clock(value: string): string {
  return value.replace(/^(\d{2}:\d{2}):00$/, '$1')
}

// 以后台时段倍率区分高峰和优惠，不用用户折后倍率判断。时间沿用配置时区。
const periods = computed(() => {
  const peak: string[] = []
  const discounts = new Map<number, Discount>()
  for (const { start_time, end_time, multiplier } of props.schedule.periods) {
    const window = `${clock(start_time)}–${clock(end_time)}`
    if (multiplier > 1) {
      peak.push(window)
    } else if (multiplier < 1) {
      let discount = discounts.get(multiplier)
      if (!discount) {
        discount = { multiplier, rate: Number((props.effectiveRate * multiplier).toPrecision(10)), windows: [] }
        discounts.set(multiplier, discount)
      }
      discount.windows.push(window)
    }
  }
  return { peak, discounts: [...discounts.values()] }
})

function discountHint(discount: Discount): string {
  const key = props.schedule.weekdays_only
    ? 'modelPlaza.table.timePricingHintWeekdays'
    : 'modelPlaza.table.timePricingHint'
  let hint = t(key, {
    timezone: props.schedule.timezone,
    rate: discount.rate,
    base: props.effectiveRate,
    multiplier: discount.multiplier,
  })
  if (props.peakWindow) {
    hint += t('modelPlaza.table.timePricingHintPeak', {
      window: props.peakWindow,
      multiplier: props.peakRateMultiplier ?? 1,
    })
  }
  return hint
}
</script>
