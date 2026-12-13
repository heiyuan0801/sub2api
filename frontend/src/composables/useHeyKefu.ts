import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { getHeyKefuIdentity, type HeyKefuIdentity } from '@/api/heykefu'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

type Widget = {
  (...args: unknown[]): void
  q?: unknown[][]
  loaded?: boolean
}

declare global {
  interface Window {
    opendesk?: Widget
  }
}

const widgetURL = 'https://heykefu.com/widget/v1.js'
const privatePath = /^\/(?:admin|setup|auth|oauth|payment|teams|keys|key-usage|settings|profile|login|register|email-verify|forgot-password|reset-password)(?:\/|$)/i

// The SDK keys visitor tokens only by widget. On shared devices, discard any
// session that does not belong to the current account, including legacy tokens.
function bindVisitor(key: string, owner?: string) {
  const marker = 'sub2api_heykefu_owner_' + key
  try {
    if (!owner || localStorage.getItem(marker) !== owner) {
      localStorage.removeItem('od_widget_' + key)
      localStorage.removeItem('od_teaser_' + key)
      if (owner) localStorage.setItem(marker, owner)
      else localStorage.removeItem(marker)
    }
  } catch {
    // The SDK falls back to in-memory state when storage is blocked.
  }
}

function signedProfile(data: HeyKefuIdentity, key: string, id: number) {
  if (data?.widget_key !== key || data.user_id !== String(id) ||
      typeof data.user_hash !== 'string' || !/^[a-f0-9]{64}$/i.test(data.user_hash)) return
  return {
    user_id: data.user_id,
    user_hash: data.user_hash,
    ...(typeof data.email === 'string' && { email: data.email }),
    ...(typeof data.name === 'string' && { name: data.name }),
  }
}

export function useHeyKefu() {
  const app = useAppStore()
  const auth = useAuthStore()
  const route = useRoute()
  const staleTab = ref(false)
  const userId = computed(() => auth.isAuthenticated ? auth.user?.id : 0)
  const widgetKey = computed(() => {
    const settings = app.cachedPublicSettings
    const key = settings?.heykefu_widget_key
    if (settings?.heykefu_enabled !== true || typeof key !== 'string' || !/^wk_[a-zA-Z0-9_-]{8,96}$/.test(key)) return ''
    if (staleTab.value || window.self !== window.top || route.query.embedded === '1' ||
        route.meta.requiresAdmin || privatePath.test(route.path)) return ''
    if (auth.isAuthenticated && (!userId.value || !Number.isSafeInteger(userId.value) || userId.value < 1)) return ''
    return key
  })
  const identify = computed(() => !!userId.value && app.cachedPublicSettings?.heykefu_identify_enabled === true)

  let script: HTMLScriptElement | undefined
  function shutdown() {
    if (!script) return
    const key = script.dataset.key
    // A detached async script can still execute. Revoke its boot parameters first.
    delete script.dataset.key
    script.onerror = null
    script.remove()
    script = undefined
    try {
      if (window.opendesk?.q) window.opendesk.q.length = 0
      if (window.opendesk?.loaded) window.opendesk('shutdown')
    } catch {
      // A broken third-party SDK must not interrupt logout or leave a chat visible.
      document.querySelector('[data-opendesk-widget]')?.remove()
    } finally {
      delete window.opendesk
      if (key) bindVisitor(key)
    }
  }

  // A different tab may change the shared login before this tab refreshes its user.
  function checkAccount() {
    try {
      const persisted = localStorage.getItem('auth_user')
      staleTab.value = Boolean(localStorage.getItem('auth_token')) !== auth.isAuthenticated ||
        (persisted ? JSON.parse(persisted).id : 0) !== userId.value
    } catch {
      staleTab.value = true
    }
  }

  function onStorage(event: StorageEvent) {
    if (event.key === null || event.key === 'auth_user' || event.key === 'auth_token') checkAccount()
  }
  function onPageShow(event: PageTransitionEvent) {
    if (event.persisted) checkAccount()
  }

  onMounted(() => {
    window.addEventListener('storage', onStorage)
    window.addEventListener('pageshow', onPageShow)
    watch(userId, () => {
      if (staleTab.value) checkAccount()
    })
    watch([
      widgetKey, userId, identify,
      () => identify.value && auth.user?.email,
      () => identify.value && auth.user?.username,
    ], async ([key, id, verify], [oldKey, oldId, oldVerify], onCleanup) => {
      if (key !== oldKey || id !== oldId || verify !== oldVerify) shutdown()
      if (!key || (window.opendesk && !script)) return

      const request = new AbortController()
      onCleanup(() => request.abort())
      try {
        // Never pass local profile data to the SDK. Queue the signed identity
        // before boot so a known customer does not start an anonymous session.
        const profile = verify && id
          ? signedProfile(await getHeyKefuIdentity(request.signal), key, id)
          : undefined
        if (request.signal.aborted || widgetKey.value !== key || userId.value !== id || identify.value !== verify) return
        if (verify && !profile) return shutdown()
        if (script) {
          if (profile) window.opendesk?.('update', profile)
          return
        }

        if (window.opendesk) return
        bindVisitor(key, id ? (verify ? 'verified:' : 'user:') + id : 'guest')
        const q: unknown[][] = []
        window.opendesk = Object.assign((...args: unknown[]) => { q.push(args) }, { q })
        if (profile) window.opendesk('identify', profile)
        script = document.createElement('script')
        script.src = widgetURL
        script.async = true
        script.dataset.key = key
        script.referrerPolicy = 'no-referrer'
        script.onerror = shutdown
        document.head.appendChild(script)
      } catch {
        if (!request.signal.aborted) shutdown()
      }
    }, { immediate: true })
  })

  onBeforeUnmount(() => {
    window.removeEventListener('storage', onStorage)
    window.removeEventListener('pageshow', onPageShow)
    shutdown()
  })
}
