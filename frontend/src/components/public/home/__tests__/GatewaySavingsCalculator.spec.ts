import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import GatewaySavingsCalculator from '../GatewaySavingsCalculator.vue'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
import { GROWTH_LOCALES } from '@/features/overseas/growthCopy'
import { gatewaySavingsCopy } from '../gatewaySavingsCopy'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
    locale: { value: 'en' },
  }),
}))

const RouterLinkStub = {
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
}

interface MakeGroupOptions {
  id: number
  name?: string
  description?: string
  platform: string
  rate: number
  userRate?: number
  models?: Array<{
    name: string
    platform?: string
    inputPrice?: number
    outputPrice?: number
  }>
}

function makeGroup(opts: MakeGroupOptions): ModelPlazaGroup {
  return {
    id: opts.id,
    name: opts.name ?? `Group ${opts.id}`,
    description: opts.description ?? '',
    platform: opts.platform,
    subscription_type: 'standard',
    rate_multiplier: opts.rate,
    ...(opts.userRate !== undefined ? { user_rate_multiplier: opts.userRate } : {}),
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: true,
    models: (opts.models ?? []).map((m) => ({
      name: m.name,
      platform: m.platform ?? opts.platform,
      pricing: {
        billing_mode: 'token',
        input_price: m.inputPrice ?? 3e-6,
        output_price: m.outputPrice ?? 15e-6,
        cache_read_price: 0.3e-6,
        cache_write_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [],
      },
      official_pricing: null,
    })),
  }
}

