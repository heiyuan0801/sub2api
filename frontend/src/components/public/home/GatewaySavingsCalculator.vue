<template>
  <section
    v-if="selectedGroup"
    id="savings-calculator"
    data-testid="gateway-savings-calculator"
    class="savings-band"
    aria-labelledby="savings-calculator-title"
  >
    <div class="savings-shell">
      <div class="savings-card">
        <div class="savings-grid">
          <!-- Left: Controls -->
          <div class="savings-controls">
            <span class="savings-eyebrow">{{ copy.eyebrow }}</span>
            <h2 id="savings-calculator-title" class="savings-title">{{ copy.title }}</h2>
            <p class="savings-subtitle">{{ copy.subtitle }}</p>

            <div class="savings-field">
              <div class="savings-field-header">
                <label :for="groupSelectId">{{ copy.groupLabel }}</label>
                <span class="savings-rate-pill" data-testid="calculator-rate-pill">
                  {{ rateBadgeText }}
                </span>
              </div>
              <select
                :id="groupSelectId"
                v-model="selectedGroupId"
                data-testid="calculator-group-select"
                class="savings-select"
              >
                <option
                  v-for="group in liveGroupOptions"
                  :key="group.id"
                  :value="group.id"
                >
                  {{ group.label }}
                </option>
              </select>
              <p
                v-if="selectedGroup.description"
                class="savings-group-desc"
                data-testid="calculator-group-description"
              >
                {{ selectedGroup.description }}
              </p>
            </div>

            <div v-if="selectedGroupModels.length > 0" class="savings-field">
              <div class="savings-field-header">
                <label :for="modelSelectId">{{ copy.modelLabel }}</label>
              </div>
              <select
                :id="modelSelectId"
                v-model="selectedModelId"
                data-testid="calculator-model-select"
                class="savings-select"
              >
                <option
                  v-for="option in selectedGroupModels"
                  :key="option.id"
                  :value="option.id"
                >
                  {{ option.label }}
                </option>
              </select>
              <p
                v-if="selectedModelOption"
                class="savings-model-prices"
                data-testid="calculator-price-summary"
              >
                {{ t('publicSite.market.input') }} / {{ t('publicSite.market.output') }}
                {{ selectedModelOption.priceSummary }} {{ t('publicSite.modelDetail.perMillionTokens') }}
              </p>
            </div>

            <div class="savings-field">
              <div class="savings-field-header">
                <label :for="spendInputId">{{ copy.monthlySpendLabel }}</label>
                <div class="savings-number-wrap">
                  <span aria-hidden="true">$</span>
                  <input
                    :id="spendInputId"
                    v-model.number="monthlySpend"
                    type="number"
                    :min="MIN_SPEND"
                    :max="MAX_SPEND"
                    step="1"
                    data-testid="calculator-spend-number"
                    class="savings-number-input"
                    @blur="clampSpend"
                  />
                  <span class="savings-unit">{{ copy.perMonth }}</span>
                </div>
              </div>

              <input
                v-model.number="monthlySpend"
                type="range"
                :min="MIN_SPEND"
                :max="MAX_SPEND"
                step="1"
                :aria-label="copy.monthlySpendLabel"
                data-testid="calculator-spend-slider"
                class="savings-slider"
              />

              <div
                class="savings-ticks"
                role="group"
                :aria-label="copy.spendPresetsLabel"
              >
                <button
                  v-for="tick in SPEND_PRESETS"
                  :key="tick"
                  type="button"
                  class="savings-tick-btn"
                  :class="{ 'is-active': clampedSpend === tick }"
                  :aria-pressed="clampedSpend === tick"
                  @click="monthlySpend = tick"
                >
                  ${{ tick.toLocaleString('en-US') }}
                </button>
              </div>
              <p class="savings-hint">{{ copy.spendHint }}</p>
            </div>

            <p class="savings-source-note" data-testid="calculator-source-note">
              <span class="savings-live-dot" aria-hidden="true" />
              <span>{{ copy.liveRatesNote }}</span>
            </p>
          </div>

          <!-- Right: Instant Savings Breakdown -->
          <div class="savings-results">
            <div class="savings-highlight" aria-live="polite">
              <div class="savings-highlight-top">
                <span class="savings-highlight-label">{{ copy.monthlySavingsLabel }}</span>
                <span
                  v-if="savingsPercent > 0"
                  data-testid="calculator-save-badge"
                  class="savings-percent-badge"
                >
                  {{ saveBadgeText }}
                </span>
              </div>
              <div
                class="savings-highlight-amount"
                :class="{ 'is-neutral': !isDiscounted }"
                data-testid="calculator-monthly-savings"
              >
                ${{ formatUsd(monthlySavings) }}<span>{{ copy.perMonth }}</span>
              </div>
              <div
                class="savings-annual"
                :class="{ 'is-neutral': !isDiscounted }"
                data-testid="calculator-annual-savings"
              >
                <span>{{ copy.annualSavingsLabel }}</span>
                <strong>${{ formatUsd(annualSavings) }}{{ copy.perYear }}</strong>
              </div>
            </div>

            <dl class="savings-compare">
              <div class="compare-item">
                <dt>{{ t('publicSite.market.originalPrice') }}</dt>
                <dd data-testid="calculator-base-cost" :class="{ 'is-struck': monthlySavings > 0 }">
                  ${{ formatUsd(clampedSpend) }}<span>{{ copy.perMonth }}</span>
                </dd>
              </div>
              <div class="compare-item" :class="{ 'compare-item-accent': isDiscounted }">
                <dt>{{ copy.yourCostLabel }}</dt>
                <dd data-testid="calculator-your-cost">
                  ${{ formatUsd(yourMonthlyCost) }}<span>{{ copy.perMonth }}</span>
                </dd>
              </div>
            </dl>

            <p v-if="isPremiumRate" class="savings-standard-note" data-testid="calculator-premium-note">
              {{ premiumRateNoteText }}
            </p>
            <p v-else-if="activeRate === 1" class="savings-standard-note" data-testid="calculator-standard-note">
              {{ t('publicSite.market.originalPrice') }} = {{ copy.yourCostLabel }}
            </p>

            <div class="savings-actions">
              <RouterLink
                :to="startPath"
                data-testid="calculator-cta-primary"
                class="savings-btn savings-btn-primary"
              >
                <span>{{ isAuthenticated ? copy.ctaDashboard : startPath === '/login' ? t('home.login') : copy.ctaRegister }}</span>
                <ArrowRight :size="15" aria-hidden="true" />
              </RouterLink>
              <RouterLink
                to="/playground"
                data-testid="calculator-cta-playground"
                class="savings-btn savings-btn-secondary"
              >
                <Sparkles :size="15" aria-hidden="true" />
                <span>{{ copy.ctaPlayground }}</span>
              </RouterLink>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Sparkles } from '@/components/icons/siteGlyphs'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { BILLING_MODE_TOKEN } from '@/constants/channel'
