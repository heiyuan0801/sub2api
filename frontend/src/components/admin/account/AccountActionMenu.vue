<template>
  <ADropdown
    v-if="account"
    trigger="click"
    position="br"
    :popup-visible="isOpen"
    :popup-max-height="360"
    :auto-fit-position="true"
    :auto-fix-position="true"
    :update-at-scroll="true"
    :scroll-to-close="true"
    :unmount-on-close="true"
    :hide-on-select="true"
    content-class="account-action-menu-dropdown"
    :content-style="dropdownContentStyle"
    @popup-visible-change="handlePopupVisibleChange"
    @select="handleSelect"
  >
    <button
      ref="triggerRef"
      type="button"
      class="flex flex-col items-center gap-0.5 rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/50"
      :aria-expanded="isOpen"
      aria-haspopup="menu"
      :aria-controls="isOpen ? menuId : undefined"
      :aria-label="t('common.more')"
      data-test="account-action-menu-trigger"
      @click.stop
      @keydown="handleTriggerKeydown"
    >
      <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" d="M6.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0zM12.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0zM18.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0z" />
      </svg>
      <span class="text-xs">{{ t('common.more') }}</span>
    </button>

    <template #content>
      <div
        :id="menuId"
        ref="menuListRef"
        role="menu"
        :aria-label="t('common.more')"
        class="account-action-menu-list"
        @keydown="handleMenuKeydown"
      >
        <ADoption value="test" role="menuitem" tabindex="-1" class="account-action-menu-option">
          <template #icon>
            <Icon name="play" size="sm" class="text-green-500" :stroke-width="2" />
          </template>
          {{ t('admin.accounts.testConnection') }}
        </ADoption>

        <ADoption value="stats" role="menuitem" tabindex="-1" class="account-action-menu-option">
          <template #icon>
            <Icon name="chart" size="sm" class="text-indigo-500" />
          </template>
          {{ t('admin.accounts.viewStats') }}
        </ADoption>

        <ADoption value="schedule" role="menuitem" tabindex="-1" class="account-action-menu-option">
          <template #icon>
            <Icon name="clock" size="sm" class="text-orange-500" />
          </template>
          {{ t('admin.scheduledTests.schedule') }}
        </ADoption>

        <ADoption v-if="canDuplicate" value="duplicate" role="menuitem" tabindex="-1" class="account-action-menu-option">
          <template #icon>
            <Icon name="copy" size="sm" class="text-sky-500" />
          </template>
          {{ t('admin.accounts.duplicateAccount') }}
        </ADoption>

        <!-- 影子账号不持凭据:重授权/刷新 token 对其无效(后端拒绝),故隐藏(外审 G4)。 -->
        <template v-if="(account.type === 'oauth' || account.type === 'setup-token') && !isShadow">
          <ADoption value="reauth" role="menuitem" tabindex="-1" class="account-action-menu-option text-blue-600 dark:text-blue-400">
            <template #icon>
              <Icon name="link" size="sm" class="text-blue-600 dark:text-blue-400" />
            </template>
            {{ t('admin.accounts.reAuthorize') }}
          </ADoption>

          <ADoption
            value="refresh-token"
            role="menuitem"
            tabindex="-1"
            class="account-action-menu-option text-purple-600 dark:text-purple-400"
            :title="t('admin.accounts.refreshTokenHint')"
          >
            <template #icon>
              <Icon name="refresh" size="sm" class="text-purple-600 dark:text-purple-400" />
            </template>
            {{ t('admin.accounts.refreshToken') }}
          </ADoption>
        </template>

        <ADoption
          v-if="isOpenAIOAuthParent"
          value="create-spark-shadow"
          role="menuitem"
          tabindex="-1"
          class="account-action-menu-option text-amber-600 dark:text-amber-400"
        >
          <template #icon>
            <Icon name="sparkles" size="sm" class="text-amber-600 dark:text-amber-400" />
          </template>
          {{ t('admin.accounts.createSparkShadow') }}
        </ADoption>

        <ADoption
          v-if="supportsPrivacy"
          value="set-privacy"
          role="menuitem"
          tabindex="-1"
          class="account-action-menu-option text-emerald-600 dark:text-emerald-400"
        >
          <template #icon>
            <Icon name="shield" size="sm" class="text-emerald-600 dark:text-emerald-400" />
          </template>
          {{ t('admin.accounts.setPrivacy') }}
        </ADoption>

        <div
          v-if="hasRecoverableState || hasQuotaLimit"
          role="separator"
          class="my-1 border-t border-border"
        />

        <ADoption
          v-if="hasRecoverableState"
          value="recover-state"
          role="menuitem"
          tabindex="-1"
          class="account-action-menu-option text-emerald-600 dark:text-emerald-400"
        >
          <template #icon>
            <Icon name="sync" size="sm" class="text-emerald-600 dark:text-emerald-400" />
          </template>
          {{ t('admin.accounts.recoverState') }}
        </ADoption>

        <ADoption
          v-if="hasQuotaLimit"
          value="reset-quota"
          role="menuitem"
          tabindex="-1"
          class="account-action-menu-option text-teal-600 dark:text-teal-400"
        >
          <template #icon>
            <Icon name="refresh" size="sm" class="text-teal-600 dark:text-teal-400" />
          </template>
          {{ t('admin.accounts.resetQuota') }}
        </ADoption>
      </div>
    </template>
  </ADropdown>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import ADropdown from '@arco-design/web-vue/es/dropdown'