describe('GatewaySavingsCalculator', () => {
  it('hides when only exclusive, non-token, subscription or invalid groups are returned', async () => {
    const group = makeGroup({ id: 1, name: 'Staff', rate: 0.2, platform: 'openai', models: [{ name: 'private' }] })
    const wrapper = mount(GatewaySavingsCalculator, {
      props: { groups: [], isAuthenticated: true },
      global: { stubs: { RouterLink: RouterLinkStub } },
    })
    expect(wrapper.find('section').exists()).toBe(false)
    const hidden = [
      { ...group, is_exclusive: true },
      { ...group, id: 2, subscription_type: 'subscription' },
      { ...group, id: 3, rate_multiplier: Number.NaN },
      { ...group, id: 4, models: [{ ...group.models[0], pricing: { ...group.models[0].pricing!, billing_mode: 'image' as const } }] },
    ]
    await wrapper.setProps({ groups: hidden })
    expect(wrapper.find('section').exists()).toBe(false)
    await wrapper.setProps({ groups: [...hidden, makeGroup({ id: 5, platform: 'openai', rate: 0.25 })] })
    expect(wrapper.findAll('option')).toHaveLength(1)
    expect(wrapper.text()).not.toContain('Staff')
    expect(wrapper.text()).not.toContain('private')
    await wrapper.setProps({ groups: [] })
    expect(wrapper.find('section').exists()).toBe(false)
  })

  it('keeps the chosen group on refresh and resets when it disappears', async () => {
    const first = makeGroup({ id: 1, rate: 0.1, platform: 'openai' })
    const second = makeGroup({ id: 2, rate: 0.3, platform: 'anthropic' })
    const wrapper = mount(GatewaySavingsCalculator, {
      props: { groups: [first, second], startPath: '/login' },
      global: { stubs: { RouterLink: RouterLinkStub } },
    })
    expect(wrapper.get('[data-testid="calculator-cta-primary"]').text()).toBe('home.login')
    await wrapper.get('[data-testid="calculator-group-select"]').setValue('2')
    await wrapper.setProps({ groups: [first, { ...second, rate_multiplier: 0.5 }] })
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$100')
    await wrapper.setProps({ groups: [first] })
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$20')
  })

  it('shows precise channel prices and ignores personal rates in anonymous sessions', async () => {
    const group = makeGroup({ id: 3, rate: 0.005, userRate: 0.1, platform: 'openai', models: [{ name: 'tiny', inputPrice: 1e-7 }] })
    group.models[0].official_pricing = { input_price: 99e-6, output_price: 33e-6, cache_read_price: null, cache_write_price: null }
    const wrapper = mount(GatewaySavingsCalculator, {
      props: { groups: [group] },
      global: { stubs: { RouterLink: RouterLinkStub } },
    })
    expect(wrapper.get('[data-testid="calculator-price-summary"]').text()).toContain('$0.10 / $15.00 → $0.0005 / $0.075')
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('0.005x')
    expect(wrapper.get('[data-testid="calculator-save-badge"]').text()).toBe('Save 99.5%')
    const spend = wrapper.get('[data-testid="calculator-spend-number"]')
    await spend.setValue('50000')
    await spend.trigger('blur')
    expect(wrapper.get('[data-testid="calculator-base-cost"]').text()).toContain('$2,000')
    await spend.setValue('0')
    await spend.trigger('blur')
    expect(wrapper.get('[data-testid="calculator-base-cost"]').text()).toContain('$20')
  })

  it('is Group-First with real server groups, auto-selects lowest <1x group, and scopes model pricing to selected group', async () => {
    const groups = [
      makeGroup({
        id: 1,
        name: 'OpenAI',
        platform: 'openai',
        rate: 0.8,
        models: [{ name: 'gpt-5', inputPrice: 1.25e-6, outputPrice: 10e-6 }],
      }),
      makeGroup({
        id: 2,
        name: 'Claude Direct',
        platform: 'anthropic',
        rate: 0.5,
        models: [
          { name: 'claude-sonnet-4-6', inputPrice: 3e-6, outputPrice: 15e-6 },
          { name: 'claude-opus-4-6', inputPrice: 15e-6, outputPrice: 75e-6 },
        ],
      }),
      makeGroup({
        id: 3,
        name: 'Standard Route',
        platform: 'gemini',
        rate: 1.0,
        models: [{ name: 'gemini-2.5-pro', inputPrice: 1.25e-6, outputPrice: 10e-6 }],
      }),
    ]

    const wrapper = mount(GatewaySavingsCalculator, {
      props: {
        groups,
        startPath: '/dashboard',
        isAuthenticated: true,
      },
      global: {
        stubs: { RouterLink: RouterLinkStub },
      },
    })

    // Group selector lists every active real group with clean platform + effective rate labels
    const groupSelect = wrapper.get('[data-testid="calculator-group-select"]')
    const groupOptionTexts = groupSelect.findAll('option').map((o) => o.text())
    expect(groupOptionTexts).toEqual([
      'Claude Direct (Anthropic · 0.5x)',
      'OpenAI (0.8x)',
      'Standard Route (Gemini · 1x)',
    ])

    // Lowest discounted group (Claude Direct, 0.5x) auto-selected by default
    expect((groupSelect.element as HTMLSelectElement).value).toBe('2')
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('0.5x')
    expect(wrapper.get('[data-testid="calculator-save-badge"]').text()).toBe('Save 50%')
    expect(wrapper.get('[data-testid="calculator-monthly-savings"]').text()).toContain('$100')
    expect(wrapper.get('[data-testid="calculator-annual-savings"]').text()).toContain('$1,200')
    expect(wrapper.get('[data-testid="calculator-source-note"]').text()).toBe(
      'Synced with live server group multipliers.'
    )

    // Model selector is scoped to Claude Direct's models only
    const modelSelect = wrapper.get('[data-testid="calculator-model-select"]')
    const modelOptionTexts = modelSelect.findAll('option').map((o) => o.text())
    expect(modelOptionTexts).toEqual(['claude-opus-4-6', 'claude-sonnet-4-6'])

    // Switching model within selected group updates per-1M-token summary
    await modelSelect.setValue('anthropic:claude-sonnet-4-6')
    expect(wrapper.get('[data-testid="calculator-price-summary"]').text()).toContain(
      '$3.00 / $15.00 → $1.50 / $7.50'
    )
    expect(wrapper.get('[data-testid="calculator-cta-primary"]').attributes('href')).toBe('/dashboard')

    // Switching to OpenAI (0.8x) re-scopes models & recalculates
    await groupSelect.setValue('1')
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('0.8x')
    expect(wrapper.get('[data-testid="calculator-save-badge"]').text()).toBe('Save 20%')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$160')
    expect(wrapper.get('[data-testid="calculator-price-summary"]').text()).toContain(
      '$1.25 / $10.00 → $1.00 / $8.00'
    )
  })

  it('calculates directly from real group rate_multiplier when group has NO priced models yet and hides model dropdown', async () => {
    const groups = [
      makeGroup({
        id: 11,
        name: 'Claude Direct',
        description: 'Direct Anthropic routing pool',
        platform: 'anthropic',
        rate: 0.6,
        models: [],
      }),
      makeGroup({
        id: 12,
        name: 'OpenAI',
        platform: 'openai',
        rate: 0.75,
        models: [],
      }),
    ]

    const wrapper = mount(GatewaySavingsCalculator, {
      props: {
        groups,
        startPath: '/register',
        isAuthenticated: false,
      },
      global: {
        stubs: { RouterLink: RouterLinkStub },
      },
    })

    // Uses real groups (NOT fallback 0.65x / 0.7x presets), hides model dropdown cleanly
    expect(wrapper.find('[data-testid="calculator-group-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="calculator-model-select"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="calculator-price-summary"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="calculator-group-description"]').text()).toBe('Direct Anthropic routing pool')
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('0.6x')
    expect(wrapper.get('[data-testid="calculator-save-badge"]').text()).toBe('Save 40%')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$120')
    expect(wrapper.get('[data-testid="calculator-monthly-savings"]').text()).toContain('$80')
    expect(wrapper.get('[data-testid="calculator-source-note"]').text()).toBe(
      'Synced with live server group multipliers.'
    )
  })

  it('prefers user_rate_multiplier over base rate_multiplier when signed in', () => {
    const groups = [
      makeGroup({
        id: 21,
        name: 'VIP Claude',
        platform: 'anthropic',
        rate: 0.9,
        userRate: 0.4,
        models: [{ name: 'claude-sonnet-4-6', inputPrice: 3e-6, outputPrice: 15e-6 }],
      }),
    ]

    const wrapper = mount(GatewaySavingsCalculator, {
      props: {
        groups,
        isAuthenticated: true,
      },
      global: {
        stubs: { RouterLink: RouterLinkStub },
      },
    })

    expect(wrapper.get('[data-testid="calculator-group-select"] option').text()).toBe(
      'VIP Claude (Anthropic · 0.4x)'
    )
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('0.4x')
    expect(wrapper.get('[data-testid="calculator-save-badge"]').text()).toBe('Save 60%')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$80')
    expect(wrapper.get('[data-testid="calculator-price-summary"]').text()).toContain(
      '$3.00 / $15.00 → $1.20 / $6.00'
    )
  })

  it('handles 1x and >1x multipliers honestly without fake savings', async () => {
    const groups = [
      makeGroup({
        id: 31,
        name: 'Standard Pool',
        platform: 'openai',
        rate: 1.0,
        models: [],
      }),
      makeGroup({
        id: 32,
        name: 'Dedicated Enterprise',
        platform: 'anthropic',
        rate: 1.5,
        models: [],
      }),
    ]

    const wrapper = mount(GatewaySavingsCalculator, {
      props: {
        groups,
      },
      global: {
        stubs: { RouterLink: RouterLinkStub },
      },
    })

    // First available group (1x) selected when no <1x group exists
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('1x')
    expect(wrapper.find('[data-testid="calculator-save-badge"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="calculator-monthly-savings"]').text()).toContain('$0')
    expect(wrapper.get('[data-testid="calculator-base-cost"]').text()).toContain('$200')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$200')
    expect(wrapper.find('[data-testid="calculator-standard-note"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="calculator-premium-note"]').exists()).toBe(false)

    // Switch to 1.5x group -> exact real cost $300/mo, $0 savings, no Save badge, honest premium note
    await wrapper.get('[data-testid="calculator-group-select"]').setValue('32')
    expect(wrapper.get('[data-testid="calculator-rate-pill"]').text()).toContain('1.5x')
    expect(wrapper.find('[data-testid="calculator-save-badge"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="calculator-monthly-savings"]').text()).toContain('$0')
    expect(wrapper.get('[data-testid="calculator-annual-savings"]').text()).toContain('$0')
    expect(wrapper.get('[data-testid="calculator-base-cost"]').text()).toContain('$200')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$300')
    expect(wrapper.find('[data-testid="calculator-standard-note"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="calculator-premium-note"]').text()).toContain('1.5x')
  })

  it('has localized calculator copy for every supported locale', () => {
    for (const locale of GROWTH_LOCALES) {
      const copy = gatewaySavingsCopy(locale)
      expect(copy.title.length).toBeGreaterThan(5)
      expect(copy.subtitle.length).toBeGreaterThan(10)
      expect(copy.monthlySpendLabel.length).toBeGreaterThan(2)
      expect(copy.yourCostLabel.length).toBeGreaterThan(2)
      expect(copy.premiumRateNoteTemplate).toContain('{rate}')
    }
  })

  it('exposes keyboard-accessible spend preset buttons without aria-hidden-focus violation', async () => {
    const wrapper = mount(GatewaySavingsCalculator, {
      props: {
        groups: [makeGroup({ id: 1, rate: 0.65, platform: 'openai' })],
        startPath: '/register',
        isAuthenticated: false,
      },
      global: {
        stubs: { RouterLink: RouterLinkStub },
      },
    })

    const ticks = wrapper.get('.savings-ticks')
    expect(ticks.attributes('aria-hidden')).toBeUndefined()
    expect(ticks.attributes('role')).toBe('group')
    expect(ticks.attributes('aria-label')).toBe('Monthly spend presets')

    const buttons = ticks.findAll('button.savings-tick-btn')
    expect(buttons).toHaveLength(5)

    // Default spend is $200 (second preset)
    expect(buttons[0].attributes('aria-pressed')).toBe('false')
    expect(buttons[1].attributes('aria-pressed')).toBe('true')

    // Activating $1,000 updates aria-pressed and recalculated costs
    await buttons[3].trigger('click')
    expect(buttons[1].attributes('aria-pressed')).toBe('false')
    expect(buttons[3].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="calculator-base-cost"]').text()).toContain('$1,000')
    expect(wrapper.get('[data-testid="calculator-your-cost"]').text()).toContain('$650')
  })
})
