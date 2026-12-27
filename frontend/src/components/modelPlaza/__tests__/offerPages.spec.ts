import { describe, expect, it } from 'vitest'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { offerPages, offerRates } from '../offerPages'

function model(name: string, input = 1, output = 2, mode = 'token') {
  return {
    name, platform: 'deepseek',
    pricing: { billing_mode: mode, input_price: input, output_price: output, per_request_price: input },
    official_pricing: { input_price: input, output_price: output },
  } as PlazaModel
}

function group(id: number, models: PlazaModel[], rate = 1) {
  return { id, name: `DeepSeek ${id}`, rate_multiplier: rate, models } as ModelPlazaGroup
}

describe('WeiLai model offers', () => {
  it('keeps complete small groups on the same page and repeats the heading for a large group', () => {
    const groups = [group(1, [model('a'), model('b')]), group(2, [model('a'), model('b')]),
      group(3, [model('a'), model('b'), model('c'), model('d')])]
    const pages = offerPages(groups, 'default', [], 3)
    expect(pages.map(page => page.map(g => [g.id, g.models.length]))).toEqual([[[1, 2]], [[2, 2]], [[3, 3]], [[3, 1]]])
    expect(groups[2].models.map(m => m.name)).toEqual(['a', 'b', 'c', 'd'])
  })

  it('retains the original group for each matching model when sorting by paid price', () => {
    const groups = [group(1, [model('flash', 1, 10), model('pro', 8, 2)], 0.5), group(2, [model('flash', 1, 10)])]
    const list = (sort: string) => offerPages(groups, sort).flatMap(page =>
      page.flatMap(g => g.models.map(m => [g.id, m.name])))
    expect(list('price-input-asc')).toEqual([[1, 'flash'], [2, 'flash'], [1, 'pro']])
    expect(list('price-output-asc')).toEqual([[1, 'pro'], [1, 'flash'], [2, 'flash']])
    expect(list('savings-desc')).toEqual([[1, 'flash'], [1, 'pro'], [2, 'flash']])
    expect(list('name')).toEqual([[1, 'flash'], [2, 'flash'], [1, 'pro']])
  })

  it('includes user, image and per-second video rates and sorts by their effective prices', () => {
    const mixed = {
      ...group(1, [model('text'), model('image', 1, 1, 'image'), model('video', 1, 1, 'video')]),
      user_rate_multiplier: 0.25, image_rate_independent: true, image_rate_multiplier: 0.5,
      video_rate_independent: true, video_rate_multiplier: 0,
    }
    expect(offerRates(mixed)).toEqual([0.25, 0.5, 0])
    expect(offerPages([mixed], 'price-input-asc')[0][0].models.map(m => m.name)).toEqual(['video', 'text', 'image'])
  })

  it('uses platform and model name for latest listings, including same names across groups', () => {
    const latest = [{ platform: 'deepseek', name: 'flash', first_listed_at: '2026-04-01T01:00:00Z' }]
    const groups = [group(1, [model('alpha'), model('flash')]), group(2, [model('flash')])]
    expect(offerPages(groups, 'latest', latest)[0].map(g => g.id)).toEqual([1, 2, 1])
  })
})