import { catalogPrices, formatCatalogPrice, groupRate } from '@/components/modelPlaza/catalogPricing'
import { formatTemplatePercent } from '@/features/overseas/playgroundCopy'
import { platformLabel } from '@/utils/platformColors'
import { gatewaySavingsCopy } from './gatewaySavingsCopy'

const MIN_SPEND = 20
const MAX_SPEND = 2000
const SPEND_PRESETS = [50, 200, 500, 1000, 2000]

const props = withDefaults(defineProps<{
  groups: ModelPlazaGroup[]
  startPath?: string
  isAuthenticated?: boolean
}>(), {
  startPath: '/register',
  isAuthenticated: false,
})

const { t, locale } = useI18n()
const copy = computed(() => gatewaySavingsCopy(locale.value))
const groupSelectId = useId()
const modelSelectId = useId()
const spendInputId = useId()
const monthlySpend = ref(200)

// Reuse the home catalog, which is cleared on access changes. Never advertise
// exclusive offers, subscriptions or image/video-only pools as token discounts.
const liveGroupOptions = computed(() => props.groups.flatMap(group => {
  if (group.is_exclusive !== false || group.subscription_type !== 'standard') return []
  if (group.models.length && !group.models.some(model => !model.pricing || model.pricing.billing_mode === BILLING_MODE_TOKEN)) return []
  const rate = props.isAuthenticated ? groupRate(group) : group.rate_multiplier
  if (!Number.isFinite(rate) || rate <= 0) return []
  const name = group.name.trim() || `#${group.id}`
  const provider = group.platform && platformLabel(group.platform)
  const prefix = provider && provider.toLowerCase() !== name.toLowerCase() ? `${provider} · ` : ''
  return [{
    id: String(group.id),
    label: `${name} (${prefix}${rate}x)`,
    description: group.description?.trim(),
    rate,
    group,
  }]
}).sort((a, b) => a.rate - b.rate || a.label.localeCompare(b.label) || a.group.id - b.group.id))