import '@arco-design/web-vue/es/dropdown/style/css.js'
import { useI18n } from 'vue-i18n'
import { Icon } from '@/components/icons'
import type { Account } from '@/types'
import { supportsAccountQuota } from '@/utils/accountQuota'

const ADoption = ADropdown.Option

type AccountActionEvent =
  | 'test'
  | 'stats'
  | 'schedule'
  | 'duplicate'
  | 'reauth'
  | 'refresh-token'
  | 'recover-state'
  | 'reset-quota'
  | 'set-privacy'
  | 'create-spark-shadow'

const props = withDefaults(
  defineProps<{
    account: Account | null
    popupVisible?: boolean
    defaultPopupVisible?: boolean
  }>(),
  {
    popupVisible: undefined,
    defaultPopupVisible: false,
  }
)

const emit = defineEmits<{
  (e: 'update:popupVisible', visible: boolean): void
  (e: 'close'): void
  (e: 'test', account: Account): void
  (e: 'stats', account: Account): void
  (e: 'schedule', account: Account): void
  (e: 'duplicate', account: Account): void
  (e: 'reauth', account: Account): void
  (e: 'refresh-token', account: Account): void
  (e: 'recover-state', account: Account): void
  (e: 'reset-quota', account: Account): void
  (e: 'set-privacy', account: Account): void
  (e: 'create-spark-shadow', account: Account): void
}>()

const { t } = useI18n()
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuListRef = ref<HTMLElement | null>(null)
const internalOpen = ref(props.defaultPopupVisible)
const pendingFocusTarget = ref<'first' | 'last' | null>(null)

const isControlled = computed(() => props.popupVisible !== undefined)
const isOpen = computed(() => (isControlled.value ? Boolean(props.popupVisible) : internalOpen.value))
const menuId = computed(() => `account-action-menu-${props.account?.id ?? 'none'}`)

const dropdownContentStyle = computed(() => ({
  maxWidth: 'calc(100vw - 16px)',
  maxHeight: 'min(360px, calc(100vh - 16px))',
}))

const getMenuItems = (): HTMLElement[] => {
  if (!menuListRef.value) return []
  return Array.from(
    menuListRef.value.querySelectorAll<HTMLElement>('[role="menuitem"]:not([aria-disabled="true"])')
  )
}

