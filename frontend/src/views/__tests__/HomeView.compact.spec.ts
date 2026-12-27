import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { ref } from 'vue'
import { createPinia } from 'pinia'

import { getModelPlaza, type ModelPlazaGroup } from '@/api/modelPlaza'
import HomeView from '../HomeView.vue'

const { appStore, authStore, language } = vi.hoisted(() => ({
  language: { value: 'en' },
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/auth', () => ({ useAuthStore: () => authStore }))
vi.mock('vue-router', async (original) => ({ ...(await original<typeof import('vue-router')>()), useRoute: () => ({ name: 'Home', fullPath: '/home' }), useRouter: () => ({ push: vi.fn() }) }))
vi.mock('@/api/annual', () => ({ getAnnualStatus: vi.fn().mockResolvedValue({ enabled: false }) }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: vi.fn().mockResolvedValue({ groups: [] }) }))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key, n: String, locale: ref(language.value) }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      plugins: [createPinia()],
      stubs: {
        RouterLink: RouterLinkStub,
        AnnouncementBell: true,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"] main').findComponent(RouterLinkStub).props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    language.value = 'en'
    vi.mocked(getModelPlaza).mockClear()
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    } as unknown as MediaQueryList)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('#api-example').exists()).toBe(true)
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('shows the model plaza link in the default home header', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
    wrapper.unmount()
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('uses a single catalog request for savings and the localized, encoded model detail link', async () => {
    language.value = 'zh'
    const name = 'vendor/model +v2#fast?'
    vi.mocked(getModelPlaza).mockResolvedValueOnce({
      description: '',
      latest_models: [{ name, platform: 'openai', first_listed_at: '2026-12-12T20:00:00Z' }],
      groups: [{
        id: 4, name: 'Public', platform: 'openai', subscription_type: 'standard', rate_multiplier: 0.42,
        is_exclusive: false, models: [{ platform: 'openai', name, pricing: null, official_pricing: null }],
      } as ModelPlazaGroup],
    })
    const wrapper = mountHome({ model_plaza_enabled: true })
    await flushPromises()
    const link = wrapper.findAllComponents(RouterLinkStub).find(link => link.classes('featured-model-announcement'))
    expect(link?.props('to')).toBe('/models/vendor%2Fmodel%20%2Bv2%23fast%3F?lang=zh')
    const targets = wrapper.findAllComponents(RouterLinkStub).map(routerLink => routerLink.props('to'))
    expect(targets).toContain('/pricing/openai?lang=zh')
    expect(targets).not.toContain('/model-plaza?search=OpenAI&lang=zh')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="calculator-rate-pill"]').text()).toContain('0.42x'))
    expect(getModelPlaza).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('uses the visible catalog for the diagram, pricing links and client snippets', async () => {
    language.value = 'zh'
    vi.mocked(getModelPlaza).mockResolvedValueOnce({
      description: '',
      latest_models: [],
      groups: ['openai', 'anthropic'].map((platform, i) => ({
        id: i + 1, name: platform, platform, subscription_type: 'standard', is_exclusive: false, rate_multiplier: 1,
        models: [{ platform, name: i ? 'claude-example' : 'gpt-example', pricing: null, official_pricing: null }],
      } as ModelPlazaGroup)),
    })
    const wrapper = mountHome({ model_plaza_enabled: true, api_base_url: 'https://api.example.com/v1/' })
    await flushPromises()
    expect(wrapper.get('.hero-endpoint').text()).toBe('https://api.example.com/v1')
    expect(wrapper.findAll('.gateway-map [data-platform]')).toHaveLength(2)
    expect(wrapper.findAllComponents(RouterLinkStub).filter(link => link.classes('port')).map(link => link.props('to')))
      .toEqual(['/pricing/openai?lang=zh', '/pricing/anthropic?lang=zh'])
    expect(wrapper.findAll('#quick-start')).toHaveLength(1)
    expect(wrapper.findAll('#api-example')).toHaveLength(1)
    expect(wrapper.get('#api-example pre').text()).toContain('gpt-example')
    const buttons = wrapper.findAll('#api-example [role="tab"]')
    await buttons.find(button => button.text() === 'Claude Code')!.trigger('click')
    expect(wrapper.get('#api-example pre').text()).toContain('claude --model claude-example')
    expect(getModelPlaza).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('keeps private providers out of the default hero and offers a playground instead', async () => {
    const wrapper = mountHome({ model_plaza_enabled: true, model_plaza_require_auth: true })
    await flushPromises()
    expect(wrapper.find('.gateway-map').exists()).toBe(true)
    expect(wrapper.find('.gateway-map [data-platform]').exists()).toBe(false)
    expect(wrapper.find('.provider-band').exists()).toBe(false)
    expect(wrapper.findAllComponents(RouterLinkStub).filter(link => link.classes('hero-action')).map(link => link.props('to')))
      .toEqual(['/keys', '/playground'])
    expect(getModelPlaza).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps access controls, product demos and dashboard preview available from the feature section', async () => {
    const wrapper = mountHome()
    const tabs = wrapper.findAll('.feature-tabs [role="tab"]')
    expect(tabs).toHaveLength(3)
    await tabs[1].trigger('click')
    expect(wrapper.find('.control-grid').exists()).toBe(true)
    await tabs[2].trigger('click')
    expect(wrapper.find('.product-grid').exists()).toBe(true)
    expect(wrapper.find('.dashboard-preview summary').exists()).toBe(true)
    await tabs[0].trigger('click')
    expect(wrapper.find('.feature-shortcut').exists()).toBe(true)
    wrapper.unmount()
  })

  it('waits for visibility and shares a single refresh when a logged-in catalog becomes visible', async () => {
    authStore.isAuthenticated = true
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    const wrapper = mountHome({ model_plaza_enabled: true, model_plaza_require_auth: true })
    try {
      await flushPromises()
      expect(getModelPlaza).not.toHaveBeenCalled()
      visibility.mockReturnValue('visible')
      document.dispatchEvent(new Event('visibilitychange'))
      await flushPromises()
      expect(getModelPlaza).toHaveBeenCalledOnce()
      expect(wrapper.find('#savings-calculator').exists()).toBe(false)
    } finally {
      visibility.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { model_plaza_enabled: false },
    { model_plaza_enabled: true, model_plaza_require_auth: true },
    { model_plaza_enabled: true, compact_home_enabled: true },
    { model_plaza_enabled: true, home_content: 'custom' },
  ])('does not fetch calculator data on restricted or alternate homes %o', async settings => {
    const wrapper = mountHome(settings)
    await flushPromises()
    expect(getModelPlaza).not.toHaveBeenCalled()
    expect(wrapper.find('#savings-calculator').exists()).toBe(false)
    wrapper.unmount()
  })
})