// Keep selections across the home page's automatic catalog refreshes.
const selectedGroupId = ref('')
watch(liveGroupOptions, options => {
  if (!options.some(option => option.id === selectedGroupId.value)) {
    selectedGroupId.value = options[0]?.id ?? ''
  }
}, { immediate: true })
const selectedGroup = computed(() => liveGroupOptions.value.find(option => option.id === selectedGroupId.value))

const selectedGroupModels = computed(() => {
  const selected = selectedGroup.value
  if (!selected) return []
  const group = { ...selected.group, user_rate_multiplier: selected.rate }
  const seen = new Set<string>()
  return group.models.flatMap(model => {
    const id = `${model.platform}:${model.name}`
    if (seen.has(id) || model.pricing?.billing_mode !== BILLING_MODE_TOKEN) return []
    const prices = catalogPrices(model, group)
    const amounts = [prices.base.input, prices.base.output, prices.input, prices.output]
    if (amounts.some(value => value == null || !Number.isFinite(value) || value < 0)) return []
    seen.add(id)
    const [baseIn, baseOut, input, output] = amounts.map(value => formatCatalogPrice(value, 1_000_000))
    return [{
      id,
      label: model.platform && model.platform !== group.platform
        ? `${model.name} (${platformLabel(model.platform)})` : model.name,
      priceSummary: `${baseIn} / ${baseOut} → ${input} / ${output}`,
    }]
  }).sort((a, b) => a.label.localeCompare(b.label))
})

const selectedModelId = ref('')
watch(selectedGroupModels, options => {
  if (!options.some(option => option.id === selectedModelId.value)) {
    selectedModelId.value = options[0]?.id ?? ''
  }
}, { immediate: true })
const selectedModelOption = computed(() => selectedGroupModels.value.find(option => option.id === selectedModelId.value))

const activeRate = computed(() => selectedGroup.value?.rate ?? 1)
const clampedSpend = computed(() => {
  const raw = Number(monthlySpend.value)
  if (!Number.isFinite(raw)) return MIN_SPEND
  return Math.min(MAX_SPEND, Math.max(MIN_SPEND, Math.round(raw)))
})

function clampSpend() {
  monthlySpend.value = clampedSpend.value
}

const yourMonthlyCost = computed(() => Math.round(clampedSpend.value * activeRate.value * 100) / 100)
const monthlySavings = computed(() => Math.max(0, Math.round((clampedSpend.value - yourMonthlyCost.value) * 100) / 100))
const annualSavings = computed(() => monthlySavings.value * 12)
const savingsPercent = computed(() => Math.floor((1 - activeRate.value) * 1000 + 1e-8) / 10)
const isDiscounted = computed(() => monthlySavings.value > 0)
const isPremiumRate = computed(() => activeRate.value > 1)

const saveBadgeText = computed(() => formatTemplatePercent(copy.value.saveBadgeTemplate, savingsPercent.value))
const rateBadgeText = computed(() => copy.value.rateBadgeTemplate.replace('{rate}', String(activeRate.value)))
const premiumRateNoteText = computed(() => copy.value.premiumRateNoteTemplate.replace('{rate}', String(activeRate.value)))

function formatUsd(value: number): string {
  return value.toLocaleString('en-US', { maximumFractionDigits: 2 })
}
</script>

