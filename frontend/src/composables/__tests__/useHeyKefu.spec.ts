import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, nextTick, reactive } from 'vue'
import { useHeyKefu } from '../useHeyKefu'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ apiClient: { get } }))
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: settings }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

const key = 'wk_example123456'
const settings = reactive({
  heykefu_widget_key: key, heykefu_enabled: true, heykefu_identify_enabled: true,
})
const auth = reactive({
  isAuthenticated: false, user: null as null | { id: number, email: string, username: string },
})
const route = reactive({
  path: '/home', query: {} as Record<string, string>, meta: {} as Record<string, boolean>,
})

function signIn(id: number) {
  auth.user = { id, email: 'local@example.invalid', username: 'local profile' }
  auth.isAuthenticated = true
}

const profile = {
  user_id: '42', user_hash: 'f'.repeat(64), email: 'verified@example.invalid', name: 'Ada',
}
const data = { ...profile, widget_key: key }
const script = () => document.querySelector<HTMLScriptElement>('script[data-key]')
const host = defineComponent({ setup: useHeyKefu, render: () => null })

enableAutoUnmount(afterEach)
beforeEach(() => {
  get.mockReset()
  Object.assign(settings, { heykefu_widget_key: key, heykefu_enabled: true, heykefu_identify_enabled: true })
  auth.isAuthenticated = false
  auth.user = null
  Object.assign(route, { path: '/home', query: {}, meta: {} })
})
afterEach(() => {
  localStorage.clear()
  delete window.opendesk
})

