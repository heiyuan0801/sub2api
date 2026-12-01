<template>
  <header
    class="console-header sticky top-0 z-30 h-12 w-full shrink-0"
    :class="themeStore.sidebarVariant === 'inset' ? 'lg:rounded-t-xl' : ''"
  >
    <div class="flex h-12 items-center justify-between gap-2 px-3 sm:px-5 md:px-6">
      <div class="flex min-w-0 items-center gap-2">
        <button
          id="console-mobile-navigation-trigger"
          type="button"
          @click="toggleMobileSidebar"
          class="inline-flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground lg:hidden"
          :aria-label="t('common.toggleMenu')"
          :aria-expanded="appStore.mobileOpen"
          aria-controls="console-navigation"
        >
          <Icon name="menu" size="sm" />
        </button>

        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          class="hidden size-8 shrink-0 text-muted-foreground hover:text-foreground lg:inline-flex"
          :aria-label="t('common.toggleMenu')"
          :title="sidebarShortcutTitle"
          :aria-expanded="!appStore.sidebarCollapsed"
          aria-controls="console-navigation"
          @click="appStore.toggleSidebar()"
        >
          <PanelLeft :size="16" :stroke-width="1.75" />
        </Button>

        <span class="hidden h-3.5 w-px shrink-0 bg-border sm:block" aria-hidden="true"></span>

        <ABreadcrumb class="console-breadcrumb min-w-0">
          <ABreadcrumbItem v-if="route.path !== dashboardPath" class="console-home-crumb">
            <RouterLink :to="dashboardPath" class="console-breadcrumb-link">
              {{ t('nav.dashboard') }}
            </RouterLink>
          </ABreadcrumbItem>
          <ABreadcrumbItem class="min-w-0">
            <h1 class="truncate text-sm font-semibold text-[var(--app-text-primary)]" aria-current="page">
              {{ pageTitle }}
            </h1>
            <p v-if="pageDescription" class="sr-only">{{ pageDescription }}</p>
          </ABreadcrumbItem>
        </ABreadcrumb>
      </div>

      <div class="flex shrink-0 items-center gap-1 sm:gap-1.5">
        <!-- Command Menu Trigger -->
        <button
          type="button"
          class="inline-flex h-8 w-8 items-center justify-center rounded-md border border-input bg-muted/40 text-xs text-muted-foreground shadow-sm transition-colors hover:bg-accent hover:text-accent-foreground md:w-auto md:gap-2 md:px-2.5"
          :aria-label="t('common.search')"
          :title="t('common.search')"
          @click="themeStore.setCommandMenuOpen(true)"
        >
          <Search :size="14" class="shrink-0" />
          <span class="hidden md:inline">{{ t('common.search') }}</span>
          <kbd class="pointer-events-none hidden h-5 select-none items-center rounded border border-border bg-background px-1.5 font-mono text-[10px] font-medium text-muted-foreground md:inline-flex">
            {{ commandShortcut }}
          </kbd>
        </button>

        <WebsiteStatusLink v-if="user" live />

        <!-- Announcement Bell -->
        <AnnouncementBell v-if="user" />

        <!-- Docs Link -->
        <a
          v-if="docUrl"
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="hidden h-8 items-center gap-1.5 rounded-md px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground sm:inline-flex"
        >
          <Icon name="book" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.docs') }}</span>
        </a>

        <RouterLink
          v-else
          to="/docs"
          :aria-label="t('docs.title')"
          class="hidden h-8 w-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground sm:inline-flex"
        >
          <Icon name="book" size="sm" />
        </RouterLink>

        <!-- Model Plaza Entry (icon only below sm) -->
        <router-link
          v-if="user && modelPlazaEnabled"
          :to="{ path: '/model-plaza', query: { embedded: '1' } }"
          :title="t('nav.modelPlaza')"
          :aria-label="t('nav.modelPlaza')"
          class="inline-flex h-8 items-center gap-1.5 rounded-md px-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground sm:px-2.5"
        >
          <Icon name="grid" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
        </router-link>

        <!-- Language Switcher -->
        <LocaleSwitcher />

        <!-- Subscription Progress (for users with active subscriptions; not mounted at all when the feature is off) -->
        <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled" />

        <!-- Balance Display -->
        <div
          v-if="user"
          class="group relative hidden h-8 items-center gap-1.5 rounded-md border border-border bg-muted/40 px-2.5 text-xs font-semibold tabular-nums text-foreground transition-colors hover:bg-muted/70 sm:flex"
        >
          <svg
            class="size-3.5 shrink-0 text-muted-foreground"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.5"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M2.25 18.75a60.07 60.07 0 0115.797 2.101c.727.198 1.453-.342 1.453-1.096V18.75M3.75 4.5v.75A.75.75 0 013 6h-.75m0 0v-.375c0-.621.504-1.125 1.125-1.125H20.25M2.25 6v9m18-10.5v.75c0 .414.336.75.75.75h.75m-1.5-1.5h.375c.621 0 1.125.504 1.125 1.125v9.75c0 .621-.504 1.125-1.125 1.125h-.375m1.5-1.5H21a.75.75 0 00-.75.75v.75m0 0H3.75m0 0h-.375a1.125 1.125 0 01-1.125-1.125V15m1.5 1.5v-.75A.75.75 0 003 15h-.75M15 10.5a3 3 0 11-6 0 3 3 0 016 0zm3 0h.008v.008H18V10.5zm-12 0h.008v.008H6V10.5z"
            />
          </svg>
          <span>
            {{ formatHeaderMoney(availableBalance) }}
          </span>
          <span
            v-if="frozenBalance > 0"
            class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300"
          >
            {{ balanceFrozenLabel }}
          </span>
          <div
            class="pointer-events-none absolute right-0 top-full z-50 mt-2 hidden w-56 rounded-lg border border-border bg-popover p-3 text-xs text-popover-foreground shadow-md group-hover:block"
          >
            <div class="flex items-center justify-between">
              <span class="text-muted-foreground">{{ balanceAvailableText }}</span>
              <span class="font-medium tabular-nums text-popover-foreground">{{ formatHeaderMoney(availableBalance) }}</span>
            </div>
            <div class="mt-2 flex items-center justify-between">
              <span class="text-muted-foreground">{{ balanceFrozenText }}</span>
              <span class="font-medium tabular-nums text-amber-700 dark:text-amber-300">{{ formatHeaderMoney(frozenBalance) }}</span>
            </div>
            <div class="mt-2 border-t border-border pt-2">
              <div class="flex items-center justify-between">
                <span class="text-muted-foreground">{{ balanceTotalText }}</span>
                <span class="font-semibold tabular-nums text-popover-foreground">{{ formatHeaderMoney(totalBalance) }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- Theme Settings Drawer -->
        <ThemeConfigDrawer />

        <!-- User Dropdown -->
        <div v-if="user" class="relative" ref="dropdownRef">
          <button
            type="button"
            @click="toggleDropdown"
            class="inline-flex h-8 items-center gap-2 rounded-md px-1.5 transition-colors hover:bg-accent hover:text-accent-foreground"
            :aria-label="t('common.userMenu')"
          >
            <div class="flex size-7 items-center justify-center overflow-hidden rounded-md bg-primary text-xs font-medium text-primary-foreground">
              <img
                v-if="avatarUrl"
                :src="avatarUrl"
                :alt="displayName"
                class="h-full w-full object-cover"
              >
              <span v-else>{{ userInitials }}</span>
            </div>
            <div class="hidden max-w-[120px] text-left leading-tight md:block">
              <div class="truncate text-xs font-medium text-foreground">
                {{ displayName }}
              </div>
              <div class="truncate text-[11px] text-muted-foreground">
                {{ t('admin.users.roles.' + user.role) }}
              </div>
            </div>
            <Icon name="chevronDown" size="xs" class="hidden text-muted-foreground md:block" />
          </button>

          <!-- Dropdown Menu -->
          <transition name="dropdown">
            <div v-if="dropdownOpen" class="dropdown right-0 mt-2 w-60">
              <!-- User Info -->
              <div class="border-b border-border px-2.5 py-2">
                <div class="truncate text-sm font-medium text-popover-foreground">
                  {{ displayName }}
                </div>
                <div class="truncate text-xs text-muted-foreground">{{ user.email }}</div>
              </div>

              <!-- Balance (mobile only) -->
              <div class="border-b border-border px-2.5 py-2 sm:hidden">
                <div class="text-xs text-muted-foreground">
                  {{ t('common.balance') }}
                </div>
                <div class="text-sm font-semibold tabular-nums text-popover-foreground">
                  {{ formatHeaderMoney(availableBalance) }}
                </div>
                <div v-if="frozenBalance > 0" class="mt-1 text-xs tabular-nums text-amber-600 dark:text-amber-300">
                  {{ balanceFrozenText }} {{ formatHeaderMoney(frozenBalance) }}
                </div>
              </div>

              <!-- Theme Quick Switcher -->
              <div class="border-b border-border" @click.stop>
                <ThemeQuickSwitcher />
              </div>

              <div class="space-y-0.5 py-1">
                <router-link to="/profile" @click="closeDropdown" class="dropdown-item">
                  <Icon name="user" size="sm" />
                  {{ t('nav.profile') }}
                </router-link>

                <router-link to="/keys" @click="closeDropdown" class="dropdown-item">
                  <Icon name="key" size="sm" />
                  {{ t('nav.apiKeys') }}
                </router-link>

                <a
                  v-if="authStore.isAdmin"
                  href="https://github.com/Wei-Shaw/sub2api"
                  target="_blank"
                  rel="noopener noreferrer"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <svg class="size-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      fill-rule="evenodd"
                      clip-rule="evenodd"
                      d="M12 2C6.477 2 2 6.477 2 12c0 4.42 2.865 8.17 6.839 9.49.5.092.682-.217.682-.482 0-.237-.008-.866-.013-1.7-2.782.604-3.369-1.34-3.369-1.34-.454-1.156-1.11-1.464-1.11-1.464-.908-.62.069-.608.069-.608 1.003.07 1.531 1.03 1.531 1.03.892 1.529 2.341 1.087 2.91.831.092-.646.35-1.086.636-1.336-2.22-.253-4.555-1.11-4.555-4.943 0-1.091.39-1.984 1.029-2.683-.103-.253-.446-1.27.098-2.647 0 0 .84-.269 2.75 1.025A9.578 9.578 0 0112 6.836c.85.004 1.705.114 2.504.336 1.909-1.294 2.747-1.025 2.747-1.025.546 1.377.203 2.394.1 2.647.64.699 1.028 1.592 1.028 2.683 0 3.842-2.339 4.687-4.566 4.935.359.309.678.919.678 1.852 0 1.336-.012 2.415-.012 2.743 0 .267.18.578.688.48C19.138 20.167 22 16.418 22 12c0-5.523-4.477-10-10-10z"
                    />
                  </svg>
                  {{ t('nav.github') }}
                </a>
              </div>

              <!-- Contact Support (only show if configured) -->
              <div
                v-if="contactInfo"
                class="border-t border-border px-2.5 py-2"
              >
                <div class="flex items-center gap-2 text-xs text-muted-foreground">
                  <svg
                    class="size-3.5 shrink-0"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M20.25 8.511c.884.284 1.5 1.128 1.5 2.097v4.286c0 1.136-.847 2.1-1.98 2.193-.34.027-.68.052-1.02.072v3.091l-3-3c-1.354 0-2.694-.055-4.02-.163a2.115 2.115 0 01-.825-.242m9.345-8.334a2.126 2.126 0 00-.476-.095 48.64 48.64 0 00-8.048 0c-1.131.094-1.976 1.057-1.976 2.192v4.286c0 .837.46 1.58 1.155 1.951m9.345-8.334V6.637c0-1.621-1.152-3.026-2.76-3.235A48.455 48.455 0 0011.25 3c-2.115 0-4.198.137-6.24.402-1.608.209-2.76 1.614-2.76 3.235v6.226c0 1.621 1.152 3.026 2.76 3.235.577.075 1.157.14 1.74.194V21l4.155-4.155"
                    />
                  </svg>
                  <span>{{ t('common.contactSupport') }}:</span>
                  <span class="truncate font-medium text-popover-foreground">{{
                    contactInfo
                  }}</span>
                </div>
              </div>

              <div v-if="showOnboardingButton" class="border-t border-border py-1">
                <button type="button" @click="handleReplayGuide" class="dropdown-item w-full">
                  <svg class="size-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      d="M12 2a10 10 0 100 20 10 10 0 000-20zm0 14a1 1 0 110 2 1 1 0 010-2zm1.07-7.75c0-.6-.49-1.25-1.32-1.25-.7 0-1.22.4-1.43 1.02a1 1 0 11-1.9-.62A3.41 3.41 0 0111.8 5c2.02 0 3.25 1.4 3.25 2.9 0 2-1.83 2.55-2.43 3.12-.43.4-.47.75-.47 1.23a1 1 0 01-2 0c0-1 .16-1.82 1.1-2.7.69-.64 1.82-1.05 1.82-2.06z"
                    />
                  </svg>
                  {{ $t('onboarding.restartTour') }}
                </button>
              </div>

              <div class="border-t border-border py-1">
                <button
                  type="button"
                  @click="handleLogout"
                  class="dropdown-item w-full text-destructive hover:bg-destructive/10 hover:text-destructive"
                >
                  <svg
                    class="size-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15M12 9l-3 3m0 0l3 3m-3-3h12.75"
                    />
                  </svg>
                  {{ t('nav.logout') }}
                </button>
              </div>
            </div>
          </transition>
        </div>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { PanelLeft, Search } from '@lucide/vue'
import ABreadcrumb, { BreadcrumbItem as ABreadcrumbItem } from '@arco-design/web-vue/es/breadcrumb'
import '@arco-design/web-vue/es/breadcrumb/style/css.js'

import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useThemeStore } from '@/stores/theme'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import ThemeConfigDrawer from '@/components/common/ThemeConfigDrawer.vue'
import ThemeQuickSwitcher from '@/components/common/ThemeQuickSwitcher.vue'
import WebsiteStatusLink from '@/components/user/monitor/WebsiteStatusLink.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'

