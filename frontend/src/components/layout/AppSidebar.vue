<template>
  <WorkspaceBar
    v-if="horizontal"
    :items="isAdmin ? adminBarItems : workspaceItems"
    :admin="isAdmin"
    :tour-ids="tourIds"
    :site-name="siteName"
    :logo="settingsLoaded ? siteLogo || '/logo.svg' : ''"
    :is-active="isActive"
    :theme-action="themeAction"
    :dark="isDark"
    @theme="toggleTheme"
    @navigate="handleMenuItemClick"
  />
  <aside v-else
    id="app-navigation"
    class="chart-rail"
    :class="{ 'is-compact': sidebarCollapsed, 'is-open': mobileOpen }"
    :role="mobile ? 'dialog' : undefined"
    :aria-modal="mobileOpen || undefined"
    :aria-label="t('nav.primary')"
    :inert="(mobile && !mobileOpen) || undefined"
    @keydown.esc="handleEscape"
  >
    <div class="rail-mast">
      <router-link
        :to="homePath"
        class="rail-logo"
        :class="{ 'rail-wide': wideBrand }"
        @keydown.shift.tab.exact="wrapTab($event, '.theme-tool')"
        :aria-label="siteName || t('nav.dashboard')"
        :title="siteName"
        @click="handleMenuItemClick(homePath)"
      >
        <BrandWordmark v-if="wideBrand" :name="siteName" />
        <img v-else-if="settingsLoaded" :src="siteLogo || '/logo.svg'" alt="" class="h-full w-full object-contain" />
      </router-link>
      <div v-show="!sidebarCollapsed" class="sidebar-brand">
        <router-link
          v-if="!wideBrand"
          :to="homePath"
          class="block truncate font-semibold"
          :title="siteName"
          @click="handleMenuItemClick(homePath)"
        >{{ siteName }}</router-link>
        <VersionBadge :version="siteVersion" />
      </div>
      <button
        v-if="mobile"
        ref="dismissButton"
        type="button"
        class="rail-tool"
        :aria-label="t('common.close')"
        @click="closeMobile"
      >
        <Icon name="x" />
      </button>
    </div>

    <div v-if="sections.length" class="rail-controls">
      <div v-if="sections.length > 1 && !sidebarCollapsed" class="workspace-jumps">
        <button
          v-for="section in sections"
          :key="section.key"
          type="button"
          :aria-current="section.key === currentSection?.key ? 'location' : undefined"
          :title="t(section.key === 'admin' ? 'nav.jumpAdmin' : 'nav.jumpPersonal')"
          @click="jumpToSection(section.key)"
        >{{ section.title }} <span aria-hidden="true">↘</span></button>
      </div>
      <div class="finder">
        <button
          v-if="sidebarCollapsed"
          type="button"
          class="rail-tool"
          :aria-label="t('nav.findEntry')"
          :title="t('nav.findEntry')"
          @click="openSearch"
        >
          <Icon name="search" size="sm" />
        </button>
        <div v-else class="finder-input tide-halo">
          <Icon name="search" size="sm" aria-hidden="true" />
          <input
            ref="searchInput"
            v-model="query"
            :aria-label="t('nav.findEntry')"
            :placeholder="t('nav.findEntry')"
            aria-controls="navigation-results"
            autocomplete="off"
            @keydown.down="focusResult"
            @keydown.enter="focusResult"
          />
          <button v-if="query" type="button" :aria-label="t('common.clear')" @click="clearSearch">
            <Icon name="x" size="sm" />
          </button>
        </div>
        <button
          v-if="currentSection"
          type="button"
          class="rail-tool"
          :title="t('nav.locatePage')"
          :aria-label="t('nav.locatePage')"
          @click="jumpToSection(currentSection.key)"
        >
          <svg aria-hidden="true" class="rail-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7">
            <circle cx="12" cy="12" r="7.5" /><circle cx="12" cy="12" r="2" />
            <path d="M12 1v5m0 12v5M1 12h5m12 0h5" />
          </svg>
        </button>
      </div>
    </div>

    <nav id="navigation-results" ref="sidebarNavRef" class="sidebar-nav chart-nav" :aria-label="t('nav.primary')">
      <p v-if="searchTerm && !results.length" role="status" class="empty-results">{{ t('nav.noEntry') }}</p>
      <section
        v-for="section in results"
        :key="section.key"
        :data-workspace="section.key"
        class="chart-section"
        :class="{ 'is-admin': section.key === 'admin' }"
        :aria-label="section.title"
      >
        <div class="chart-heading tide-kicker">
          <svg aria-hidden="true" class="heading-mark" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6">
            <template v-if="section.key === 'admin'">
              <circle cx="12" cy="12" r="8" />
              <path d="M12 0v5m0 14v5M0 12h5m14 0h5M15 6l-1 8-7 3 3-7z" />
            </template>
            <path v-else d="M2 16q2.5-3 5 0t5 0 5 0 5 0M2 20q2.5-3 5 0t5 0 5 0 5 0M5 12h8V2zM16 6v6h4z" />
          </svg>
          <span class="rail-label">{{ section.title }}</span>
          <svg aria-hidden="true" class="soundings" viewBox="0 0 84 28" fill="none" stroke="currentColor">
            <path d="M0 23C30 23 14 5 47 10S65 4 80 2M8 27C32 25 21 11 45 15S71 8 84 7M29 27C41 11 54 29 76 17M6 12h8m-4-4v8" />
          </svg>
        </div>
        <template v-for="item in section.items" :key="item.path">
          <template v-if="item.children?.length">
            <div v-if="searchTerm" class="group-caption">{{ item.label }}</div>
            <button
              v-else
              type="button"
              class="rail-link"
              :class="{ 'is-current': isGroupActive(item) && !isGroupExpanded(item) }"
              :title="item.label"
              :aria-label="item.label"
              :aria-expanded="isGroupExpanded(item)"
              @click="handleGroupClick(item)"
            >
              <component :is="item.icon" class="rail-icon" aria-hidden="true" />
              <span class="rail-label">{{ item.label }}</span>
              <ChevronDownIcon class="rail-chevron" aria-hidden="true" />
            </button>
            <div v-if="searchTerm || isGroupExpanded(item)" class="rail-branch">
              <router-link
                v-for="child in item.children"
                :key="child.path"
                :to="child.path"
                :title="child.label"
                class="rail-link"
                :class="{ 'is-current': route.path === child.path }"
                @click="handleMenuItemClick(child.path)"
              >
                <component :is="child.icon" class="rail-icon" aria-hidden="true" />
                <span class="rail-label">{{ child.label }}</span>
              </router-link>
            </div>
          </template>
          <router-link
            v-else
            :id="tourIds[item.path]"
            :to="item.path"
            :title="item.label"
            :aria-label="item.label"
            class="rail-link"
            :aria-current="isActive(item.path) ? 'page' : undefined"
            :class="{ 'is-current': isActive(item.path) }"
            :data-tour="item.path === '/keys' ? 'sidebar-my-keys' : undefined"
            @click="handleMenuItemClick(item.path)"
          >
            <span v-if="item.iconSvg" class="rail-icon sidebar-svg-icon" aria-hidden="true" v-html="sanitizeSvg(item.iconSvg)"></span>
            <component v-else :is="item.icon || BookIcon" class="rail-icon" aria-hidden="true" />
            <span class="rail-label">{{ item.label }}</span>
          </router-link>
        </template>
      </section>
    </nav>

    <div class="rail-dock">
      <router-link
        to="/wiki"
        class="rail-link"
        :class="{ 'is-current': isActive('/wiki') }"
        :title="t('nav.wiki')"
        :aria-label="t('nav.wiki')"
        @click="handleMenuItemClick('/wiki')"
      >
        <BookIcon class="rail-icon" aria-hidden="true" />
        <span class="rail-label">{{ t('nav.wiki') }}</span>
      </router-link>
      <button
        type="button"
        class="rail-tool theme-tool"
        :title="themeAction"
        :aria-label="themeAction"
        @keydown.tab.exact="wrapTab($event, '.rail-logo')"
        @click="toggleTheme"
      >
        <SunIcon v-if="isDark" class="rail-icon" />
        <MoonIcon v-else class="rail-icon" />
      </button>
      <button
        v-if="!mobile"
        type="button"
        class="rail-tool"
        :title="collapseAction"
        :aria-label="collapseAction"
        :aria-expanded="!sidebarCollapsed"
        @click="toggleSidebar"
      >
        <ChevronDoubleRightIcon v-if="sidebarCollapsed" class="rail-icon" />
        <ChevronDoubleLeftIcon v-else class="rail-icon" />
      </button>
    </div>
  </aside>
  <transition name="scrim">
    <div v-if="mobileOpen" class="rail-scrim" aria-hidden="true" @click="closeMobile"></div>
  </transition>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAdminSettingsStore, useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import VersionBadge from '@/components/common/VersionBadge.vue'
