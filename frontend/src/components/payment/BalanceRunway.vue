<template>
  <p
    v-if="minutes != null"
    class="mt-1 text-xs"
    :class="minutes <= 60 ? 'text-amber-600 dark:text-amber-400' : 'text-muted-foreground'"
  >
    {{ t('upstreamAssets.runway', { time: duration }) }}
  </p>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'

const { t } = useI18n()
const minutes = ref<number | null>(null)
const duration = computed(() => {
  const m = minutes.value ?? 0
  if (m < 60) return Math.ceil(m) + ' min'
  if (m < 1440) return (m / 60).toFixed(1) + ' h'
  return (m / 1440).toFixed(1) + ' d'
})
let timer: ReturnType<typeof setInterval>
async function load() {
  if (document.hidden) return
  try {
    const { data } = await apiClient.get<{ minutes: number | null }>('/user/balance-notify/runway')
    minutes.value = data.minutes
  } catch {
    minutes.value = null
  }
}
onMounted(() => {
  void load()
  timer = setInterval(load, 60000)
})
onUnmounted(() => clearInterval(timer))
</script>
