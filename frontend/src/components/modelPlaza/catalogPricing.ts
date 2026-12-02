import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO } from '@/constants/channel'
import type { UserPricingInterval } from '@/api/channels'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { formatScaled, resolveIntervalPrices } from '@/utils/pricing'

type GroupRate = Pick<ModelPlazaGroup, 'rate_multiplier' | 'user_rate_multiplier'> & {
  image_rate_independent?: boolean
  image_rate_multiplier?: number | null
  video_rate_independent?: boolean
  video_rate_multiplier?: number | null
}

export function groupRate(group: GroupRate) {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

export function groupsForPlazaModel(groups: ModelPlazaGroup[], model: PlazaModel | null): ModelPlazaGroup[] {
  if (!model) return []
  return groups.flatMap(group => {
    const models = group.models.filter(item => item.platform === model.platform && item.name === model.name)
    return models.length ? [{ ...group, models }] : []
  })
}

export function modelRate(model: PlazaModel, group: GroupRate) {
  if (model.pricing?.billing_mode === BILLING_MODE_IMAGE && group.image_rate_independent) return group.image_rate_multiplier ?? 1
  if (model.pricing?.billing_mode === BILLING_MODE_VIDEO && group.video_rate_independent) return Math.max(0, group.video_rate_multiplier ?? 1)
  return groupRate(group)
}

export function catalogPrices(model: PlazaModel, group: ModelPlazaGroup) {
  const pricing = model.pricing
  const mode = pricing?.billing_mode || BILLING_MODE_TOKEN
  const rate = modelRate(model, group)
  const price = (value: number | null) => value == null ? null : value * rate
  const firstTier = [...(pricing?.intervals ?? [])].sort((a, b) => a.min_tokens - b.min_tokens)[0]
  const token = firstTier && pricing ? resolveIntervalPrices(firstTier, pricing) : pricing
  const requestTier = pricing?.intervals?.find(tier => tier.per_request_price != null)
  const base = {
    input: token?.input_price ?? null,
    output: token?.output_price ?? null,
    cache: token?.cache_read_price ?? null,
    request: requestTier?.per_request_price ?? pricing?.per_request_price ?? null,
  }
  return {
    mode,
    base,
    input: price(base.input),
    output: price(base.output),
    cache: price(base.cache),
    request: price(base.request),
    requestTierLabel: requestTier ? pricingTierLabel(requestTier) : null,
  }
}

export function unitPriceSuffixKey(mode: string) {
  if (mode === BILLING_MODE_VIDEO) return 'availableChannels.pricing.unitPerSecond'
  return mode === BILLING_MODE_IMAGE ? 'modelPlaza.table.perUnitImage' : 'modelPlaza.table.perUnitRequest'
}

export function pricingTierLabel(tier: UserPricingInterval) {
  if (tier.tier_label) return tier.tier_label
  return tier.max_tokens == null ? `>${formatTokenCount(tier.min_tokens)}` : `≤${formatTokenCount(tier.max_tokens)}`
}

function formatTokenCount(tokens: number) {
  if (tokens >= 1_000_000) return `${Math.round(tokens / 10_000) / 100}M`
  if (tokens >= 1_000) return `${Math.round(tokens / 10) / 100}K`
  return String(tokens)
}

export function formatCatalogPrice(value: number | null, scale = 1) {
  return value == null ? '—' : formatScaled(value, scale, 2)
}