import WorkspaceBar from './WorkspaceBar.vue'
import Icon from '@/components/icons/Icon.vue'
import BrandWordmark from '@/components/common/BrandWordmark.vue'
import { usesWordmark } from '@/utils/branding'
import { sanitizeSvg } from '@/utils/sanitize'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, makeSidebarFlag } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'

interface NavItem {
  path: string
  label: string
  icon: unknown
  iconSvg?: string
  hideInSimpleMode?: boolean
  children?: NavItem[]
  /**
   * When true, the parent item only toggles the expand/collapse state and
   * does NOT navigate to its `path`. The `path` is purely a stable key.
   */
  expandOnly?: boolean
  /**
   * 可选的功能开关 getter。返回 false 时菜单项被隐藏；返回 undefined/true 时显示。
   * 宽容策略（undefined → 显示）避免 public settings 未加载完成时菜单闪烁消失。
   * Getter 里访问的 reactive 来源（store / composable）会被 computed 自动追踪，
   * 开关切换时菜单自动更新。
   */
  featureFlag?: () => boolean | undefined
}

// applyFeatureFlags 递归过滤掉 featureFlag() === false 的节点（含子节点）。
// 使用 `!== false` 宽容语义：undefined（设置未加载）或 true 都视为显示。
function applyFeatureFlags(items: NavItem[]): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.featureFlag && item.featureFlag() === false) continue
    if (item.children) {
      out.push({ ...item, children: applyFeatureFlags(item.children) })
    } else {
      out.push(item)
    }
  }
  return out
}

const { t } = useI18n()

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const adminSettingsStore = useAdminSettingsStore()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

const props = defineProps<{ mobile: boolean; horizontal?: boolean }>()
const sidebarCollapsed = computed(() => !props.mobile && appStore.sidebarCollapsed)
const mobileOpen = computed(() => props.mobile && appStore.mobileOpen)
const dismissButton = ref<HTMLButtonElement | null>(null)
const collapseAction = computed(() => t(sidebarCollapsed.value ? 'nav.expand' : 'nav.collapse'))
const isAdmin = computed(() => authStore.isAdmin)
const sidebarNavRef = ref<HTMLElement | null>(null)
const isDark = ref(document.documentElement.classList.contains('dark'))
const themeAction = computed(() => t(isDark.value ? 'nav.lightMode' : 'nav.darkMode'))

const homePath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))

// Per-group expand/collapse overrides. A group with no entry follows the
// automatic behavior (expanded while the active route is one of its children);
// a chevron click records the user's choice, which wins over the automatic
// state so an active group can still be collapsed manually.
const groupExpandOverrides = ref<Map<string, boolean>>(new Map())

// Site settings from appStore (cached, no flicker)
const siteName = computed(() => appStore.siteName)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteVersion = computed(() => appStore.siteVersion)
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)
const wideBrand = computed(() => settingsLoaded.value && !sidebarCollapsed.value && usesWordmark(siteName.value, siteLogo.value))

// SVG Icon Components
const DashboardIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z'
        })
      ]
    )
}

const KeyIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15.75 5.25a3 3 0 013 3m3 0a6 6 0 01-7.029 5.912c-.563-.097-1.159.026-1.563.43L10.5 17.25H8.25v2.25H6v2.25H2.25v-2.818c0-.597.237-1.17.659-1.591l6.499-6.499c.404-.404.527-1 .43-1.563A6 6 0 1121.75 8.25z'
        })
      ]
    )
}

const BatchImageIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6.827 6.175A2.31 2.31 0 015.186 7.23c-.38.054-.757.112-1.134.175C2.999 7.58 2.25 8.507 2.25 9.574V18a2.25 2.25 0 002.25 2.25h15A2.25 2.25 0 0021.75 18V9.574c0-1.067-.75-1.994-1.802-2.169a47.865 47.865 0 00-1.134-.175 2.31 2.31 0 01-1.64-1.055l-.822-1.316a2.25 2.25 0 00-1.906-1.059H9.554a2.25 2.25 0 00-1.906 1.059l-.821 1.316z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M16.5 12.75a4.5 4.5 0 11-9 0 4.5 4.5 0 019 0zM18.75 10.5h.008v.008h-.008V10.5z'
        })
      ]
    )
}

const ChartIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M3 13.125C3 12.504 3.504 12 4.125 12h2.25c.621 0 1.125.504 1.125 1.125v6.75C7.5 20.496 6.996 21 6.375 21h-2.25A1.125 1.125 0 013 19.875v-6.75zM9.75 8.625c0-.621.504-1.125 1.125-1.125h2.25c.621 0 1.125.504 1.125 1.125v11.25c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V8.625zM16.5 4.125c0-.621.504-1.125 1.125-1.125h2.25C20.496 3 21 3.504 21 4.125v15.75c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 01-1.125-1.125V4.125z'
        })
      ]
    )
}

const TrophyIcon = {
  render: () => h(Icon, { name: 'trophy', size: 'md' })
}

const GiftIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M21 11.25v8.25a1.5 1.5 0 01-1.5 1.5H5.25a1.5 1.5 0 01-1.5-1.5v-8.25M12 4.875A2.625 2.625 0 109.375 7.5H12m0-2.625V7.5m0-2.625A2.625 2.625 0 1114.625 7.5H12m0 0V21m-8.625-9.75h18c.621 0 1.125-.504 1.125-1.125v-1.5c0-.621-.504-1.125-1.125-1.125h-18c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125z'
        })
      ]
    )
}

const UserIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15.75 6a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0zM4.501 20.118a7.5 7.5 0 0114.998 0A17.933 17.933 0 0112 21.75c-2.676 0-5.216-.584-7.499-1.632z'
        })
      ]
    )
}

const UsersIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15 19.128a9.38 9.38 0 002.625.372 9.337 9.337 0 004.121-.952 4.125 4.125 0 00-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 018.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0111.964-3.07M12 6.375a3.375 3.375 0 11-6.75 0 3.375 3.375 0 016.75 0zm8.25 2.25a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z'
        })
      ]
    )
}

const FolderIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M2.25 12.75V12A2.25 2.25 0 014.5 9.75h15A2.25 2.25 0 0121.75 12v.75m-8.69-6.44l-2.12-2.12a1.5 1.5 0 00-1.061-.44H4.5A2.25 2.25 0 002.25 6v12a2.25 2.25 0 002.25 2.25h15A2.25 2.25 0 0021.75 18V9a2.25 2.25 0 00-2.25-2.25h-5.379a1.5 1.5 0 01-1.06-.44z'
        })
      ]
    )
}

const ChannelIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6.429 9.75L2.25 12l4.179 2.25m0-4.5l5.571 3 5.571-3m-11.142 0L2.25 7.5 12 2.25l9.75 5.25-4.179 2.25m0 0l4.179 2.25L12 17.25 2.25 12m15.321-2.25l4.179 2.25L12 17.25l-9.75-5.25'
        })
      ]
    )
}

const CreditCardIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M2.25 8.25h19.5M2.25 9h19.5m-16.5 5.25h6m-6 2.25h3m-3.75 3h15a2.25 2.25 0 002.25-2.25V6.75A2.25 2.25 0 0019.5 4.5h-15a2.25 2.25 0 00-2.25 2.25v10.5A2.25 2.25 0 004.5 19.5z'
        })
      ]
    )
}

const RechargeSubscriptionIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'currentColor', viewBox: '0 0 1024 1024' },
      [
        h('path', {
          d: 'M512 992C247.3 992 32 776.7 32 512S247.3 32 512 32s480 215.3 480 480c0 84.4-22.2 167.4-64.2 240-8.9 15.3-28.4 20.6-43.7 11.7-15.3-8.8-20.5-28.4-11.7-43.7 36.4-62.9 55.6-134.8 55.6-208 0-229.4-186.6-416-416-416S96 282.6 96 512s186.6 416 416 416c17.7 0 32 14.3 32 32s-14.3 32-32 32z'
        }),
        h('path', {
          d: 'M640 512H384c-17.7 0-32-14.3-32-32s14.3-32 32-32h256c17.7 0 32 14.3 32 32s-14.3 32-32 32zM640 640H384c-17.7 0-32-14.3-32-32s14.3-32 32-32h256c17.7 0 32 14.3 32 32s-14.3 32-32 32z'
        }),
        h('path', {
          d: 'M512 480c-8.2 0-16.4-3.1-22.6-9.4l-128-128c-12.5-12.5-12.5-32.8 0-45.3s32.8-12.5 45.3 0l128 128c12.5 12.5 12.5 32.8 0 45.3-6.3 6.3-14.5 9.4-22.7 9.4z'
        }),
        h('path', {
          d: 'M512 480c-8.2 0-16.4-3.1-22.6-9.4-12.5-12.5-12.5-32.8 0-45.3l128-128c12.5-12.5 32.8-12.5 45.3 0s12.5 32.8 0 45.3l-128 128c-6.3 6.3-14.5 9.4-22.7 9.4z'
        }),
        h('path', {
          d: 'M512 736c-17.7 0-32-14.3-32-32V448c0-17.7 14.3-32 32-32s32 14.3 32 32v256c0 17.7-14.3 32-32 32zM896 992H512c-17.7 0-32-14.3-32-32s14.3-32 32-32h306.8l-73.4-73.4c-12.5-12.5-12.5-32.8 0-45.3s32.8-12.5 45.3 0l128 128c9.2 9.2 11.9 22.9 6.9 34.9S908.9 992 896 992z'
        })
      ]
    )
}

const GlobeIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-1.1-7.843-2.918m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A17.919 17.919 0 0112 16.5c-3.162 0-6.133-.815-8.716-2.247m0 0A9.015 9.015 0 013 12c0-1.605.42-3.113 1.157-4.418'
        })
      ]
    )
}

const ServerIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M5.25 14.25h13.5m-13.5 0a3 3 0 01-3-3m3 3a3 3 0 100 6h13.5a3 3 0 100-6m-16.5-3a3 3 0 013-3h13.5a3 3 0 013 3m-19.5 0a4.5 4.5 0 01.9-2.7L5.737 5.1a3.375 3.375 0 012.7-1.35h7.126c1.062 0 2.062.5 2.7 1.35l2.587 3.45a4.5 4.5 0 01.9 2.7m0 0a3 3 0 01-3 3m0 3h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008zm-3 6h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008z'
        })
      ]
    )
}

const PluginIcon = {
  render: () => h(Icon, { name: 'cube' })
}

const BookIcon = {
  render: () => h(Icon, { name: 'book' })
}

const MCPIcon = {
  render: () => h(Icon, { name: 'mcp' })
}

const BellIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M14.857 17.082a23.848 23.848 0 005.454-1.31A8.967 8.967 0 0118 9.75V9a6 6 0 10-12 0v.75a8.967 8.967 0 01-2.312 6.022c1.733.64 3.56 1.085 5.455 1.31m5.714 0a24.255 24.255 0 01-5.714 0m5.714 0a3 3 0 11-5.714 0'
        })
      ]
    )
}

const TicketIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M16.5 6v.75m0 3v.75m0 3v.75m0 3V18m-9-5.25h5.25M7.5 15h3M3.375 5.25c-.621 0-1.125.504-1.125 1.125v3.026a2.999 2.999 0 010 5.198v3.026c0 .621.504 1.125 1.125 1.125h17.25c.621 0 1.125-.504 1.125-1.125v-3.026a2.999 2.999 0 010-5.198V6.375c0-.621-.504-1.125-1.125-1.125H3.375z'
        })
      ]
    )
}

const CogIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.324.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.24-.438.613-.431.992a6.759 6.759 0 010 .255c-.007.378.138.75.43.99l1.005.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.57 6.57 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.28c-.09.543-.56.941-1.11.941h-2.594c-.55 0-1.02-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 01-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.24.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.99l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.087.22-.128.332-.183.582-.495.644-.869l.214-1.281z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M15 12a3 3 0 11-6 0 3 3 0 016 0z'
        })
      ]
    )
}

const SunIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M12 3v2.25m6.364.386l-1.591 1.591M21 12h-2.25m-.386 6.364l-1.591-1.591M12 18.75V21m-4.773-4.227l-1.591 1.591M5.25 12H3m4.227-4.773L5.636 5.636M15.75 12a3.75 3.75 0 11-7.5 0 3.75 3.75 0 017.5 0z'
        })
      ]
    )
}

const MoonIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M21.752 15.002A9.718 9.718 0 0118 15.75c-5.385 0-9.75-4.365-9.75-9.75 0-1.33.266-2.597.748-3.752A9.753 9.753 0 003 11.25C3 16.635 7.365 21 12.75 21a9.753 9.753 0 009.002-5.998z'
        })
      ]
    )
}

const ChevronDoubleLeftIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm18.75 4.5-7.5 7.5 7.5 7.5m-6-15L5.25 12l7.5 7.5'
        })
      ]
    )
}

const OrderIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9 12h3.75M9 15h3.75M9 18h3.75m3 .75H18a2.25 2.25 0 002.25-2.25V6.108c0-1.135-.845-2.098-1.976-2.192a48.424 48.424 0 00-1.123-.08m-5.801 0c-.065.21-.1.433-.1.664 0 .414.336.75.75.75h4.5a.75.75 0 00.75-.75 2.25 2.25 0 00-.1-.664m-5.8 0A2.251 2.251 0 0113.5 2.25H15a2.25 2.25 0 012.15 1.586m-5.8 0c-.376.023-.75.05-1.124.08C9.095 4.01 8.25 4.973 8.25 6.108V8.25m0 0H4.875c-.621 0-1.125.504-1.125 1.125v11.25c0 .621.504 1.125 1.125 1.125h9.75c.621 0 1.125-.504 1.125-1.125V9.375c0-.621-.504-1.125-1.125-1.125H8.25zM6.75 12h.008v.008H6.75V12zm0 3h.008v.008H6.75V15zm0 3h.008v.008H6.75V18z'
        })
      ]
    )
}

const OrderListIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M19.5 14.25v-2.625a3.375 3.375 0 00-3.375-3.375h-1.5A1.125 1.125 0 0113.5 7.125v-1.5a3.375 3.375 0 00-3.375-3.375H8.25m0 12.75h7.5m-7.5 3H12M10.5 2.25H5.625c-.621 0-1.125.504-1.125 1.125v17.25c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 00-9-9z'
        })
      ]
    )
}

const ChevronDoubleRightIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm5.25 4.5 7.5 7.5-7.5 7.5m6-15 7.5 7.5-7.5 7.5'
        })
      ]
    )
}

const SignalIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.348 14.651a3.75 3.75 0 010-5.303m5.304 0a3.75 3.75 0 010 5.303m-7.425 2.122a6.75 6.75 0 010-9.546m9.546 0a6.75 6.75 0 010 9.546M5.106 18.894c-3.808-3.807-3.808-9.98 0-13.788m13.788 0c3.808 3.807 3.808 9.98 0 13.788M12 12h.008v.008H12V12zm.375 0a.375.375 0 11-.75 0 .375.375 0 01.75 0z'
        })
      ]
    )
}

const ShieldIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.332 9-6.03 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285z'
        })
      ]
    )
}

const PriceTagIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M9.568 3H5.25A2.25 2.25 0 003 5.25v4.318c0 .597.237 1.17.659 1.591l9.581 9.581c.699.699 1.78.872 2.607.33a18.095 18.095 0 005.223-5.223c.542-.827.369-1.908-.33-2.607L11.16 3.66A2.25 2.25 0 009.568 3z'
        }),
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'M6 6h.008v.008H6V6z'
        })
      ]
    )
}

const ChevronDownIcon = {
  render: () =>
    h(
      'svg',
      { fill: 'none', viewBox: '0 0 24 24', stroke: 'currentColor', 'stroke-width': '1.5' },
      [
        h('path', {
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          d: 'm19.5 8.25-7.5 7.5-7.5-7.5'
        })
      ]
    )
}

// Public-settings flags go through the registry in utils/featureFlags.ts,
// which handles the opt-in vs opt-out fallback when settings haven't loaded
// yet. Admin-only flags (not in public settings) stay inline below.
const flagChannelMonitor = makeSidebarFlag(FeatureFlags.channelMonitor)
const flagPayment = makeSidebarFlag(FeatureFlags.payment)
const flagAvailableChannels = makeSidebarFlag(FeatureFlags.availableChannels)
const flagSubscription = makeSidebarFlag(FeatureFlags.subscription)