const focusMenuItemAt = (index: number) => {
  const items = getMenuItems()
  if (items.length === 0) return
  const normalized = ((index % items.length) + items.length) % items.length
  items.forEach((item, idx) => {
    item.setAttribute('tabindex', idx === normalized ? '0' : '-1')
  })
  items[normalized].focus()
}

const flushPendingFocus = () => {
  if (!isOpen.value || !menuListRef.value || !pendingFocusTarget.value) return
  const target = pendingFocusTarget.value
  pendingFocusTarget.value = null
  const items = getMenuItems()
  if (items.length === 0) return
  focusMenuItemAt(target === 'last' ? items.length - 1 : 0)
}

const setOpen = (next: boolean) => {
  if (!next) {
    pendingFocusTarget.value = null
  }
  if (!isControlled.value) {
    internalOpen.value = next
  }
  emit('update:popupVisible', next)
  if (!next) {
    emit('close')
  }
}

const handlePopupVisibleChange = (visible: boolean) => {
  setOpen(visible)
}

const openAndFocus = (target: 'first' | 'last') => {
  pendingFocusTarget.value = target
  if (isOpen.value) {
    void nextTick(flushPendingFocus)
  } else {
    setOpen(true)
  }
}

const handleTriggerKeydown = (event: KeyboardEvent) => {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopPropagation()
    openAndFocus('first')
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    openAndFocus('last')
    return
  }
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    event.stopPropagation()
    if (isOpen.value) {
      setOpen(false)
    } else {
      openAndFocus('first')
    }
  }
}

const handleMenuKeydown = (event: KeyboardEvent) => {
  const items = getMenuItems()
  if (items.length === 0) return

  const activeEl = document.activeElement as HTMLElement | null
  const currentIndex = items.findIndex((item) => item === activeEl || item.contains(activeEl))

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopPropagation()
    focusMenuItemAt(currentIndex === -1 ? 0 : currentIndex + 1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    focusMenuItemAt(currentIndex === -1 ? items.length - 1 : currentIndex - 1)
    return
  }
  if (event.key === 'Home') {
    event.preventDefault()
    event.stopPropagation()
    focusMenuItemAt(0)
    return
  }
  if (event.key === 'End') {
    event.preventDefault()
    event.stopPropagation()
    focusMenuItemAt(items.length - 1)
    return
  }
  if (event.key === 'Enter' || event.key === ' ') {
    if (currentIndex !== -1) {
      event.preventDefault()
      event.stopPropagation()
      items[currentIndex].click()
    }
    return
  }
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    setOpen(false)
    void nextTick(() => {
      triggerRef.value?.focus()
    })
    return
  }
  if (event.key === 'Tab') {
    setOpen(false)
  }
}

const actionEvents = new Set<AccountActionEvent>([
  'test',
  'stats',
  'schedule',
  'duplicate',
  'reauth',
  'refresh-token',
  'recover-state',
  'reset-quota',
  'set-privacy',
  'create-spark-shadow',
])

const handleSelect = (value: string | number | Record<string, unknown> | undefined) => {
  if (!props.account || typeof value !== 'string') return
  if (!actionEvents.has(value as AccountActionEvent)) return
  const action = value as AccountActionEvent
  switch (action) {
    case 'test':
      emit('test', props.account)
      break
    case 'stats':
      emit('stats', props.account)
      break
    case 'schedule':
      emit('schedule', props.account)
      break
    case 'duplicate':
      emit('duplicate', props.account)
      break
    case 'reauth':
      emit('reauth', props.account)
      break
    case 'refresh-token':
      emit('refresh-token', props.account)
      break
    case 'recover-state':
      emit('recover-state', props.account)
      break
    case 'reset-quota':
      emit('reset-quota', props.account)
      break
    case 'set-privacy':
      emit('set-privacy', props.account)
      break
    case 'create-spark-shadow':
      emit('create-spark-shadow', props.account)
      break
  }
}

const canDuplicate = computed(() => {
  if (!props.account || props.account.parent_account_id != null) return false
  return ['apikey', 'upstream', 'bedrock', 'service_account'].includes(props.account.type)
})