const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const onboardingStore = useOnboardingStore()
const themeStore = useThemeStore()
const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)
const commandShortcut = isMac ? '⌘K' : 'Ctrl K'
const sidebarShortcut = isMac ? '⌘B' : 'Ctrl+B'
const sidebarShortcutTitle = computed(() => `${t('common.toggleMenu')} (${sidebarShortcut})`)

const user = computed(() => authStore.user)
const dashboardPath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const contactInfo = computed(() => appStore.contactInfo)
const docUrl = computed(() => sanitizeUrl(appStore.docUrl))
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const availableBalance = computed(() => Number(user.value?.balance || 0))
const frozenBalance = computed(() => Number(user.value?.frozen_balance || 0))
const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))
const balanceFrozenLabel = computed(() => `${balanceFrozenText.value} ${formatHeaderMoney(frozenBalance.value)}`)

// 只在标准模式的管理员下显示新手引导按钮
const showOnboardingButton = computed(() => {
  return !authStore.isSimpleMode && user.value?.role === 'admin'
})

const userInitials = computed(() => {
  if (!user.value) return ''
  // Prefer username, fallback to email
  if (user.value.username) {
    return user.value.username.substring(0, 2).toUpperCase()
  }
  if (user.value.email) {
    // Get the part before @ and take first 2 chars
    const localPart = user.value.email.split('@')[0]
    return localPart.substring(0, 2).toUpperCase()
  }
  return ''
})

