import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, reactive, ref } from 'vue'
import SupportView from '../SupportView.vue'

const mockRoute = reactive<{ query: Record<string, string>; fullPath: string }>({
  query: {},
  fullPath: '/support',
})

const authState = reactive({ isAuthenticated: false })

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  RouterLink: defineComponent({
    name: 'RouterLink',
    props: { to: { type: [String, Object], required: true } },
    template: '<a :data-to="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>',
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key, locale: ref('zh') }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    cachedPublicSettings: { site_name: 'Sub2API', contact_info: '', doc_url: '' },
    publicSettingsLoaded: true,
    siteName: 'Sub2API',
    siteLogo: '',
    docUrl: '',
    backendModeEnabled: false,
    fetchPublicSettings: vi.fn(),
  }),
}))

enableAutoUnmount(afterEach)

describe('SupportView online tickets entry', () => {
  beforeEach(() => {
    mockRoute.query = {}
    authState.isAuthenticated = false
  })

  it('links unauthenticated visitors through login redirect preserving request_id', async () => {
    mockRoute.query = { request_id: 'client:abc-123' }
    const wrapper = mount(SupportView, {
      global: {
        stubs: { PublicSiteHeader: true, PublicSiteFooter: true },
      },
    })
    await flushPromises()

    const cta = wrapper.get('[data-testid="support-online-tickets-cta"]')
    expect(cta.attributes('data-to')).toBe(
      JSON.stringify({ path: '/login', query: { redirect: '/tickets?request_id=client%3Aabc-123' } })
    )
  })

  it('links authenticated users directly to /tickets with request_id prefill', async () => {
    authState.isAuthenticated = true
    mockRoute.query = { request_id: 'client:xyz-789' }
    const wrapper = mount(SupportView, {
      global: {
        stubs: { PublicSiteHeader: true, PublicSiteFooter: true },
      },
    })
    await flushPromises()

    const cta = wrapper.get('[data-testid="support-online-tickets-cta"]')
    expect(cta.attributes('data-to')).toBe(
      JSON.stringify({ path: '/tickets', query: { request_id: 'client:xyz-789' } })
    )
  })
})
