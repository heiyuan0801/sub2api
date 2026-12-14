import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import MuseVideoPriceField from '../MuseVideoPriceField.vue'
import { createVideoModelPricesForm, serializeVideoModelPrices, type VideoModelPricesForm } from '../groupsVideoModelPricing'
import { defaultAllowImageGenerationForPlatform, supportsImagePricingPlatform, supportsVideoPricingPlatform } from '../groupsImagePricing'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('Muse group pricing', () => {
  it('enables media controls and previews price per second and per 5s clip', async () => {
    expect(supportsVideoPricingPlatform('muse')).toBe(true)
    expect(supportsImagePricingPlatform('muse')).toBe(true)
    expect(defaultAllowImageGenerationForPlatform('muse')).toBe(true)
    const wrapper = mount(MuseVideoPriceField, {
      props: {
        modelValue: createVideoModelPricesForm({ 'muse-video': { default: 0.02 } }),
        multiplier: 0.5
      }
    })
    expect(wrapper.get('input').element.value).toBe('0.02')
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['$0.01', '$0.05'])
    await wrapper.setProps({ multiplier: 1 })
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['$0.02', '$0.1'])
    expect(wrapper.text()).not.toContain('480p')
  })

  it('distinguishes blank, free and paid without dropping unrelated model prices', async () => {
    const old = { 'some-model': { '720p': 0.25 } }
    const wrapper = mount(MuseVideoPriceField, {
      props: { modelValue: createVideoModelPricesForm(old), multiplier: 1 }
    })
    const input = wrapper.get('input')
    expect(input.element.value).toBe('')
    for (const value of ['0.025', '0', '']) {
      await input.setValue(value)
      const modelValue = wrapper.emitted<[VideoModelPricesForm]>('update:modelValue')!.at(-1)![0]
      await wrapper.setProps({ modelValue })
      expect(serializeVideoModelPrices(modelValue)).toEqual(value === '' ? old : {
        ...old, 'muse-video': { default: Number(value) }
      })
      if (value === '0') expect(wrapper.get('dd').text()).toBe('$0')
    }
  })
})