describe('HeyKefu', () => {
  it('ignores invalid keys, private routes, embedded pages and the disabled feature', async () => {
    signIn(42)
    settings.heykefu_enabled = false
    mount(host)
    expect(script()).toBeNull()
    settings.heykefu_widget_key = 'wk_bad" onerror="alert(1)'
    settings.heykefu_enabled = true
    await nextTick()
    expect(script()).toBeNull()
    settings.heykefu_widget_key = key
    for (const path of ['/admin/settings', '/setup', '/payment/result', '/auth/callback', '/teams', '/teams/invite/abc', '/keys', '/profile', '/login']) {
      route.path = path
      await nextTick()
      expect(script()).toBeNull()
    }
    route.query.embedded = '1'
    route.path = '/model-plaza'
    await nextTick()
    expect(get).not.toHaveBeenCalled()
    expect(script()).toBeNull()
  })

  it('mounts only once across routes and drops unowned visitor tokens before boot', async () => {
    localStorage.setItem('od_widget_' + key, 'previous-account')
    localStorage.setItem('od_teaser_' + key, 'previous-teaser')
    mount(host)
    const first = script()!
    expect(first.src).toBe('https://heykefu.com/widget/v1.js')
    expect(first.dataset.key).toBe(key)
    expect(first.async).toBe(true)
    expect(localStorage.getItem('od_widget_' + key)).toBeNull()
    expect(localStorage.getItem('od_teaser_' + key)).toBeNull()
    expect(window.opendesk?.q).toEqual([])
    route.path = '/docs'
    await nextTick()
    expect(script()).toBe(first)
    expect(get).not.toHaveBeenCalled()
    settings.heykefu_enabled = false
    await nextTick()
    expect(script()).toBeNull()
    expect(first.dataset.key).toBeUndefined()
    expect(window.opendesk).toBeUndefined()
  })

  it('queues only server-signed attributes, updates profile changes and shuts down on logout', async () => {
    signIn(42)
    get.mockResolvedValueOnce({ data: { ...data, secret: 'must-never-be-forwarded' } })
    mount(host)
    expect(script()).toBeNull()
    await flushPromises()
    expect(get).toHaveBeenCalledWith('/user/heykefu/identity', { signal: expect.any(AbortSignal) })
    const initial = script()
    expect(window.opendesk?.q).toEqual([['identify', profile]])
    const sdk = Object.assign(vi.fn(), { loaded: true })
    window.opendesk = sdk
    get.mockResolvedValueOnce({ data: { ...data, name: 'Grace' } })
    auth.user!.username = 'changed'
    await flushPromises()
    expect(sdk).toHaveBeenCalledWith('update', { ...profile, name: 'Grace' })
    expect(script()).toBe(initial)
    localStorage.setItem('od_widget_' + key, 'account-token')
    auth.user = null
    auth.isAuthenticated = false
    await nextTick()
    expect(sdk).toHaveBeenCalledWith('shutdown')
    expect(script()).not.toBe(initial)
    expect(window.opendesk?.q).toEqual([])
    expect(localStorage.getItem('od_widget_' + key)).toBeNull()
  })

  it('isolates accounts even with identity turned off and after a page refresh', async () => {
    settings.heykefu_identify_enabled = false
    signIn(42)
    const view = mount(host)
    const first = script()
    expect(first).not.toBeNull()
    expect(window.opendesk?.q).toEqual([])
    const tokenKey = 'od_widget_' + key
    const ownerKey = 'sub2api_heykefu_owner_' + key
    const owner = localStorage.getItem(ownerKey)!
    localStorage.setItem(tokenKey, 'first')
    signIn(43)
    await nextTick()
    expect(script()).not.toBe(first)
    expect(localStorage.getItem(tokenKey)).toBeNull()
    view.unmount()
    localStorage.setItem(tokenKey, 'old')
    localStorage.setItem(ownerKey, owner)
    auth.isAuthenticated = false
    auth.user = null
    mount(host)
    expect(localStorage.getItem(tokenKey)).toBeNull()
    expect(get).not.toHaveBeenCalled()
  })

  it('invalidates pending signatures on account switch and never replays old data', async () => {
    let resolveFirst!: (value: unknown) => void
    get.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
      .mockResolvedValueOnce({ data: { ...data, user_id: '7' } })
    signIn(42)
    mount(host)
    signIn(7)
    await flushPromises()
    expect(get.mock.calls[0][1].signal.aborted).toBe(true)
    resolveFirst({ data })
    await flushPromises()
    expect(window.opendesk?.q).toEqual([['identify', { ...profile, user_id: '7' }]])
    expect(document.querySelectorAll('script[data-key]')).toHaveLength(1)
  })

  it.each([{ user_id: '1' }, { user_hash: 'invalid' }, { widget_key: 'wk_different' }])(
    'does not start with invalid or stale identity %o', async (invalid) => {
      signIn(42)
      get.mockResolvedValueOnce({ data: { ...data, ...invalid } })
      mount(host)
      await flushPromises()
      expect(script()).toBeNull()
      expect(window.opendesk).toBeUndefined()
    }
  )

  it('cleans up failed identity requests, script errors and queued commands', async () => {
    get.mockRejectedValueOnce(new Error('unavailable'))
    signIn(42)
    mount(host)
    await flushPromises()
    expect(script()).toBeNull()
    get.mockResolvedValueOnce({ data })
    auth.user!.email = 'changed@example.invalid'
    await flushPromises()
    const pending = window.opendesk?.q
    expect(pending).toHaveLength(1)
    script()!.dispatchEvent(new Event('error'))
    expect(script()).toBeNull()
    expect(window.opendesk).toBeUndefined()
    expect(pending).toEqual([])
  })

  it('shuts down on cross-tab sign out and recovers when this tab catches up', async () => {
    signIn(42)
    get.mockResolvedValueOnce({ data })
    mount(host)
    await flushPromises()
    const sdk = Object.assign(vi.fn(), { loaded: true })
    window.opendesk = sdk
    window.dispatchEvent(new StorageEvent('storage', { key: 'auth_user' }))
    await nextTick()
    expect(sdk).toHaveBeenCalledWith('shutdown')
    expect(script()).toBeNull()
    auth.isAuthenticated = false
    auth.user = null
    await nextTick()
    expect(script()).not.toBeNull()
    expect(window.opendesk?.q).toEqual([])
  })

  it('removes a broken widget on a sensitive route without blocking navigation', async () => {
    mount(host)
    const widget = document.createElement('div')
    widget.dataset.opendeskWidget = ''
    document.body.appendChild(widget)
    window.opendesk = Object.assign(() => { throw new Error('shutdown failed') }, { loaded: true })
    route.path = '/payment/result'
    await nextTick()
    expect(script()).toBeNull()
    expect(widget.isConnected).toBe(false)
    expect(window.opendesk).toBeUndefined()
  })
})
