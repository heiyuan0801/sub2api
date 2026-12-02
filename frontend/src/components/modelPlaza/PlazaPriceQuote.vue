<template>
  <span class="plaza-price-quote">
    <span v-if="showComparison" class="quote-original">
      {{ t('publicSite.market.originalPrice') }}
      <span :class="{ 'quote-discounted-original': discounted }">{{ original }}</span>
    </span>
    <span class="quote-current">
      <span v-if="showComparison" class="quote-label">{{ t(discounted ? 'publicSite.market.discountedPrice' : 'publicSite.market.appliedPrice') }}</span>
      <strong class="quote-value">{{ current }}</strong>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatCatalogPrice } from './catalogPricing'

const props = withDefaults(defineProps<{
  basePrice: number | null
  price: number | null
  scale?: number
}>(), { scale: 1 })
const { t } = useI18n()
const original = computed(() => formatCatalogPrice(props.basePrice, props.scale))
const current = computed(() => formatCatalogPrice(props.price, props.scale))
const showComparison = computed(() => props.basePrice != null && props.price != null && original.value !== current.value)
const discounted = computed(() => props.basePrice != null && props.price != null && props.price < props.basePrice)
</script>

<style scoped>
.plaza-price-quote { display: inline-block; max-width: 100%; vertical-align: baseline; }
.quote-original, .quote-label {
  color: var(--detail-muted, var(--muted));
  font-family: var(--font-sans, inherit);
  font-size: 11px;
  font-weight: 500;
  letter-spacing: normal;
  line-height: 1.4;
}
.quote-original { display: block; margin-bottom: 3px; }
.quote-discounted-original { text-decoration: line-through; }
.quote-current { display: inline-flex; flex-wrap: wrap; align-items: baseline; gap: 0 5px; }
.quote-value { font-weight: inherit; }
</style>