const displayName = computed(() => {
  if (!user.value) return ''
  return user.value.username || user.value.email?.split('@')[0] || ''
})

// 订阅功能关闭时不挂载顶栏订阅徽章（组件 onMounted 会拉取订阅接口）。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

// /purchase 的标题/描述随站点计费模式切换，与 document.title 共用同一解析。
const routeMetaKeys = computed(() => resolveRouteMetaKeys(route, {
  billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
}))

const pageTitle = computed(() => {
  // For custom pages, use the menu item's label instead of generic "自定义页面"
  if (route.name === 'CustomPage') {
    const id = route.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem?.label) return menuItem.label
  }
  const titleKey = routeMetaKeys.value.titleKey
  if (titleKey) {
    return t(titleKey)
  }
  return (route.meta.title as string) || ''
})

const pageDescription = computed(() => {
  const descKey = routeMetaKeys.value.descriptionKey
  if (descKey) {
    return t(descKey)
  }
  return (route.meta.description as string) || ''
})

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

function toggleDropdown() {
  dropdownOpen.value = !dropdownOpen.value
}

function closeDropdown() {
  dropdownOpen.value = false
}

async function handleLogout() {
  closeDropdown()
  try {
    await authStore.logout()
  } catch (error) {
    // Ignore logout errors - still redirect to login
    console.error('Logout error:', error)
  }
  await router.push('/login')
}

function handleReplayGuide() {
  closeDropdown()
  onboardingStore.replay()
}

function formatHeaderMoney(value: number) {
  if (!Number.isFinite(value)) return '$0.00'
  return `$${value.toFixed(2)}`
}

function handleClickOutside(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    closeDropdown()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.console-breadcrumb-link {
  color: var(--app-text-muted);
  white-space: nowrap;
}

.console-breadcrumb-link:hover {
  color: var(--console-rail-active-text);
}

@media (max-width: 767px) {
  .console-breadcrumb :deep(.console-home-crumb),
  .console-breadcrumb :deep(.console-home-crumb + .arco-breadcrumb-item-separator) {
    display: none;
  }
}

@media (max-width: 639px) {
  .console-breadcrumb {
    position: absolute;
    inset: 47px 0 0;
    padding-inline: 1rem;
    border-top: 1px solid var(--app-border-subtle);
    align-items: center;
  }
}

.dropdown-enter-active,
.dropdown-leave-active {
  transition: all 0.2s ease;
}

.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: scale(0.95) translateY(-4px);
}
</style>