// 购买入口文案随站点计费模式切换：仅充值 → 「充值」，仅订阅 → 「订阅」，否则「充值/订阅」。
const purchaseNavLabel = computed(() => {
  switch (resolveSiteBillingMode(appStore.cachedPublicSettings)) {
    case 'recharge_only':
      return t('nav.recharge')
    case 'subscription_only':
      return t('nav.subscribe')
    default:
      return t('nav.buySubscription')
  }
})
const flagAffiliate = makeSidebarFlag(FeatureFlags.affiliate)
const flagRiskControl = makeSidebarFlag(FeatureFlags.riskControl)
const flagPluginManagement = makeSidebarFlag(FeatureFlags.pluginManagement)
const flagMCP = makeSidebarFlag(FeatureFlags.mcp)
const flagOpsMonitoring = () => adminSettingsStore.opsMonitoringEnabled
const flagAdminPayment = () => adminSettingsStore.paymentEnabled
const flagBatchImageAccess = () => canUseBatchImage.value

// 简易模式不显示管理员的个人区，两种布局仍使用相同的渠道入口和开关。
function channelNavItems(): NavItem[] {
  return [
    { path: '/available-channels', label: t('nav.availableChannels'), icon: ChannelIcon, featureFlag: flagAvailableChannels },
    { path: '/monitor', label: t('nav.channelStatus'), icon: SignalIcon, featureFlag: flagChannelMonitor },
  ]
}

// buildSelfNavItems 构造用户自己的导航项（用户端主菜单和管理员的"我的账户"子菜单共享这组声明）。
// withDashboard=true 时包含普通用户仪表盘。管理员个人区使用独立文案，避免与管理仪表盘混淆。
//
// 条目顺序：密钥 → 用量 → 可用渠道 → 渠道状态 → 订阅/支付 → 兑换/资料。
// 可用渠道紧挨渠道状态之上，让用户"先看自己能用什么、再看对应状态"。
function buildSelfNavItems(withDashboard: boolean, dashboardLabel = t('nav.dashboard')): NavItem[] {
  const items: NavItem[] = []
  if (withDashboard) {
    items.push({ path: '/dashboard', label: dashboardLabel, icon: DashboardIcon })
  }
  items.push(
    { path: '/keys', label: t('nav.apiKeys'), icon: KeyIcon },
    { path: '/batch-image', label: t('nav.batchImage'), icon: BatchImageIcon, hideInSimpleMode: true, featureFlag: flagBatchImageAccess },
    { path: '/usage', label: t('nav.usage'), icon: ChartIcon, hideInSimpleMode: true },
    { path: '/leaderboard', label: t('nav.tokenLeaderboard'), icon: TrophyIcon, hideInSimpleMode: true },
    { path: '/cards', label: t('rewards.hub'), icon: TicketIcon, hideInSimpleMode: true },
    ...channelNavItems(),
    { path: '/subscriptions', label: t('nav.mySubscriptions'), icon: CreditCardIcon, hideInSimpleMode: true, featureFlag: flagSubscription },
    { path: '/purchase', label: purchaseNavLabel.value, icon: RechargeSubscriptionIcon, hideInSimpleMode: true, featureFlag: flagPayment },
    { path: '/orders', label: t('nav.myOrders'), icon: OrderListIcon, hideInSimpleMode: true, featureFlag: flagPayment },

    { path: '/affiliate', label: t('nav.affiliate'), icon: UsersIcon, hideInSimpleMode: true, featureFlag: flagAffiliate },
    { path: '/profile', label: t('nav.profile'), icon: UserIcon },
    { path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon, featureFlag: flagMCP },
    ...customMenuItemsForUser.value.map((item): NavItem => ({
      path: `/custom/${item.id}`,
      label: item.label,
      icon: null,
      iconSvg: item.icon_svg,
    })),
  )
  return items
}

// finalizeNav 合并三重过滤：featureFlag 过滤 + simple 模式过滤。
function finalizeNav(items: NavItem[]): NavItem[] {
  const visible = applyFeatureFlags(items)
  return authStore.isSimpleMode ? visible.filter(item => !item.hideInSimpleMode) : visible
}

// User navigation items (for regular users)
const userNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(true)))
const flagModelPlaza = makeSidebarFlag(FeatureFlags.modelPlaza)
const workspaceItems = computed(() => [
  ...applyFeatureFlags([{ path: '/model-plaza', label: t('nav.modelPlaza'), icon: DashboardIcon, featureFlag: flagModelPlaza }]),
  ...userNavItems.value,
  { path: '/wiki', label: t('nav.wiki'), icon: BookIcon }
])

// Personal navigation items (for admin's "My Account" section, including the user dashboard).
// Admins access 可用渠道 from this section just like regular users — there is no
// separate admin entry, since the page is purely a user-facing view.
const personalNavItems = computed((): NavItem[] => finalizeNav(buildSelfNavItems(true, t('nav.personalDashboard'))))

// Custom menu items filtered by visibility
const customMenuItemsForUser = computed(() => {
  const items = appStore.cachedPublicSettings?.custom_menu_items ?? []
  return items
    .filter((item) => item.visibility === 'user')
    .sort((a, b) => a.sort_order - b.sort_order)
})

const customMenuItemsForAdmin = computed(() => {
  return adminSettingsStore.customMenuItems
    .filter((item) => item.visibility === 'admin')
    .sort((a, b) => a.sort_order - b.sort_order)
})

