import type { ModelPlazaGroup, PlazaLatestModel, PlazaModel } from '@/api/modelPlaza'
import { deepSeekToolSortOrder } from '@/utils/deepseekTools'
import { BILLING_MODE_TOKEN } from '@/constants/channel'
import { catalogPrices, computeSavingsPercent, groupRate, modelRate } from './catalogPricing'

export function offerRates(group: ModelPlazaGroup) {
  return group.models.length ? [...new Set(group.models.map(model => modelRate(model, group)))] : [groupRate(group)]
}

export function defaultModelOrder(models: PlazaModel[]) {
  return [...models].sort((a, b) => {
    const ta = (a.pricing?.billing_mode || BILLING_MODE_TOKEN) === BILLING_MODE_TOKEN
    const tb = (b.pricing?.billing_mode || BILLING_MODE_TOKEN) === BILLING_MODE_TOKEN
    if (ta !== tb) return ta ? -1 : 1
    if (!ta) {
      const order = deepSeekToolSortOrder(a.name) - deepSeekToolSortOrder(b.name)
      if (order) return order
    }
    const pa = a.official_pricing?.output_price ?? null
    const pb = b.official_pricing?.output_price ?? null
    if (pa != null && pb != null && pa !== pb) return pb - pa
    if (pa != null && pb == null) return -1
    if (pa == null && pb != null) return 1
    return b.name.localeCompare(a.name)
  })
}

const modelKey = (model: Pick<PlazaModel, 'platform' | 'name'>) => model.platform + ':' + model.name

/** Preserve each offer's group even when an explicit sort interleaves providers. */
export function offerPages(groups: ModelPlazaGroup[], sort: string, latest: PlazaLatestModel[] = [], pageSize = 24) {
  const pages: ModelPlazaGroup[][] = []
  let used = 0
  function append(group: ModelPlazaGroup, models: PlazaModel[]) {
    if (!pages.length || used + models.length > pageSize) {
      pages.push([])
      used = 0
    }
    const page = pages[pages.length - 1]
    const previous = page[page.length - 1]
    if (previous?.id === group.id) previous.models.push(...models)
    else page.push({ ...group, models })
    used += models.length
  }

  if (sort === 'default') {
    for (const group of groups) {
      const models = defaultModelOrder(group.models)
      if (!models.length) append(group, [])
      for (let i = 0; i < models.length; i += pageSize) append(group, models.slice(i, i + pageSize))
    }
    return pages
  }

  const rank = new Map(latest.map((m, i) => [modelKey(m), i]))
  function sortValue(model: PlazaModel, group: ModelPlazaGroup) {
    if (sort === 'latest') return rank.get(modelKey(model)) ?? Number.MAX_SAFE_INTEGER
    if (sort === 'name') return 0
    const price = catalogPrices(model, group)
    if (sort === 'savings-desc') {
      const saved = price.mode === BILLING_MODE_TOKEN
        ? computeSavingsPercent(model.official_pricing?.input_price ?? price.base.input, price.input)
          ?? computeSavingsPercent(model.official_pricing?.output_price ?? price.base.output, price.output)
        : computeSavingsPercent(price.base.request, price.request)
      return -(saved ?? -1)
    }
    const tokenPrice = sort === 'price-input-asc' ? price.input : price.output
    return (price.mode === BILLING_MODE_TOKEN ? tokenPrice : price.request) ?? Number.POSITIVE_INFINITY
  }

  const rows = groups.flatMap(group => group.models.map(model => ({ group, model, value: sortValue(model, group) })))
  rows.sort((a, b) => a.value - b.value || a.model.name.localeCompare(b.model.name))
  for (const { group, model } of rows) append(group, [model])
  return pages
}