<style scoped>
.savings-band {
  --savings-accent: var(--gateway-accent);
  --savings-tint: color-mix(in srgb, var(--savings-accent) 7%, var(--gateway-surface));
  --savings-success: #047857;
  scroll-margin-top: 90px;
  padding-block: clamp(40px, 6vw, 88px);
  border-block: 1px solid var(--gateway-line);
}
.dark .savings-band { --savings-success: #34d399; }
.savings-shell {
  width: min(calc(100% - 2 * var(--gateway-gutter)), var(--gateway-width));
  margin-inline: auto;
}
.savings-card {
  border-radius: 18px;
  border: 1px solid var(--gateway-line);
  background: var(--gateway-soft);
  padding: clamp(16px, 3.4vw, 44px);
}
.savings-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
  gap: clamp(28px, 4vw, 64px);
  color: var(--gateway-ink);
  font-size: 14px;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.savings-controls, .savings-results, .savings-highlight {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 18px;
}
.savings-eyebrow {
  color: var(--savings-accent);
  font-size: 13px;
  font-weight: 600;
  letter-spacing: .06em;
  text-transform: uppercase;
}
.savings-title {
  font-family: var(--gateway-display, inherit);
  font-size: clamp(28px, 3vw, 42px);
  font-weight: 700;
  line-height: 1.12;
  letter-spacing: -.04em;
  text-wrap: balance;
}
.savings-subtitle, .savings-group-desc, .savings-model-prices,
.savings-hint, .savings-source-note, .savings-standard-note {
  color: var(--gateway-muted);
  line-height: 1.6;
}
.savings-group-desc, .savings-model-prices, .savings-hint {
  margin-top: 6px;
  font-size: 13px;
}
.savings-field-header, .savings-highlight-top, .savings-annual, .compare-item,
.savings-ticks, .savings-actions, .savings-source-note, .savings-btn, .savings-number-wrap {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  justify-content: space-between;
}
.savings-field-header { margin-bottom: 8px; font-weight: 550; }
.savings-rate-pill, .savings-percent-badge {
  padding: 4px 10px;
  border-radius: 999px;
  color: var(--savings-accent);
  background: var(--savings-tint);
  font-size: 12px;
  font-weight: 600;
}
.savings-select, .savings-number-wrap, .savings-tick-btn, .savings-btn {
  border: 1px solid var(--gateway-line);
  border-radius: 9px;
  background: var(--gateway-surface);
  color: var(--gateway-ink);
}
.savings-select, .savings-number-wrap { padding: 9px 12px; }
.savings-select { width: 100%; text-overflow: ellipsis; }
.savings-number-wrap { gap: 4px; }
.savings-unit { color: var(--gateway-muted); font-size: 12px; }
.savings-number-input { width: 7ch; background: transparent; }
.savings-slider { width: 100%; cursor: pointer; accent-color: var(--savings-accent); }
.savings-ticks { margin-top: 8px; gap: 6px; }
.savings-tick-btn { flex: 1; padding: 7px 8px; font-size: 13px; white-space: nowrap; }
.savings-tick-btn:is(.is-active, :hover), .savings-btn-secondary:hover {
  border-color: var(--savings-accent);
  color: var(--savings-accent);
  background: var(--savings-tint);
}
.savings-source-note { justify-content: flex-start; font-size: 13px; }
.savings-live-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--savings-success); }
.savings-results {
  justify-content: center;
  border: 1px solid var(--gateway-line);
  background: var(--gateway-surface);
  border-radius: 14px;
  padding: clamp(16px, 2.5vw, 36px);
  gap: 26px;
}
.savings-highlight-label, .savings-annual strong, .compare-item dd { font-weight: 600; }
.savings-percent-badge {
  background: color-mix(in srgb, var(--savings-success) 9%, transparent);
  color: var(--savings-success);
}
.savings-highlight-amount {
  font-size: clamp(42px, 5vw, 70px);
  font-weight: 700;
  letter-spacing: -.05em;
  line-height: 1.1;
  color: var(--savings-success);
}
.savings-annual, .compare-item, .savings-highlight-amount span {
  color: var(--gateway-muted);
  letter-spacing: normal;
  font-size: 14px;
  font-weight: 400;
}
.savings-annual strong, .compare-item dd, .savings-highlight-amount.is-neutral { color: var(--gateway-ink); }
.savings-annual:not(.is-neutral) strong, .compare-item-accent dd { color: var(--savings-success); }
.savings-compare { display: grid; border-top: 1px solid var(--gateway-line); padding-top: 22px; gap: 14px; }
.compare-item dd { font-size: 18px; }
.compare-item dd.is-struck { color: var(--gateway-muted); text-decoration: line-through; }
.savings-actions { gap: 10px; }
.savings-btn { flex: 1 1 160px; justify-content: center; text-align: center; padding: 12px; font-weight: 600; }
.savings-btn-primary { color: var(--ui-text-inverted); background: var(--savings-accent); border-color: var(--savings-accent); }
.savings-btn-primary:hover { opacity: .9; }
@media (max-width: 900px) {
  .savings-grid { grid-template-columns: minmax(0, 1fr); }
  .savings-card { padding: 0; background: transparent; border: 0; }
  .savings-results { gap: 18px; background: var(--gateway-soft); }
}
@media (max-width: 520px) {
  .savings-select, .savings-number-input { font-size: 16px; }
  .savings-tick-btn { padding: 9px 4px; font-size: 12px; }
}
</style>