// Admin navigation items
const adminNavItems = computed((): NavItem[] => {
  const monitor: NavItem = {
    path: '/admin/channels/monitor', label: t('nav.channelMonitor'), icon: SignalIcon, featureFlag: flagChannelMonitor
  }
  const baseItems: NavItem[] = [
    { path: '/admin/dashboard', label: t('nav.dashboard'), icon: DashboardIcon },
    { path: '/admin/model-identity', label: t('nav.modelIdentity'), icon: ShieldIcon },
    { path: '/admin/ops', label: t('nav.ops'), icon: ChartIcon, featureFlag: flagOpsMonitoring },
    { path: '/admin/routing', label: t('admin.ops.routingMonitor.tab'), icon: SignalIcon, featureFlag: flagOpsMonitoring },
    { path: '/admin/users', label: t('nav.users'), icon: UsersIcon, hideInSimpleMode: true },
    { path: '/admin/groups', label: t('nav.groups'), icon: FolderIcon },
    {
      path: '/admin/channels',
      label: t('nav.channelManagement'),
      icon: ChannelIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      children: [
        { path: '/admin/channels/pricing', label: t('nav.channelPricing'), icon: PriceTagIcon },
        monitor,
      ],
    },
    // 「仅充值」站点连管理端的「订阅管理」入口也一并收起（路由本身不拦截）。
    { path: '/admin/subscriptions', label: t('nav.subscriptions'), icon: CreditCardIcon, hideInSimpleMode: true, featureFlag: flagSubscription },
    { path: '/admin/accounts', label: t('nav.accounts'), icon: GlobeIcon },
    { path: '/admin/plugins', label: t('nav.plugins'), icon: PluginIcon, featureFlag: flagPluginManagement },
    { path: '/admin/announcements', label: t('nav.announcements'), icon: BellIcon },
    { path: '/admin/proxies', label: t('nav.proxies'), icon: ServerIcon },
    {
      path: '/admin/security-audit',
      label: t('nav.securityAudit'),
      icon: ShieldIcon,
      expandOnly: true,
      featureFlag: flagRiskControl,
      children: [
        { path: '/admin/risk-control', label: t('nav.contentModeration'), icon: ShieldIcon },
        { path: '/admin/prompt-audit', label: t('nav.promptAudit'), icon: ShieldIcon },
      ],
    },
    { path: '/admin/redeem', label: t('nav.redeemCodes'), icon: TicketIcon, hideInSimpleMode: true },
    { path: '/admin/operating-ledger', label: t('nav.ledger'), icon: TicketIcon, hideInSimpleMode: true },
    { path: '/admin/promo-codes', label: t('nav.promoCodes'), icon: GiftIcon, hideInSimpleMode: true },
    { path: '/admin/incentives', label: t('incentives.settings'), icon: TrophyIcon, hideInSimpleMode: true },
    {path:'/admin/reward-cards',label:t('rewards.admin'),icon:TicketIcon,hideInSimpleMode:true},
    {
      path: '/admin/affiliates',
      label: t('nav.affiliateManagement'),
      icon: UsersIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      featureFlag: flagAffiliate,
      children: [
        { path: '/admin/affiliates/invites', label: t('nav.affiliateInviteRecords'), icon: UsersIcon },
        { path: '/admin/affiliates/rebates', label: t('nav.affiliateRebateRecords'), icon: OrderIcon },
        { path: '/admin/affiliates/transfers', label: t('nav.affiliateTransferRecords'), icon: CreditCardIcon },
      ],
    },
    {
      path: '/admin/orders',
      label: t('nav.orderManagement'),
      icon: OrderIcon,
      hideInSimpleMode: true,
      expandOnly: true,
      featureFlag: flagAdminPayment,
      children: [
        { path: '/admin/orders/dashboard', label: t('nav.paymentDashboard'), icon: ChartIcon },
        { path: '/admin/orders', label: t('nav.orderManagement'), icon: OrderIcon },
        { path: '/admin/orders/plans', label: t('nav.paymentPlans'), icon: CreditCardIcon },
      ],
    },
    { path: '/admin/usage', label: t('nav.usage'), icon: ChartIcon },
    { path: '/admin/audit-logs', label: t('nav.auditLogs'), icon: ShieldIcon, hideInSimpleMode: true }
  ]

  const visible = applyFeatureFlags(baseItems)

  // 简易模式保留监控配置，不展开渠道定价、订阅等完整管理菜单。
  if (authStore.isSimpleMode) {
    const filtered = visible.filter(item => !item.hideInSimpleMode)
    if (flagChannelMonitor()) filtered.push(monitor)
    filtered.push({ path: '/keys', label: t('nav.apiKeys'), icon: KeyIcon })
    filtered.push(...applyFeatureFlags(channelNavItems()))
    if (flagMCP()) filtered.push({ path: '/settings/mcp', label: t('mcp.title'), icon: MCPIcon })
    filtered.push({ path: '/admin/settings', label: t('nav.settings'), icon: CogIcon })
    for (const cm of customMenuItemsForAdmin.value) {
      filtered.push({ path: `/custom/${cm.id}`, label: cm.label, icon: null, iconSvg: cm.icon_svg })
    }
    return filtered
  }

  visible.push({ path: '/admin/settings', label: t('nav.settings'), icon: CogIcon })
  for (const cm of customMenuItemsForAdmin.value) {
    visible.push({ path: `/custom/${cm.id}`, label: cm.label, icon: null, iconSvg: cm.icon_svg })
  }
  return visible
})

const sections = computed(() => {
  if (!isAdmin.value) {
    return appStore.backendModeEnabled ? [] : [
      { key: 'user', title: t('nav.personalWorkspace'), items: userNavItems.value }
    ]
  }
  const workspaces = [{ key: 'admin', title: t('nav.adminWorkspace'), items: adminNavItems.value }]
  if (!authStore.isSimpleMode) {
    workspaces.push({ key: 'personal', title: t('nav.myAccount'), items: personalNavItems.value })
  }
  return workspaces
})

const searchInput = ref<HTMLInputElement | null>(null)
const query = ref('')
const searchTerm = computed(() => query.value.trim().toLowerCase())
const currentSection = computed(() => sections.value.find(section =>
  section.items.some(item => item.children ? isGroupActive(item) : isActive(item.path))
))
const adminBarItems = computed(() => {
  const entries = adminNavItems.value.flatMap(item => item.expandOnly ? item.children ?? [] : [item])
  const personal = authStore.isSimpleMode ? [] : personalNavItems.value
  const extras = appStore.backendModeEnabled ? [] : workspaceItems.value.filter(item => ['/model-plaza', '/wiki'].includes(item.path))
  return [...new Map([...entries, ...personal, ...extras].map(item => [item.path, item])).values()]
})

const results = computed(() => {
  if (!searchTerm.value) return sections.value
  const matches = (item: NavItem) => `${item.label} ${item.path}`.toLowerCase().includes(searchTerm.value)
  return sections.value.map(section => {
    const items: NavItem[] = []
    for (const item of section.items) {
      if (matches(item)) items.push(item)
      else if (item.children) {
        const children = item.children.filter(matches)
        if (children.length) items.push({ ...item, children })
      }
    }
    return { ...section, items }
  }).filter(section => section.items.length)
})

