<template>
  <header class="chart-bar" :class="{ 'admin-bar': inAdminWorkspace, 'below-nav': horizontal }">
    <button
      ref="menuButton"
      type="button"
      class="menu-trigger lg:hidden"
      :aria-label="t('common.toggleMenu')"
      aria-controls="app-navigation"
      :aria-expanded="appStore.mobileOpen"
      @click="toggleMobileSidebar"
    >
      <Icon name="menu" size="md" />
    </button>
    <div class="page-bearing">
      <svg aria-hidden="true" class="bearing" viewBox="0 0 40 40" fill="none" stroke="currentColor" stroke-width="1.5">
        <circle cx="20" cy="20" r="15" stroke-dasharray="1 3.71" />
        <path d="M20 1v6m0 26v6M1 20h6m26 0h6" />
        <path d="M20 9l7 19-7-4-7 4z" :transform="inAdminWorkspace ? undefined : 'rotate(35 20 20)'" fill="currentColor" />
      </svg>
      <div class="min-w-0">
        <h1 class="truncate font-semibold" :title="pageTitle">{{ pageTitle }}</h1>
        <p v-if="pageDescription" class="hidden truncate text-xs lg:block" :title="pageDescription">
          {{ pageDescription }}
        </p>
      </div>
    </div>

    <div class="bar-actions">
      <ReducedMotionSwitch />
      <button v-if="canSwitchNavigation" type="button" class="bar-link hidden lg:flex"
        :title="t(horizontal ? 'admin.workbench.switchRail' : 'admin.workbench.switchBar')"
        :aria-label="t(horizontal ? 'admin.workbench.switchRail' : 'admin.workbench.switchBar')" @click="$emit('toggleNavigation')">
        <Icon :name="horizontal ? 'menu' : 'grid'" size="sm" />
      </button>
      <AnnouncementBell v-if="user" class="bar-bell" />
      <a
        v-if="docUrl"
        :href="docUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="bar-link hidden sm:flex"
        :aria-label="t('nav.docs')"
        :title="t('nav.docs')"
      >
        <Icon name="book" size="sm" />
        <span class="hidden xl:inline">{{ t('nav.docs') }}</span>
      </a>
      <router-link
        v-if="user && modelPlazaEnabled && !horizontal"
        :to="{ path: '/model-plaza', query: { embedded: '1' } }"
        :title="t('nav.modelPlaza')"
        :aria-label="t('nav.modelPlaza')"
        class="bar-link plaza-shortcut flex"
      >
        <Icon name="grid" size="sm" />
        <span class="hidden xl:inline">{{ t('nav.modelPlaza') }}</span>
      </router-link>
      <LocaleSwitcher class="bar-locale" />
      <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled" class="bar-subscriptions" />

      <div
        v-if="user"
        class="balance-wrap relative hidden sm:block"
        @mouseenter="balanceHover = true"
        @mouseleave="balanceHover = false"
        @focusout="hideBalance"
        @keydown.esc="hideBalance"
      >
        <button
          type="button"
          class="balance-trigger tide-number"
          :aria-expanded="balanceOpen"
          aria-controls="balance-detail"
          @click="balancePinned = !balancePinned; balanceHover = false"
        >
          <span class="balance-line">
            <span class="balance-caption">{{ balanceAvailableText }}</span>
            <strong>{{ formatHeaderMoney(availableBalance) }}</strong>
          </span>
          <span v-if="frozenBalance > 0" class="frozen truncate">{{ balanceFrozenLabel }}</span>
        </button>
        <dl v-show="balanceOpen" id="balance-detail" class="bar-panel balance-list tide-number">
          <div v-for="entry in balances" :key="entry.label">
            <dt>{{ entry.label }}</dt>
            <dd :class="{ frozen: entry.frozen }">{{ formatHeaderMoney(entry.amount) }}</dd>
          </div>
        </dl>
      </div>

      <div
        v-if="user"
        ref="dropdownRef"
        class="relative"
        @keydown.esc.stop="dismissDropdown"
        @focusout="onAccountFocusOut"
      >
        <button
          ref="accountButton"
          type="button"
          class="account-trigger"
          :aria-label="t('common.userMenu')"
          :aria-expanded="dropdownOpen"
          aria-controls="account-panel"
          @click="toggleDropdown"
        >
          <span class="avatar">
            <img v-if="avatarUrl" :src="avatarUrl" :alt="displayName" class="h-full w-full object-cover" />
            <span v-else>{{ userInitials }}</span>
          </span>
          <span class="hidden min-w-0 text-left xl:block">
            <span class="block truncate text-sm font-medium">{{ displayName }}</span>
            <span class="role block truncate text-xs">{{ t('admin.users.roles.' + user.role) }}</span>
          </span>
          <Icon name="chevronDown" size="sm" class="hidden shrink-0 xl:block" />
        </button>
        <transition name="dropdown">
          <div v-if="dropdownOpen" id="account-panel" class="bar-panel account-panel">
            <div class="identity">
              <div class="text-sm font-semibold">{{ displayName }}</div>
              <div class="role text-xs">{{ user.email }}</div>
            </div>
            <dl class="balance-list tide-number sm:hidden">
              <div v-for="entry in balances" :key="entry.label">
                <dt>{{ entry.label }}</dt>
                <dd :class="{ frozen: entry.frozen }">{{ formatHeaderMoney(entry.amount) }}</dd>
              </div>
            </dl>

            <div class="py-1">
              <router-link to="/profile" @click="closeDropdown" class="dropdown-item">
                <Icon name="user" size="sm" />
                {{ t('nav.profile') }}
              </router-link>

              <router-link to="/keys" @click="closeDropdown" class="dropdown-item">
                <Icon name="key" size="sm" />
                {{ t('nav.apiKeys') }}
              </router-link>

              <router-link v-if="user && modelPlazaEnabled && !horizontal"
                :to="{ path: '/model-plaza', query: { embedded: '1' } }"
                class="dropdown-item compact-plaza" @click="closeDropdown">
                <Icon name="grid" size="sm" />
                {{ t('nav.modelPlaza') }}
              </router-link>

              <SmokeToggle class="dropdown-item w-full" />

              <a
                v-if="authStore.isAdmin"
                href="https://github.com/Wei-Shaw/sub2api"
                target="_blank"
                rel="noopener noreferrer"
                @click="closeDropdown"
                class="dropdown-item"
              >
                <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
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
              class="border-t border-gray-100 px-4 py-2.5 dark:border-dark-700"
            >
              <div class="flex items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
                <svg
                  class="h-3.5 w-3.5 flex-shrink-0"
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
                <span class="font-medium text-gray-700 dark:text-gray-300">{{
                  contactInfo
                }}</span>
              </div>
            </div>

            <div v-if="showOnboardingButton" class="border-t border-gray-100 py-1 dark:border-dark-700">
              <button type="button" @click="handleReplayGuide" class="dropdown-item w-full">
                <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                  <path
                    d="M12 2a10 10 0 100 20 10 10 0 000-20zm0 14a1 1 0 110 2 1 1 0 010-2zm1.07-7.75c0-.6-.49-1.25-1.32-1.25-.7 0-1.22.4-1.43 1.02a1 1 0 11-1.9-.62A3.41 3.41 0 0111.8 5c2.02 0 3.25 1.4 3.25 2.9 0 2-1.83 2.55-2.43 3.12-.43.4-.47.75-.47 1.23a1 1 0 01-2 0c0-1 .16-1.82 1.1-2.7.69-.64 1.82-1.05 1.82-2.06z"
                  />
                </svg>
                {{ $t('onboarding.restartTour') }}
              </button>
            </div>

            <div class="border-t border-gray-100 py-1 dark:border-dark-700">
              <button
                type="button"
                @click="handleLogout"
                class="dropdown-item w-full text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
              >
                <svg
                  class="h-4 w-4"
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
  </header>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SmokeToggle from '@/components/common/SmokeToggle.vue'