const isRateLimited = computed(() => {
  if (props.account?.rate_limit_reset_at && new Date(props.account.rate_limit_reset_at) > new Date()) {
    return true
  }
  const modelLimits = (props.account?.extra as Record<string, unknown> | undefined)?.model_rate_limits as
    | Record<string, { rate_limit_reset_at: string }>
    | undefined
  if (modelLimits) {
    const now = new Date()
    return Object.values(modelLimits).some(info => new Date(info.rate_limit_reset_at) > now)
  }
  return false
})

const isOverloaded = computed(() => props.account?.overload_until && new Date(props.account.overload_until) > new Date())
const isTempUnschedulable = computed(
  () => props.account?.temp_unschedulable_until && new Date(props.account.temp_unschedulable_until) > new Date()
)
const hasRecoverableState = computed(() => {
  return (
    props.account?.status === 'error' ||
    Boolean(isRateLimited.value) ||
    Boolean(isOverloaded.value) ||
    Boolean(isTempUnschedulable.value)
  )
})

const isAntigravityOAuth = computed(() => props.account?.platform === 'antigravity' && props.account?.type === 'oauth')
const isOpenAIOAuth = computed(() => props.account?.platform === 'openai' && props.account?.type === 'oauth')
// 影子账号(链接型,持 parent_account_id)不持凭据、type 不可变,凭据/隐私类操作对其无效。
const isShadow = computed(() => props.account?.parent_account_id != null)
// A "parent" OpenAI OAuth account is one that is NOT itself a shadow (parent_account_id == null)
const isOpenAIOAuthParent = computed(() => isOpenAIOAuth.value && !isShadow.value)
const supportsPrivacy = computed(() => (isAntigravityOAuth.value || isOpenAIOAuth.value) && !isShadow.value)
const hasQuotaLimit = computed(() => {
  return (
    supportsAccountQuota(props.account?.type) &&
    ((props.account?.quota_limit ?? 0) > 0 ||
      (props.account?.quota_daily_limit ?? 0) > 0 ||
      (props.account?.quota_weekly_limit ?? 0) > 0)
  )
})

const handleWindowKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  setOpen(false)
  void nextTick(() => {
    triggerRef.value?.focus()
  })
}

watch(
  [isOpen, menuListRef],
  () => {
    if (isOpen.value && menuListRef.value && pendingFocusTarget.value) {
      void nextTick(flushPendingFocus)
    }
  },
  { flush: 'post' }
)

watch(
  isOpen,
  (visible) => {
    if (typeof window === 'undefined') return
    if (visible) {
      window.addEventListener('keydown', handleWindowKeydown)
    } else {
      window.removeEventListener('keydown', handleWindowKeydown)
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleWindowKeydown)
  }
})
</script>

<style>
.account-action-menu-dropdown {
  max-width: calc(100vw - 16px);
}

.account-action-menu-dropdown .arco-dropdown {
  min-width: 13rem;
  max-width: calc(100vw - 16px);
  padding: 4px;
  border-radius: 12px;
}

.account-action-menu-dropdown .arco-dropdown-list-wrapper {
  max-height: min(360px, calc(100vh - 24px)) !important;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.account-action-menu-dropdown .arco-dropdown-option {
  display: flex;
  align-items: center;
  gap: 8px;
  border-radius: 8px;
  padding: 6px 10px;
  font-size: 0.875rem;
  line-height: 1.4;
}

.account-action-menu-dropdown .arco-dropdown-option:focus-visible,
.account-action-menu-dropdown .arco-dropdown-option:focus {
  outline: none;
  background-color: var(--color-fill-2);
  box-shadow: inset 0 0 0 2px rgba(var(--primary-6), 0.35);
}

.account-action-menu-dropdown .arco-dropdown-option-icon {
  display: inline-flex;
  align-items: center;
  margin-right: 0;
}

.account-action-menu-dropdown .arco-dropdown-option-content {
  white-space: nowrap;
}
</style>