function revealCurrent() {
  if (searchTerm.value || (props.mobile && !mobileOpen.value)) return
  sidebarNavRef.value?.querySelector('.is-current')?.scrollIntoView?.({ block: 'nearest' })
}

async function jumpToSection(key: string) {
  query.value = ''
  if (sidebarCollapsed.value) toggleSidebar()
  const activeGroup = currentSection.value?.items.find(isGroupActive)
  if (activeGroup && currentSection.value?.key === key) groupExpandOverrides.value.set(activeGroup.path, true)
  await nextTick()
  const section = sidebarNavRef.value?.querySelector(`[data-workspace="${key}"]`)
  const target = section?.querySelector<HTMLElement>('.is-current') ?? section?.querySelector<HTMLElement>('.rail-link')
  target?.focus({ preventScroll: true })
  target?.scrollIntoView?.({ block: 'center' })
}

async function openSearch() {
  if (sidebarCollapsed.value) toggleSidebar()
  await nextTick()
  searchInput.value?.focus()
}

function clearSearch() {
  query.value = ''
  searchInput.value?.focus()
}

function focusResult(event: KeyboardEvent) {
  if (event.isComposing) return
  event.preventDefault()
  const links = sidebarNavRef.value?.querySelectorAll<HTMLAnchorElement>('a.rail-link')
  if (event.key === 'Enter' && searchTerm.value && links?.length === 1) links[0].click()
  else links?.[0]?.focus()
}

function handleEscape(event: KeyboardEvent) {
  if (event.isComposing) return
  if (query.value) clearSearch()
  else if (mobileOpen.value) closeMobile()
}

function wrapTab(event: KeyboardEvent, selector: string) {
  if (!mobileOpen.value) return
  event.preventDefault()
  sidebarNavRef.value?.parentElement?.querySelector<HTMLElement>(selector)?.focus()
}

const tourIds: Record<string, string> = {
  '/admin/groups': 'sidebar-group-manage',
  '/admin/accounts': 'sidebar-channel-manage',
  '/admin/redeem': 'sidebar-wallet'
}

watch(mobileOpen, (open) => {
  if (open) {
    dismissButton.value?.focus()
    revealCurrent()
  } else query.value = ''
}, { flush: 'post' })

watch(searchTerm, (term) => {
  if (term && sidebarNavRef.value) sidebarNavRef.value.scrollTop = 0
  else revealCurrent()
}, { flush: 'post' })

watch(() => route.path, () => {
  query.value = ''
  if (mobileOpen.value) closeMobile()
})

watch(() => props.horizontal, () => { query.value = '' })
watch([() => route.path, () => currentSection.value?.key, () => props.horizontal], revealCurrent, { flush: 'post' })

watch(sidebarCollapsed, (compact) => {
  if (compact) query.value = ''
  revealCurrent()
}, { flush: 'post' })

function toggleSidebar() {
  appStore.toggleSidebar()
}

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

function closeMobile() {
  appStore.setMobileOpen(false)
}

function handleMenuItemClick(itemPath: string) {
  query.value = ''
  if (mobileOpen.value) closeMobile()

  const selector = itemPath === '/keys' ? '[data-tour="sidebar-my-keys"]' :
    tourIds[itemPath] && `#${tourIds[itemPath]}`
  if (selector && onboardingStore.isCurrentStep(selector)) {
    onboardingStore.nextStep(500)
  }
}

function isActive(path: string): boolean {
  if (path === '/cards' && route.path === '/incentives') return true
  return route.path === path || route.path.startsWith(path + '/')
}

function isGroupActive(item: NavItem): boolean {
  if (!item.children) return false
  return item.children.some(child => route.path === child.path)
}

function isGroupExpanded(item: NavItem): boolean {
  if (sidebarCollapsed.value) return false
  const override = groupExpandOverrides.value.get(item.path)
  if (override !== undefined) return override
  return isGroupActive(item)
}

function toggleGroup(item: NavItem) {
  groupExpandOverrides.value.set(item.path, !isGroupExpanded(item))
}

function handleGroupClick(item: NavItem) {
  if (sidebarCollapsed.value) {
    toggleSidebar()
    groupExpandOverrides.value.set(item.path, true)
    return
  }
  if (item.expandOnly) {
    toggleGroup(item)
    return
  }
  // Push to path and ensure expanded
  if (route.path !== item.path) {
    router.push(item.path)
  }
  groupExpandOverrides.value.set(item.path, true)
}