import ReducedMotionSwitch from './ReducedMotionSwitch.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'

defineProps<{ horizontal?: boolean; canSwitchNavigation?: boolean }>()
defineEmits<{ toggleNavigation: [] }>()
const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const onboardingStore = useOnboardingStore()

const user = computed(() => authStore.user)
const inAdminWorkspace = computed(() => authStore.isAdmin && (
  route.meta.requiresAdmin || (route.name === 'CustomPage' && adminSettingsStore.customMenuItems.some(
    item => item.id === route.params.id && item.visibility === 'admin'
  ))
))
const menuButton = ref<HTMLButtonElement | null>(null)
const accountButton = ref<HTMLButtonElement | null>(null)
const balanceHover = ref(false)
const balancePinned = ref(false)
const balanceOpen = computed(() => balanceHover.value || balancePinned.value)

defineExpose({ focusMenu: () => menuButton.value?.focus() })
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
const balances = computed(() => [
  { label: balanceAvailableText.value, amount: availableBalance.value },
  { label: balanceFrozenText.value, amount: frozenBalance.value, frozen: frozenBalance.value > 0 },
  { label: balanceTotalText.value, amount: totalBalance.value }
])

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

function hideBalance() {
  balanceHover.value = false
  balancePinned.value = false
}

function dismissDropdown() {
  closeDropdown()
  accountButton.value?.focus()
}

function onAccountFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !dropdownRef.value?.contains(event.relatedTarget)) {
    closeDropdown()
  }
}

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
.chart-bar.below-nav { position: relative; }
.chart-bar {
  position: sticky;
  top: 0;
  z-index: 30;
  display: flex;
  align-items: center;
  gap: .75rem;
  height: 64px;
  box-sizing: border-box;
  padding-inline: var(--panel-space);
  background: var(--panel);
  color: var(--ink);
  border-bottom: 1px solid var(--line);
}

.page-bearing, .bar-actions, .account-trigger, .balance-line {
  display: flex;
  align-items: center;
  gap: .625rem;
}