// Initialize theme
const savedTheme = localStorage.getItem('theme')
if (
  savedTheme === 'dark' ||
  (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
) {
  isDark.value = true
  document.documentElement.classList.add('dark')
}

// Fetch admin settings (for feature-gated nav items like Ops).
watch(
  isAdmin,
  (v) => {
    if (v) {
      adminSettingsStore.fetch()
    }
  },
  { immediate: true }
)

onMounted(() => {
  if (mobileOpen.value) dismissButton.value?.focus()
  void refreshBatchImageAccess()
  if (isAdmin.value) {
    adminSettingsStore.fetch()
  }
  void nextTick(() => {
    if (appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
      sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
    }
    revealCurrent()
  })
})

onBeforeUnmount(() => {
  if (sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<style scoped>
.chart-rail {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 40;
  display: flex;
  flex-direction: column;
  width: var(--rail-width);
  background: var(--panel);
  border-right: 1px solid var(--line);
  color: var(--ink);
  transition: width .24s var(--ease-tide), transform .24s var(--ease-tide);
}

.rail-mast {
  display: flex;
  align-items: center;
  flex: none;
  height: 64px;
  gap: .75rem;
  padding: 0 1.125rem;
  border-bottom: 1px solid var(--line);
}

.rail-logo {
  flex: none;
  width: 36px;
  height: 36px;
  border-radius: var(--control-radius);
}

.rail-logo.rail-wide { display: flex; align-items: center; width: 62%; flex-shrink: 1; }
.sidebar-brand {
  min-width: 0;
  flex: 1;
}

.sidebar-brand :deep(button:first-child) {
  max-width: 100%;
}

.sidebar-brand :deep(button > .whitespace-nowrap) {
  overflow: hidden;
  text-overflow: ellipsis;
}

.sidebar-brand :deep(.absolute.left-0) {
  max-width: calc(100vw - 5rem);
  max-height: calc(100dvh - 76px);
  overflow-y: auto;
}

.rail-controls { padding: .625rem .75rem 0; }
.workspace-jumps, .finder, .finder-input { display: flex; align-items: center; gap: .25rem; }
.workspace-jumps { margin-bottom: .5rem; }
.workspace-jumps button {
  flex: 1 1 auto;
  min-height: 34px;
  color: var(--muted);
  border-bottom: 2px solid var(--line);
  font-size: .75rem;
  font-weight: 600;
}

.workspace-jumps button:hover { background: var(--well); }
.workspace-jumps [aria-current] { color: var(--link); border-color: currentColor; }

.finder-input {
  border: 1px solid var(--field-line);
  border-radius: var(--control-radius);
  padding-left: .625rem;
  min-width: 0;
  flex: 1;
  color: var(--muted);
}

.finder-input input {
  height: 36px;
  width: 100%;
  min-width: 0;
  color: var(--ink);
  background: transparent;
  padding: .375rem;
  font-size: .875rem;
}

.finder-input input::placeholder { color: var(--muted); }
.finder-input button { display: grid; place-items: center; flex: none; width: 36px; height: 36px; }
.empty-results, .group-caption { padding: .5rem .75rem; font-size: .8125rem; color: var(--muted); }
.is-compact .finder { flex-direction: column; }

.chart-nav {
  min-height: 0;
  padding: .5rem .75rem;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: var(--line) transparent;
  scroll-padding: .5rem;
}

.chart-section {
  --course: var(--link);
  --marker: 50%;
  padding-bottom: .5rem;
}

.chart-section.is-admin {
  --course: var(--ink);
  --marker: 1px;
}

.chart-section + .chart-section {
  border-top: 1px dashed var(--field-line);
}

.chart-heading {
  display: flex;
  align-items: center;
  gap: .55rem;
  height: 38px;
  padding: 0 .75rem;
  color: var(--course);
}

.heading-mark, .rail-icon {
  width: 19px;
  height: 19px;
  flex: none;
}

.soundings {
  height: 28px;
  width: 30%;
  margin-left: auto;
  color: var(--swell);
  opacity: .8;
}

.rail-link, .rail-tool {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 37px;
  border-radius: var(--control-radius);
  font-size: .875rem;
  font-weight: 500;
  color: var(--muted);
  transition: background-color .18s var(--ease-tide), color .18s var(--ease-tide);
}

.rail-link {
  width: 100%;
  gap: .75rem;
  margin-block: 2px;
  padding: .375rem .75rem;
  text-align: left;
}

.rail-tool {
  justify-content: center;
  flex: none;
  width: 40px;
  height: 40px;
}

.rail-link:hover, .rail-tool:hover {
  background: var(--well);
  color: var(--ink);
}

.rail-link.is-current {
  font-weight: 650;
  color: var(--course, var(--link));
  background: var(--well);
  background: color-mix(in srgb, var(--swell) 18%, var(--panel));
}

.is-admin .rail-link.is-current {
  color: white;
  background: var(--ocean);
}

.rail-link.is-current::after {
  content: '';
  width: 7px;
  height: 7px;
  border-radius: var(--marker, 50%);
  background: currentColor;
  margin-left: auto;
  flex: none;
  transform: rotate(45deg);
  animation: plot .25s var(--ease-tide);
}

@keyframes plot {
  from { opacity: 0; transform: translateX(-6px) rotate(0); }
}

.rail-label {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.rail-chevron {
  width: 16px;
  flex: none;
  margin-left: auto;
  transition: transform .2s var(--ease-tide);
}

[aria-expanded='true'] .rail-chevron { transform: rotate(180deg); }
.rail-link.is-current .rail-chevron { order: 1; margin-left: 0; }

.rail-branch {
  margin-left: 21px;
  padding-left: .5rem;
  border-left: 1px dashed var(--field-line);
}

.rail-branch .rail-link { min-height: 34px; gap: .5rem; font-size: .8125rem; }
.rail-branch .rail-icon { width: 16px; height: 16px; }

.rail-dock {
  display: flex;
  align-items: center;
  flex: none;
  gap: .25rem;
  padding: .5rem .75rem max(.5rem, env(safe-area-inset-bottom));
  border-top: 1px solid var(--line);
}

.rail-dock .rail-link { min-width: 0; flex: 1; }
.is-compact .rail-dock { flex-direction: column; }
.is-compact .rail-label, .is-compact .soundings, .is-compact .rail-chevron { display: none; }
.is-compact :is(.rail-mast, .rail-link, .chart-heading) { justify-content: center; padding-inline: 0; }
.is-compact .rail-link.is-current::after { position: absolute; right: 3px; width: 5px; height: 5px; }

.rail-scrim {
  position: fixed;
  inset: 0;
  z-index: 39;
  background: rgb(8 29 47 / 50%);
}

.scrim-enter-active, .scrim-leave-active { transition: opacity .2s var(--ease-tide); }
.scrim-enter-from, .scrim-leave-to { opacity: 0; }

@media (max-width: 1023.98px) {
  .chart-rail { width: min(20rem, 100vw - 3rem); transform: translateX(-100%); }
  .chart-rail.is-open { transform: translateX(0); }
  .rail-link, .rail-branch .rail-link, .rail-tool { min-height: 44px; }
  .rail-tool { width: 44px; }
  .workspace-jumps button { min-height: 44px; }
  .finder-input input { font-size: 1rem; height: 42px; }
  .finder-input button { width: 44px; height: 42px; }
  .rail-label { white-space: normal; overflow-wrap: anywhere; }
}

@media (max-height: 480px) {
  .rail-mast { height: 52px; }
  .rail-controls, .rail-dock { padding-block: .125rem; }
  .workspace-jumps { margin-bottom: .125rem; }
  .is-compact .rail-tool, .is-compact .rail-link { height: 34px; min-height: 34px; }
}

/* Custom SVG icon in sidebar: constrain size without overriding uploaded SVG colors */
.sidebar-svg-icon {
  color: currentColor;
}

.sidebar-svg-icon :deep(svg) {
  display: block;
  width: 1.25rem;
  height: 1.25rem;
}
</style>