.page-bearing { min-width: 0; flex: 1; }
.page-bearing h1 { font-size: 1.075rem; }
.page-bearing p, .role, .balance-caption, .balance-list dt { color: var(--muted); }
.bearing { width: 34px; flex: none; color: var(--link); }
.admin-bar .bearing { color: var(--ink); }
.admin-bar .avatar { border-radius: var(--control-radius); background: var(--ink); color: var(--panel); }

.bar-actions { gap: .25rem; flex: none; }
.account-panel .compact-plaza { display: none; }
.bar-link, .menu-trigger, .account-trigger, .balance-trigger,
.bar-actions :deep(.bar-bell > button), .bar-actions :deep(.bar-locale > button),
.bar-actions :deep(.bar-subscriptions > button) {
  min-width: 40px;
  min-height: 40px;
  padding: .375rem;
  justify-content: center;
  align-items: center;
  border-radius: var(--control-radius);
  transition: background-color .18s var(--ease-tide);
}

.bar-link, .menu-trigger {
  gap: .375rem;
  font-size: .875rem;
  color: var(--muted);
}

.bar-link:hover, .menu-trigger:hover, .account-trigger:hover,
.account-trigger[aria-expanded='true'], .bar-actions :deep(.bar-subscriptions > button) {
  background: var(--well);
  color: var(--link);
}

.bar-actions :deep(.bar-subscriptions > button :is(svg, span)) { color: var(--link); }
.bar-actions :deep(.bar-subscriptions > .absolute) {
  max-height: calc(100dvh - 76px);
  overflow-y: auto;
}

.account-trigger { max-width: 11rem; }
.avatar {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  background: var(--foam);
  color: #162f43;
  font-size: .875rem;
  font-weight: 650;
}

.balance-trigger {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  max-width: 18vw;
  padding-inline: .625rem;
  background: var(--well);
  color: var(--link);
  font-size: .75rem;
  line-height: 1.125rem;
}

.balance-line { justify-content: space-between; }
.balance-line strong { overflow: hidden; text-overflow: ellipsis; font-size: .875rem; }
.frozen { color: #89500d; }
.dark .frozen { color: #f2cf93; }

.bar-panel {
  position: absolute;
  right: 0;
  top: calc(100% + .5rem);
  z-index: 50;
  width: min(18rem, 100vw - 1.5rem);
  border: 1px solid var(--line);
  border-radius: var(--panel-radius);
  background: var(--panel);
  box-shadow: var(--panel-shadow), 0 12px 28px rgb(10 34 48 / 12%);
  overflow-wrap: anywhere;
}

.account-panel {
  max-height: calc(100vh - 76px);
  max-height: calc(100dvh - 76px - env(safe-area-inset-bottom));
  padding: .375rem;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.identity, .balance-list { padding: .75rem; }
.identity { border-bottom: 1px solid var(--line); }
.balance-list { font-size: .8125rem; }
.balance-list div { display: flex; justify-content: space-between; gap: .75rem; }
.balance-list div + div { margin-top: .375rem; }
.balance-list div:last-child { border-top: 1px dashed var(--line); padding-top: .375rem; }
.balance-list dd { text-align: right; font-weight: 600; }
.account-panel .dropdown-item { min-height: 40px; border-radius: var(--control-radius); }
.account-panel .dropdown-item:not(.text-red-600) { color: var(--ink); }
.account-panel .dropdown-item:not(.text-red-600):hover { background: var(--well); }

.dropdown-enter-active, .dropdown-leave-active {
  transition: opacity .16s var(--ease-tide), transform .16s var(--ease-tide);
}
.dropdown-enter-from, .dropdown-leave-to { opacity: 0; transform: translateY(-5px); }

@media (max-width: 1279.98px) {
  .balance-caption { position: absolute; clip-path: inset(50%); }
  .balance-line { justify-content: center; }
}

@media (max-width: 1023.98px) {
  .chart-bar { padding-inline: .5rem; gap: .25rem; }
  .menu-trigger { display: flex; flex: none; }
  .bearing { display: none; }
  .page-bearing h1 { font-size: .9375rem; }
  .bar-actions { gap: 0; }
  .menu-trigger, .bar-link, .account-trigger, .balance-trigger, .account-panel .dropdown-item,
  .bar-actions :deep(.bar-bell > button), .bar-actions :deep(.bar-locale > button),
  .bar-actions :deep(.bar-subscriptions > button) { min-height: 44px; min-width: 44px; }
  .bar-actions :deep(.bar-subscriptions > .absolute) {
    position: fixed;
    top: 60px;
    right: .5rem;
    max-width: calc(100vw - 1rem);
  }
}

@media (max-width: 639.98px) {
  .chart-bar { padding-inline: .25rem; gap: 0; }
  .bar-actions :deep(.bar-locale > button > svg),
  .bar-actions :deep(.bar-subscriptions > button > div > div) { display: none; }
  .bar-actions :deep(.bar-subscriptions > button) { gap: .25rem; padding-inline: .25rem; }
}
@media (max-width: 399.98px) {
  .plaza-shortcut { display: none; }
  .account-panel .compact-plaza { display: flex; }
}
@media (max-width: 339.98px) {
  .chart-bar { padding-inline: 0; }
  .page-bearing h1 { font-size: .875rem; }
}
</style>
