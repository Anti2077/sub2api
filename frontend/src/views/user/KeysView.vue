<template>
  <AppLayout>
    <TablePageLayout v-tide-results="loading || listFailed ? null : apiKeys" class="key-page">
      <template #filters>
        <AccessDeck :title="t('keys.title')" :count="loading || listFailed ? '—' : pagination.total" :busy="loading">
          <template #actions>
            <button @click="showCreateModal = true" class="btn btn-primary mr-auto" data-tour="keys-create-btn">
              <Icon name="plus" size="md" class="mr-2" />
              {{ t('keys.createKey') }}
            </button>
            <button
              @click="loadApiKeys"
              :disabled="loading"
              class="btn btn-secondary"
              :aria-label="t('common.refresh')"
              :title="t('common.refresh')"
            >
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <div class="relative" ref="columnDropdownRef" @keydown.esc.stop="closeColumns">
              <button
                ref="columnTrigger"
                :aria-label="t('keys.columnSettings')"
                :aria-expanded="showColumnDropdown"
                @click="showColumnDropdown = !showColumnDropdown"
                class="btn btn-secondary px-2 md:px-3"
                :title="t('keys.columnSettings')"
              >
                <svg class="h-4 w-4 md:mr-1.5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M9 4.5v15m6-15v15m-10.875 0h15.75c.621 0 1.125-.504 1.125-1.125V5.625c0-.621-.504-1.125-1.125-1.125H4.125C3.504 4.5 3 5.004 3 5.625v12.75c0 .621.504 1.125 1.125 1.125z" />
                </svg>
                <span class="hidden md:inline">{{ t('keys.columnSettings') }}</span>
              </button>
              <div
                v-if="showColumnDropdown"
                class="column-list absolute right-0 top-full z-50 mt-2 w-48 overflow-y-auto py-1"
              >
                <button
                  v-for="col in toggleableColumns"
                  :key="col.key"
                  :aria-pressed="isColumnVisible(col.key)"
                  @click="toggleColumn(col.key)"
                  class="flex w-full items-center justify-between px-4 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
                >
                  <span>{{ col.label }}</span>
                  <Icon
                    v-if="isColumnVisible(col.key)"
                    name="check"
                    size="sm"
                    class="text-primary-500"
                    :stroke-width="2"
                  />
                </button>
              </div>
            </div>
          </template>
          <div class="key-filters">
            <label class="col-span-2 min-w-0 sm:col-span-1">
              <span class="sr-only">{{ t('keys.searchPlaceholder') }}</span>
              <SearchInput v-model="filterSearch" :placeholder="t('keys.searchPlaceholder')" @search="onFilterChange" />
            </label>
            <Select
              :model-value="filterGroupId"
              :aria-label="t('keys.groupLabel')"
              :options="groupFilterOptions"
              @update:model-value="onGroupFilterChange"
            />
            <Select
              :model-value="filterStatus"
              :aria-label="t('common.status')"
              :options="statusFilterOptions"
              @update:model-value="onStatusFilterChange"
            />
            <button v-if="hasFilters" type="button" class="btn btn-secondary col-span-2 sm:col-span-1" @click="clearFilters">
              {{ t('common.reset') }}
            </button>
          </div>
          <EndpointPopover
            v-if="publicSettings?.api_base_url || (publicSettings?.custom_endpoints?.length ?? 0) > 0"
            :api-base-url="publicSettings?.api_base_url || ''"
            :custom-endpoints="publicSettings?.custom_endpoints || []"
          />
          <p v-if="listFailed" class="text-sm text-red-700 dark:text-red-300" role="alert">{{ t('keys.failedToLoad') }}</p>
          <div v-if="selectedIds.length" class="selection-strip flex flex-wrap items-center gap-2 text-sm">
            <span role="status" class="tide-number mr-auto">
              {{ t('keys.bulkEdit.selectedCount', { count: selectedIds.length }) }}
            </span>
            <button
              class="btn btn-primary btn-sm"
              :disabled="loading"
              data-test="bulk-edit-keys"
              @click="showBulkEditModal = true"
            >
              {{ t('keys.bulkEdit.title') }}
            </button>
            <button class="btn btn-secondary btn-sm" @click="selectedIds = []">
              {{ t('keys.bulkEdit.clearSelection') }}
            </button>
          </div>
        </AccessDeck>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="apiKeys"
          :loading="loading"
          selectable
          row-key="id"
          :selected-keys="selectedIds"
          :selection-label="(key: ApiKey) => t('keys.bulkEdit.selectKey', { name: key.name })"
          @update:selected-keys="handleSelectionChange"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          @sort="handleSort"
        >
          <template #cell-id="{ value }">
            <span class="font-mono text-xs text-gray-500 dark:text-gray-400">#{{ value }}</span>
          </template>

          <template #cell-key="{ value, row }">
            <div class="flex items-center gap-2">
              <code class="key-mask tide-number text-xs">
                {{ maskApiKey(value) }}
              </code>
              <span v-if="failedKeyId === row.id" role="status" class="whitespace-normal break-words text-xs text-red-700 dark:text-red-300">{{ t('common.copyFailed') }}</span>
              <button
                type="button"
                @click="copy(value, row.id, t('keys.copied'))"
                class="tide-copy rounded-lg p-2 text-gray-500 transition-colors hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-700"
                :class="{ 'is-copied': copiedKeyId === row.id }"
                :aria-label="copiedKeyId === row.id ? t('keys.copied') : t('keys.copyToClipboard')"
                :title="copiedKeyId === row.id ? t('keys.copied') : t('keys.copyToClipboard')"
              >
                <Icon
                  v-if="copiedKeyId === row.id"
                  name="check"
                  size="sm"
                  :stroke-width="2"
                />
                <Icon v-else name="clipboard" size="sm" />
              </button>
            </div>
          </template>

          <template #cell-name="{ value, row }">
            <div class="flex items-center gap-1.5">
              <span class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
              <Icon
                v-if="row.ip_whitelist?.length > 0 || row.ip_blacklist?.length > 0"
                name="shield"
                size="sm"
                class="text-blue-500"
                :title="t('keys.ipRestrictionEnabled')"
              />
            </div>
          </template>

          <template #cell-group="{ row }">
            <div class="group/dropdown relative">
              <button
                :ref="(el) => setGroupButtonRef(row.id, el)"
                :aria-expanded="(row.group_ids?.length ?? 0) > 1 ? undefined : groupSelectorKeyId === row.id"
                @click="openGroupSelector(row)"
                class="-mx-2 -my-1 flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1 transition-all duration-200 hover:bg-gray-100 dark:hover:bg-dark-700"
                :title="t('keys.clickToChangeGroup')"
              >
                <span v-if="row.group_ids?.length > 1" class="flex min-w-0 flex-col items-start gap-1.5 text-left">
                  <span class="text-xs font-medium text-gray-600 dark:text-gray-300">{{ t('keys.aggregate.count', { count: row.group_ids.length }) }}</span>
                  <span class="flex max-w-80 flex-wrap gap-1">
                    <GroupBadge
                      v-for="group in getKeyDisplayGroups(row)"
                      :key="group.id"
                      :name="group.name" :media-type="group.mediaType"
                      :platform="group.platform"
                      :show-rate="false"
                      :truncate="false"
                      class="max-w-full"
                    />
                  </span>
                </span>
                <GroupBadge
                  v-else-if="row.group"
                  :name="groupLabel(row.group)" :media-type="kindOf(row.group)"
                  :platform="row.group.platform"
                  :subscription-type="row.group.subscription_type"
                  :rate-multiplier="row.group.rate_multiplier"
                  :user-rate-multiplier="userGroupRates[row.group.id]"
                  :peak-rate-enabled="row.group.peak_rate_enabled"
                  :peak-start="row.group.peak_start"
                  :peak-end="row.group.peak_end"
                  :peak-rate-multiplier="row.group.peak_rate_multiplier"
                />
                <span v-else class="text-sm text-gray-400 dark:text-dark-500">{{
                  t('keys.noGroup')
                }}</span>
                <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('keys.selectGroup') }}</span>
                <svg
                  class="h-3.5 w-3.5 text-gray-400 opacity-60 transition-opacity group-hover/dropdown:opacity-100"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                  stroke-width="2"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    d="M8.25 15L12 18.75 15.75 15m-7.5-6L12 5.25 15.75 9"
                  />
                </svg>
              </button>
            </div>
          </template>

          <template #cell-current_concurrency="{ value }">
            <span
              :class="[
                'inline-flex min-w-8 items-center justify-center rounded px-2 py-1 text-sm font-semibold tabular-nums',
                (value ?? 0) > 0
                  ? 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200 dark:bg-emerald-900/25 dark:text-emerald-300 dark:ring-emerald-800'
                  : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-dark-400'
              ]"
            >
              {{ value ?? 0 }}
            </span>
          </template>

          <template #cell-usage="{ row }">
            <div class="tide-number text-sm">
              <RouterLink
                v-if="!authStore.isSimpleMode"
                :to="{ name: 'Usage', query: { api_key_id: row.id } }"
                class="tide-drill"
                :aria-label="`${t('usage.tabs.usage')} · ${row.name} #${row.id}`"
              >{{ t('usage.tabs.usage') }} <Icon name="arrowRight" size="sm" aria-hidden="true" /></RouterLink>
              <div class="flex items-center gap-1.5">
                <span class="text-gray-500 dark:text-gray-400">{{ t('keys.today') }}:</span>
                <span
                  v-if="usageLoading"
                  data-test="usage-pending"
                  class="inline-block h-3 w-14 animate-pulse rounded bg-gray-200 dark:bg-dark-600"
                />
                <span v-else-if="Number.isFinite(usageStats[row.id]?.today_actual_cost)" class="font-medium text-gray-900 dark:text-white">
                  {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ usageStats[row.id].today_actual_cost.toFixed(4) }}
                </span>
                <span v-else :title="t('usage.statsUnavailable')">—</span>
              </div>
              <div class="mt-0.5 flex items-center gap-1.5">
                <span class="text-gray-500 dark:text-gray-400">{{ t('keys.total') }}:</span>
                <span
                  v-if="usageLoading"
                  class="inline-block h-3 w-14 animate-pulse rounded bg-gray-200 dark:bg-dark-600"
                />
                <span v-else-if="Number.isFinite(usageStats[row.id]?.total_actual_cost)" class="font-medium text-gray-900 dark:text-white">
                  {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ usageStats[row.id].total_actual_cost.toFixed(4) }}
                </span>
                <span v-else :title="t('usage.statsUnavailable')">—</span>
              </div>
              <!-- Quota progress (if quota is set) -->
              <div v-if="row.quota > 0" class="mt-1.5">
                <div class="flex items-center gap-1.5">
                  <span class="text-gray-500 dark:text-gray-400">{{ t('keys.quota') }}:</span>
                  <span :class="[
                    'font-medium',
                    row.quota_used >= row.quota ? 'text-red-500' :
                    row.quota_used >= row.quota * 0.8 ? 'text-yellow-500' :
                    'text-gray-900 dark:text-white'
                  ]">
                    {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.quota_used?.toFixed(2) || '0.00' }} / {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.quota?.toFixed(2) }}
                  </span>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.quota_used >= row.quota ? 'bg-red-500' :
                      row.quota_used >= row.quota * 0.8 ? 'bg-yellow-500' :
                      'bg-primary-500'
                    ]"
                    :style="{ width: Math.min((row.quota_used / row.quota) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>
          </template>

          <template #cell-rate_limit="{ row }">
            <div v-if="row.rate_limit_5h > 0 || row.rate_limit_1d > 0 || row.rate_limit_7d > 0" class="space-y-1.5 min-w-[140px]">
              <!-- 5h window -->
              <div v-if="row.rate_limit_5h > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">5h</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_5h >= row.rate_limit_5h ? 'text-red-500' :
                    row.usage_5h >= row.rate_limit_5h * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.usage_5h?.toFixed(2) || '0.00' }}/{{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.rate_limit_5h?.toFixed(2) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_5h >= row.rate_limit_5h ? 'bg-red-500' :
                      row.usage_5h >= row.rate_limit_5h * 0.8 ? 'bg-yellow-500' :
                      'bg-emerald-500'
                    ]"
                    :style="{ width: Math.min((row.usage_5h / row.rate_limit_5h) * 100, 100) + '%' }"
                  />
                </div>
                <div v-if="row.reset_5h_at && formatResetTime(row.reset_5h_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_5h_at) }}
                </div>
              </div>
              <!-- 1d window -->
              <div v-if="row.rate_limit_1d > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">1d</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_1d >= row.rate_limit_1d ? 'text-red-500' :
                    row.usage_1d >= row.rate_limit_1d * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.usage_1d?.toFixed(2) || '0.00' }}/{{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.rate_limit_1d?.toFixed(2) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_1d >= row.rate_limit_1d ? 'bg-red-500' :
                      row.usage_1d >= row.rate_limit_1d * 0.8 ? 'bg-yellow-500' :
                      'bg-emerald-500'
                    ]"
                    :style="{ width: Math.min((row.usage_1d / row.rate_limit_1d) * 100, 100) + '%' }"
                  />
                </div>
                <div v-if="row.reset_1d_at && formatResetTime(row.reset_1d_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_1d_at) }}
                </div>
              </div>
              <!-- 7d window -->
              <div v-if="row.rate_limit_7d > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">7d</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_7d >= row.rate_limit_7d ? 'text-red-500' :
                    row.usage_7d >= row.rate_limit_7d * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.usage_7d?.toFixed(2) || '0.00' }}/{{ row.group && kindOf(row.group) ? t('video.balance') + ' ' : '$' }}{{ row.rate_limit_7d?.toFixed(2) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_7d >= row.rate_limit_7d ? 'bg-red-500' :
                      row.usage_7d >= row.rate_limit_7d * 0.8 ? 'bg-yellow-500' :
                      'bg-emerald-500'
                    ]"
                    :style="{ width: Math.min((row.usage_7d / row.rate_limit_7d) * 100, 100) + '%' }"
                  />
                </div>
                <div v-if="row.reset_7d_at && formatResetTime(row.reset_7d_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_7d_at) }}
                </div>
              </div>
              <!-- Reset button -->
              <button
                v-if="row.usage_5h > 0 || row.usage_1d > 0 || row.usage_7d > 0"
                @click.stop="confirmResetRateLimitFromTable(row)"
                class="mt-0.5 inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                :title="t('keys.resetRateLimitUsage')"
              >
                <Icon name="refresh" size="xs" />
                {{ t('keys.resetUsage') }}
              </button>
            </div>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-expires_at="{ value }">
            <span v-if="value" :class="[
              'text-sm',
              new Date(value) < new Date() ? 'text-red-500 dark:text-red-400' : 'text-gray-500 dark:text-dark-400'
            ]">
              {{ formatDateTime(value) }}
            </span>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">{{ t('keys.noExpiration') }}</span>
          </template>

          <template #cell-status="{ value }">
            <span :class="[
              'badge',
              value === 'active' ? 'badge-success' :
              value === 'quota_exhausted' ? 'badge-warning' :
              value === 'expired' ? 'badge-danger' :
              'badge-gray'
            ]">
              {{ t('keys.status.' + value) }}
            </span>
          </template>

          <template #cell-last_used_at="{ value }">
            <span v-if="value" class="text-sm text-gray-500 dark:text-dark-400">
              {{ formatDateTime(value) }}
            </span>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-last_used_ip="{ value }">
            <span v-if="value" class="text-sm text-gray-500 dark:text-dark-400">
              {{ value }}
            </span>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <div class="key-tools">
              <button v-for="action in variantActions(row)" :key="action.media_type" type="button" class="key-use" @click="openVariant(row, action)">
                <MediaIcon :kind="action.media_type!" />
                <span class="text-xs">{{ t(action.unit === 'image' ? 'video.imageUse' : 'video.action') }}</span>
              </button>
              <button v-if="canGenerate(row) && offers.some(o => !o.variants && o.group_id === row.group_id)" type="button" class="key-use" @click="openVideo(row)">
                <Icon name="play" size="sm" />
                <span class="text-xs">{{ t('video.action') }}</span>
              </button>
              <!-- Use Key Button -->
              <button
                @click="openUseKeyModal(row)"
                class="key-use"
              >
                <Icon name="terminal" size="sm" />
                <span class="text-xs">{{ t('keys.useKey') }}</span>
              </button>
              <!-- Import to CC Switch Button -->
              <button
                v-if="!publicSettings?.hide_ccs_import_button"
                @click="importToCcswitch(row)"
                class="key-import"
              >
                <Icon name="upload" size="sm" />
                <span class="text-xs">{{ t('keys.importToCcSwitch') }}</span>
              </button>
              <!-- Toggle Status Button -->
              <button
                @click="toggleKeyStatus(row)"
                class="key-toggle"
              >
                <Icon v-if="row.status === 'active'" name="ban" size="sm" />
                <Icon v-else name="checkCircle" size="sm" />
                <span class="text-xs">{{ row.status === 'active' ? t('keys.disable') : t('keys.enable') }}</span>
              </button>
              <!-- Edit Button -->
              <button
                @click="editKey(row)"
                class="key-edit"
              >
                <Icon name="edit" size="sm" />
                <span class="text-xs">{{ t('common.edit') }}</span>
              </button>
              <!-- Delete Button -->
              <button
                @click="confirmDelete(row)"
                :aria-label="`${t('keys.deleteKey')} · ${row.name} #${row.id}`"
                class="key-delete"
              >
                <Icon name="trash" size="sm" />
                <span class="text-xs">{{ t('common.delete') }}</span>
              </button>
            </div>
          </template>

          <template #empty>
            <EmptyState v-if="listFailed" :title="t('common.error')" :action-text="t('common.refresh')" @action="loadApiKeys" />
            <EmptyState v-else-if="hasFilters" :title="t('common.noData')" :action-text="t('common.reset')" @action="clearFilters" />
            <EmptyState
              v-else
              :title="t('keys.noKeysYet')"
              :description="t('keys.createFirstKey')"
              :action-text="t('keys.createKey')"
              @action="showCreateModal = true"
            />
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <!-- Create/Edit Modal -->
    <BaseDialog
      :show="showCreateModal || showEditModal"
      :title="showEditModal ? t('keys.editKey') : t('keys.createKey')"
      width="normal"
      :close-on-escape="!submitting"
      :show-close-button="!submitting"
      @close="!submitting && closeModals()"
    >
      <form id="key-form" @submit.prevent="handleSubmit" class="space-y-5">
        <div>
          <label for="key-form-name" class="input-label">{{ t('keys.nameLabel') }}</label>
          <input
            id="key-form-name"
            v-model="formData.name"
            type="text"
            required
            class="input"
            :placeholder="t('keys.namePlaceholder')"
            data-tour="key-form-name"
          />
        </div>

        <fieldset v-if="!showEditModal">
          <legend class="input-label">{{ t('video.purpose') }}</legend>
          <div class="grid grid-cols-3 gap-1 rounded-xl bg-[var(--well)] p-1">
            <button v-for="use in purposes" :key="use" type="button" :aria-pressed="purpose === use"
              class="min-h-11 rounded-lg px-1 text-xs font-medium [overflow-wrap:anywhere] sm:text-sm"
              :class="purpose === use ? 'bg-[var(--panel)] text-[var(--link)] shadow-sm' : 'text-[var(--muted)]'"
              @click="setPurpose(use)">
              <MediaIcon v-if="use !== 'general'" :kind="use === 'imageUse' ? 'image' : 'video'" class="me-1" />
              {{ t('video.' + use) }}
            </button>
          </div>
          <div v-if="purpose !== 'general'" class="mt-3 space-y-2 text-sm" aria-live="polite">
            <p v-if="fromPlaza">{{ t(purpose === 'imageUse' ? 'video.noImageKey' : 'video.noKey') }}</p>
            <p v-if="mediaBusy" role="status">{{ t('video.loading') }}</p>
            <p v-else-if="mediaFailed" role="alert">{{ t(purpose === 'imageUse' ? 'video.imageErrorList' : 'video.loadError') }}
              <button type="button" class="btn btn-secondary" @click="refreshVideo">{{ t('common.tryAgain') }}</button>
            </p>
            <p v-else-if="!formGroupOptions.length" role="status">{{ t(purpose === 'imageUse' ? 'video.noImages' : 'video.noOffers') }}</p>
            <p v-else-if="!formData.group_id">{{ t(purpose === 'imageUse' ? 'video.imageGroup' : 'video.oneGroup') }}</p>
            <div v-if="selectedProducts.length" class="max-h-48 space-y-3 overflow-auto rounded-xl bg-[var(--well)] p-3" tabindex="0">
              <MediaSummary v-for="o in selectedProducts" :key="o.model" :preferred="preferred(o)" :offer="o" compact />
            </div>
          </div>
        </fieldset>
        <fieldset v-if="!showEditModal && !formData.aggregate && purpose === 'general'" data-tour="key-form-provider">
          <legend class="input-label">{{ t('keys.providerLabel') }}</legend>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <label
              v-for="provider in createProviderOptions"
              :key="provider.value"
              class="relative min-w-0"
              :class="provider.count === 0 ? 'cursor-not-allowed' : 'cursor-pointer'"
            >
              <input
                type="radio"
                name="key-provider"
                :value="provider.value"
                :checked="createProvider === provider.value"
                :disabled="provider.count === 0"
                class="peer sr-only"
                @change="selectCreateProvider(provider.value)"
              />
              <span
                class="flex h-full flex-col items-center gap-2 rounded-xl border border-gray-200 bg-white px-2 py-3 text-center transition-colors peer-checked:border-primary-500 peer-checked:bg-primary-50/60 peer-checked:ring-1 peer-checked:ring-primary-500 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-40 dark:border-dark-600 dark:bg-dark-800 dark:peer-checked:border-primary-500 dark:peer-checked:bg-primary-500/10"
                :class="provider.count > 0 && 'hover:border-primary-300 dark:hover:border-primary-700'"
              >
                <span class="flex h-8 items-center justify-center gap-1.5" aria-hidden="true">
                  <span
                    v-for="platform in KEY_GROUP_PROVIDER_ICONS[provider.value]"
                    :key="platform"
                    class="flex h-8 w-8 items-center justify-center rounded-lg"
                    :class="platformBadgeLightClass(platform)"
                  >
                    <PlatformIcon :platform="platform" size="lg" />
                  </span>
                </span>
                <span class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ provider.label }}</span>
              </span>
              <span
                v-if="createProvider === provider.value"
                class="absolute right-1.5 top-1.5 flex h-4 w-4 items-center justify-center rounded-full bg-primary-500 text-white"
                aria-hidden="true"
              >
                <Icon name="check" size="xs" :stroke-width="3" />
              </span>
            </label>
          </div>
          <p v-if="groupsFailed" role="alert" class="mt-2 text-sm">
            {{ t('keys.groupLabel') }} · {{ t('common.error') }}
            <button type="button" class="btn btn-secondary btn-sm" @click="loadGroups">{{ t('common.refresh') }}</button>
          </p>
          <p v-else class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400" aria-live="polite">
            {{ groups.length === 0 ? t('common.noGroupsAvailable') : t(`keys.providerHints.${createProvider}`) }}
          </p>
        </fieldset>

        <div v-if="purpose === 'general'" class="space-y-2">
          <label class="flex items-center gap-2 text-sm text-gray-800 dark:text-gray-100">
            <input v-model="formData.aggregate" type="checkbox" data-testid="key-aggregate-toggle" />
            {{ t('keys.aggregate.label') }}
          </label>
          <p v-if="formData.aggregate" class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.aggregate.hint') }}</p>
        </div>
        <div>
          <div v-if="formData.aggregate" class="max-h-64 space-y-2 overflow-auto rounded-lg border border-gray-200 p-3 dark:border-dark-600" data-testid="key-aggregate-groups">
            <label v-for="option in groupOptions.filter(group => group.platform !== 'typesafe' && (!group.mediaType || (showEditModal && formData.group_ids.includes(group.value))))" :key="option.value" class="flex items-center gap-2 text-sm text-gray-800 dark:text-gray-100">
              <input v-model="formData.group_ids" type="checkbox" :value="option.value" :disabled="formData.group_ids.length >= 8 && !formData.group_ids.includes(option.value)" />
              <span class="flex min-w-0 flex-col items-start gap-1">
                <GroupBadge :name="option.label" :platform="option.platform" :media-type="option.mediaType" :rate-multiplier="option.rate" :user-rate-multiplier="option.userRate" :subscription-type="option.subscriptionType" />
                <span v-if="option.rateSummary" class="text-xs text-gray-700 dark:text-gray-200">{{ option.rateSummary }}</span>
              </span>
            </label>
          </div>
          <label v-else class="input-label" for="key-form-group">{{ t('keys.groupLabel') }}</label>
          <Select
            v-if="!formData.aggregate"
            :key="showEditModal ? 'edit' : createProvider"
            id="key-form-group"
            :aria-label="t('keys.groupLabel')"
            v-model="formData.group_id"
            :options="formGroupOptions"
            :placeholder="t('keys.selectGroup')"
            :empty-text="t('common.noGroupsAvailable')"
            :searchable="true"
            :search-placeholder="t('keys.searchGroup')"
            data-tour="key-form-group"
          >
            <template #selected="{ option }">
              <GroupBadge
                v-if="option"
                :name="(option as unknown as GroupOption).label"
                :platform="(option as unknown as GroupOption).platform"
                :media-type="(option as unknown as GroupOption).mediaType"
                :subscription-type="(option as unknown as GroupOption).subscriptionType"
                :rate-multiplier="(option as unknown as GroupOption).rate"
                :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                :peak-start="(option as unknown as GroupOption).peakStart"
                :peak-end="(option as unknown as GroupOption).peakEnd"
                :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
              />
              <span v-else class="text-gray-400">{{ t('keys.selectGroup') }}</span>
            </template>
            <template #option="{ option, selected }">
              <GroupOptionItem
                :name="(option as unknown as GroupOption).label"
                :platform="(option as unknown as GroupOption).platform"
                :media-type="(option as unknown as GroupOption).mediaType"
                :subscription-type="(option as unknown as GroupOption).subscriptionType"
                :rate-multiplier="(option as unknown as GroupOption).rate"
                :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                :peak-start="(option as unknown as GroupOption).peakStart"
                :peak-end="(option as unknown as GroupOption).peakEnd"
                :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
                :description="(option as unknown as GroupOption).description"
                :selected="selected"
              />
            </template>
          </Select>
          <p v-if="!formData.aggregate && selectedRateSummary" class="mt-1 text-xs text-gray-700 dark:text-gray-200" aria-live="polite">
            {{ selectedRateSummary }}
          </p>
        </div>

        <!-- Custom Key Section (only for create) -->
        <div v-if="!showEditModal" class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.customKeyLabel') }}</label>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.use_custom_key"
              :aria-label="t('keys.customKeyLabel')"
              @click="formData.use_custom_key = !formData.use_custom_key"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.use_custom_key ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.use_custom_key ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>
          <div v-if="formData.use_custom_key">
            <input
              v-model="formData.custom_key"
              :aria-label="t('keys.customKeyLabel')"
              type="password"
              autocomplete="new-password"
              spellcheck="false"
              class="input font-mono"
              :placeholder="t('keys.customKeyPlaceholder')"
              :class="{ 'border-red-500 dark:border-red-500': customKeyError }"
            />
            <p v-if="customKeyError" class="mt-1 text-sm text-red-500">{{ customKeyError }}</p>
            <p v-else class="input-hint">{{ t('keys.customKeyHint') }}</p>
          </div>
        </div>

        <div v-if="showEditModal">
          <label class="input-label">{{ t('keys.statusLabel') }}</label>
          <Select
            v-model="formData.status"
            :aria-label="t('keys.statusLabel')"
            :options="statusOptions"
            :placeholder="t('keys.selectStatus')"
          />
        </div>

        <!-- IP Restriction Section -->
        <div class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.ipRestriction') }}</label>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_ip_restriction"
              :aria-label="t('keys.ipRestriction')"
              @click="formData.enable_ip_restriction = !formData.enable_ip_restriction"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_ip_restriction ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_ip_restriction ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_ip_restriction" class="space-y-4 pt-2">
            <div>
              <label class="input-label">{{ t('keys.ipWhitelist') }}</label>
              <textarea
                v-model="formData.ip_whitelist"
                :aria-label="t('keys.ipWhitelist')"
                rows="3"
                class="input font-mono text-sm"
                :placeholder="t('keys.ipWhitelistPlaceholder')"
              />
              <p class="input-hint">{{ t('keys.ipWhitelistHint') }}</p>
            </div>

            <div>
              <label class="input-label">{{ t('keys.ipBlacklist') }}</label>
              <textarea
                v-model="formData.ip_blacklist"
                :aria-label="t('keys.ipBlacklist')"
                rows="3"
                class="input font-mono text-sm"
                :placeholder="t('keys.ipBlacklistPlaceholder')"
              />
              <p class="input-hint">{{ t('keys.ipBlacklistHint') }}</p>
            </div>
          </div>
        </div>

        <!-- Quota Limit Section -->
        <div class="space-y-3">
          <label class="input-label">{{ t('keys.quotaLimit') }}</label>
          <!-- Switch commented out - always show input, 0 = unlimited
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.quotaLimit') }}</label>
            <button
              type="button"
              @click="formData.enable_quota = !formData.enable_quota"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_quota ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_quota ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>
          -->

          <div class="space-y-4">
            <div>
              <div class="relative">
                <span v-if="!mediaForm" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">$</span>
                <input
                  v-model.number="formData.quota"
                  :aria-label="t('keys.quotaLimit')"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input" :class="!mediaForm && 'pl-7'"
                  :placeholder="t(mediaForm ? 'video.quotaBalance' : 'keys.quotaAmountPlaceholder')"
                />
              </div>
              <p class="input-hint">{{ t(mediaForm ? 'video.quotaHint' : 'keys.quotaAmountHint') }}</p>
            </div>

            <!-- Quota used display (only in edit mode) -->
            <div v-if="showEditModal && selectedKey && selectedKey.quota > 0">
              <label class="input-label">{{ t('keys.quotaUsed') }}</label>
              <div class="flex items-center gap-2">
                <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700">
                  <span class="font-medium text-gray-900 dark:text-white">
                    {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.quota_used?.toFixed(4) || '0.0000' }}
                  </span>
                  <span class="mx-2 text-gray-400">/</span>
                  <span class="text-gray-500 dark:text-gray-400">
                    {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.quota?.toFixed(2) || '0.00' }}
                  </span>
                </div>
                <button
                  type="button"
                  @click="confirmResetQuota"
                  class="btn btn-secondary text-sm"
                  :title="t('keys.resetQuotaUsed')"
                >
                  {{ t('keys.reset') }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Rate Limit Section -->
        <div class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.rateLimitSection') }}</label>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_rate_limit"
              :aria-label="t('keys.rateLimitSection')"
              @click="formData.enable_rate_limit = !formData.enable_rate_limit"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_rate_limit ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_rate_limit ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_rate_limit" class="space-y-4 pt-2">
            <p class="input-hint -mt-2">{{ t('keys.rateLimitHint') }}</p>
            <!-- 5-Hour Limit -->
            <div>
              <label class="input-label">{{ t(mediaForm ? 'video.limit5h' : 'keys.rateLimit5h') }}</label>
              <div class="relative">
                <span v-if="!mediaForm" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">$</span>
                <input
                  v-model.number="formData.rate_limit_5h"
                  :aria-label="t(mediaForm ? 'video.limit5h' : 'keys.rateLimit5h')"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input" :class="!mediaForm && 'pl-7'"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_5h > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h ? 'text-red-500' :
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.usage_5h?.toFixed(4) || '0.0000' }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.rate_limit_5h?.toFixed(2) || '0.00' }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h ? 'bg-red-500' :
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h * 0.8 ? 'bg-yellow-500' :
                      'bg-green-500'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_5h / selectedKey.rate_limit_5h) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- Daily Limit -->
            <div>
              <label class="input-label">{{ t(mediaForm ? 'video.limit1d' : 'keys.rateLimit1d') }}</label>
              <div class="relative">
                <span v-if="!mediaForm" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">$</span>
                <input
                  v-model.number="formData.rate_limit_1d"
                  :aria-label="t(mediaForm ? 'video.limit1d' : 'keys.rateLimit1d')"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input" :class="!mediaForm && 'pl-7'"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_1d > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d ? 'text-red-500' :
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.usage_1d?.toFixed(4) || '0.0000' }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.rate_limit_1d?.toFixed(2) || '0.00' }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d ? 'bg-red-500' :
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d * 0.8 ? 'bg-yellow-500' :
                      'bg-green-500'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_1d / selectedKey.rate_limit_1d) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- 7-Day Limit -->
            <div>
              <label class="input-label">{{ t(mediaForm ? 'video.limit7d' : 'keys.rateLimit7d') }}</label>
              <div class="relative">
                <span v-if="!mediaForm" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">$</span>
                <input
                  v-model.number="formData.rate_limit_7d"
                  :aria-label="t(mediaForm ? 'video.limit7d' : 'keys.rateLimit7d')"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input" :class="!mediaForm && 'pl-7'"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_7d > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d ? 'text-red-500' :
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.usage_7d?.toFixed(4) || '0.0000' }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ mediaForm ? t('video.balance') + ' ' : '$' }}{{ selectedKey.rate_limit_7d?.toFixed(2) || '0.00' }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d ? 'bg-red-500' :
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d * 0.8 ? 'bg-yellow-500' :
                      'bg-green-500'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_7d / selectedKey.rate_limit_7d) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- Reset Rate Limit button (edit mode only) -->
            <div v-if="showEditModal && selectedKey && (selectedKey.rate_limit_5h > 0 || selectedKey.rate_limit_1d > 0 || selectedKey.rate_limit_7d > 0)">
              <button
                type="button"
                @click="confirmResetRateLimit"
                class="btn btn-secondary text-sm"
              >
                {{ t('keys.resetRateLimitUsage') }}
              </button>
            </div>
          </div>
        </div>

        <!-- Expiration Section -->
        <div class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.expiration') }}</label>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_expiration"
              :aria-label="t('keys.expiration')"
              @click="formData.enable_expiration = !formData.enable_expiration"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_expiration ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_expiration ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_expiration" class="space-y-4 pt-2">
            <!-- Quick select buttons (for both create and edit mode) -->
            <div class="flex flex-wrap gap-2">
              <button
                v-for="days in ['7', '30', '90']"
                :key="days"
                type="button"
                @click="setExpirationDays(parseInt(days))"
                :class="[
                  'rounded-lg px-3 py-1.5 text-sm transition-colors',
                  formData.expiration_preset === days
                    ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                    : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600'
                ]"
              >
                {{ showEditModal ? t('keys.extendDays', { days }) : t('keys.expiresInDays', { days }) }}
              </button>
              <button
                type="button"
                @click="formData.expiration_preset = 'custom'"
                :class="[
                  'rounded-lg px-3 py-1.5 text-sm transition-colors',
                  formData.expiration_preset === 'custom'
                    ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                    : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600'
                ]"
              >
                {{ t('keys.customDate') }}
              </button>
            </div>

            <!-- Date picker (always show for precise adjustment) -->
            <div>
              <label class="input-label">{{ t('keys.expirationDate') }}</label>
              <input
                v-model="formData.expiration_date"
                :aria-label="t('keys.expirationDate')"
                type="datetime-local"
                class="input"
              />
              <p class="input-hint">{{ t('keys.expirationDateHint') }}</p>
            </div>

            <!-- Current expiration display (only in edit mode) -->
            <div v-if="showEditModal && selectedKey?.expires_at" class="text-sm">
              <span class="text-gray-500 dark:text-gray-400">{{ t('keys.currentExpiration') }}: </span>
              <span class="font-medium text-gray-900 dark:text-white">
                {{ formatDateTime(selectedKey.expires_at) }}
              </span>
            </div>
          </div>
        </div>
      </form>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button @click="closeModals" type="button" :disabled="submitting" class="btn btn-secondary">
            {{ t('common.cancel') }}
          </button>
          <button
            form="key-form"
            type="submit"
            :disabled="submitting || (purpose !== 'general' && (!formData.group_id || mediaBusy || groupsFailed))"
            class="btn btn-primary"
            data-tour="key-form-submit"
          >
            <svg
              v-if="submitting"
              class="-ml-1 mr-2 h-4 w-4 animate-spin"
              fill="none"
              viewBox="0 0 24 24"
            >
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              ></circle>
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              ></path>
            </svg>
            {{
              submitting
                ? t('keys.saving')
                : showEditModal
                  ? t('common.update')
                  : t('common.create')
            }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <BulkEditKeysModal
      :show="showBulkEditModal"
      :selected-keys="selectedApiKeys"
      :groups="groups"
      @close="showBulkEditModal = false"
      @updated="handleBulkUpdated"
    />

    <BaseDialog :show="!!createdKey" :title="t('keys.keyCreatedSuccess')" width="narrow" @close="createdKey = null">
      <div v-if="createdKey" class="space-y-3" data-testid="created-key">
        <p class="break-all font-semibold">{{ createdKey.name }} <span class="tide-kicker">#{{ createdKey.id }}</span></p>
        <div class="selection-strip flex flex-wrap items-center justify-between gap-2">
          <code class="text-sm">{{ maskApiKey(createdKey.key) }}</code>
          <button class="btn btn-primary tide-copy" type="button" :class="{ 'is-copied': copiedKeyId === createdKey.id }"
            @click="copy(createdKey.key, createdKey.id, t('keys.copied'))">
            <Icon :name="copiedKeyId === createdKey.id ? 'check' : 'clipboard'" size="sm" aria-hidden="true" />
            <span aria-live="polite">{{ copiedKeyId === createdKey.id ? t('keys.copied') : t('keys.copyToClipboard') }}</span>
          </button>
        </div>
        <button v-if="createdProduct?.variants && variantsFor(createdKey).length" class="btn btn-primary w-full" type="button"
          @click="openVariant(createdKey, createdProduct)">{{ t(createdProduct.unit === 'image' ? 'video.imageUse' : 'video.action') }}</button>
        <ImageGuide v-else-if="createdImage && !createdImage.variants" :offer="createdImage" :size="imageSize" />
        <template v-else-if="canGenerate(createdKey) && createdOffer && !createdOffer.variants">
          <button type="button" class="btn btn-primary w-full" @click="openVideo(createdKey, createdOffer)">
            {{ t('video.action') }}
          </button>
          <details v-if="createdOffer">
            <summary class="cursor-pointer py-2 text-sm font-semibold">{{ t('video.guide') }}</summary>
            <VideoGuide :offer="createdOffer" />
          </details>
        </template>
        <button v-else type="button" class="btn btn-secondary w-full" @click="useCreatedKey">
          <Icon name="terminal" size="sm" class="mr-2" />{{ t('keys.useKey') }}
        </button>
      </div>
      <template #footer>
        <button type="button" class="btn btn-secondary" @click="createdKey = null">{{ t('common.close') }}</button>
      </template>
    </BaseDialog>

    <BaseDialog
      :show="showDeleteDialog"
      :title="t('keys.deleteKey')"
      width="narrow"
      :close-on-escape="!deleting"
      :show-close-button="!deleting"
      @close="cancelDelete"
    >
      <p class="break-all text-sm">{{ t('keys.deleteConfirmMessage', { name: selectedKey?.name }) }}</p>
      <p v-if="selectedKey" class="key-mask mt-3 font-mono text-sm">#{{ selectedKey.id }} · {{ maskApiKey(selectedKey.key) }}</p>
      <p v-if="deleteFailed" role="alert" class="mt-3 text-sm text-red-700 dark:text-red-300">{{ t('keys.failedToDelete') }}</p>
      <template #footer>
        <div class="flex flex-wrap justify-end gap-3">
          <button type="button" class="btn btn-secondary" :disabled="deleting" @click="cancelDelete">{{ t('common.cancel') }}</button>
          <button type="button" class="btn bg-red-700 text-white hover:bg-red-800" :disabled="deleting" data-testid="delete-confirm" @click="handleDelete">
            {{ deleting ? t('common.submitting') : t('common.delete') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Reset Quota Confirmation Dialog -->
    <ConfirmDialog
      :show="showResetQuotaDialog"
      :title="t('keys.resetQuotaTitle')"
      :message="t(selectedKey?.group && kindOf(selectedKey.group) ? 'video.resetBalance' : 'keys.resetQuotaConfirmMessage', { name: selectedKey?.name, used: selectedKey?.quota_used?.toFixed(4) })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetQuotaUsed"
      @cancel="showResetQuotaDialog = false"
    />

    <!-- Reset Rate Limit Confirmation Dialog -->
    <ConfirmDialog
      :show="showResetRateLimitDialog"
      :title="t('keys.resetRateLimitTitle')"
      :message="t('keys.resetRateLimitConfirmMessage', { name: selectedKey?.name })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetRateLimitUsage"
      @cancel="showResetRateLimitDialog = false"
    />

    <BaseDialog :show="matching || !!matchError || matches.length > 0" :title="t(typeof route?.query.image === 'string' ? 'video.chooseImageKey' : 'video.chooseKey')" width="narrow" @close="dismissMatch">
      <p v-if="matching" role="status">{{ t('video.match') }}</p>
      <div v-else-if="matchError" role="alert">
        {{ t(matchError) }}
        <button type="button" class="btn btn-secondary" @click="refreshVideo">{{ t('common.tryAgain') }}</button>
        <RouterLink class="btn btn-secondary" :to="route?.query.image ? '/model-plaza?embedded=1&kind=images' : '/model-plaza?embedded=1&kind=video'" >{{ route?.query.image ? t('modelPlaza.title') : t('video.newFromPlaza') }}</RouterLink>
      </div>
      <div v-else-if="incoming" class="space-y-3">
        <p class="break-all font-semibold">{{ incoming.model }}</p>
        <p class="text-sm">{{ t('video.chooseKeyHint', { group: publicName(incoming.group_name, t(incoming.unit === 'image' ? 'video.imageUse' : 'video.videoUse')) }) }}</p>
        <button v-for="item in matches" :key="item.id" type="button" class="btn btn-secondary w-full break-all"
          @click="incoming.variants ? openVariant(item, incoming) : openVideo(item, incoming as Offer)">{{ item.name }} →</button>
        <button type="button" class="btn btn-secondary" @click="createForVideo">{{ t('video.createInstead') }}</button>
      </div>
    </BaseDialog>
    <VariantDialog v-if="variantSession" v-bind="variantSession" @close="variantSession = null" />
    <VideoDialog v-if="videoKey" :api-key="videoKey" :offers="offers.filter(o => !o.variants && o.group_id === videoKey?.group_id)"
      :initial-model="chosenModel" :initial-resolution="chosenResolution" @close="videoKey = null" />

    <!-- Use Key Modal -->
    <UseKeyModal
      :show="showUseKeyModal"
      :api-key="selectedKey?.key || ''"
      :base-url="publicSettings?.api_base_url || ''"
      :platform="(selectedKey?.group_ids?.length ?? 0) > 1 ? 'composite' : selectedKey?.group?.platform || null"
      :claude-code-only="selectedKey?.group?.claude_code_only || false"
      :allow-messages-dispatch="selectedKey?.group?.allow_messages_dispatch || false"
      @close="closeUseKeyModal"
    />

    <!-- CC Switch import options -->
    <BaseDialog
      :show="showCcsClientSelect"
      :title="t(selectingCodexTransport ? 'keys.ccsClientSelect.transportTitle' : 'keys.ccsClientSelect.title')"
      width="narrow"
      @close="closeCcsClientSelect"
    >
      <div class="space-y-4">
        <p v-if="!selectingCodexTransport" class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('keys.ccsClientSelect.description') }}
        </p>
        <div class="ccs-choices grid gap-3 sm:grid-cols-2">
          <button
            v-for="option in ccsClientOptions"
            :key="option.clientType"
            type="button"
            @click="handleCcsClientSelect(option.clientType)"
            class="flex min-w-0 flex-col items-start gap-2 p-4 text-left"
          >
            <Icon :name="option.icon" size="xl" class="text-gray-600 dark:text-gray-400" />
            <span class="font-medium text-gray-900 dark:text-white">{{
              t(`keys.ccsClientSelect.${option.label}`)
            }}</span>
            <span class="text-xs text-gray-500 dark:text-gray-400">{{
              t(`keys.ccsClientSelect.${option.label}Desc`)
            }}</span>
          </button>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button @click="closeCcsClientSelect" class="btn btn-secondary">
            {{ t('common.cancel') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Default model selection for allowlisted imports -->
    <BaseDialog
      :show="showCcsModelSelect"
      :title="t('keys.ccsModelSelect.title')"
      width="narrow"
      @close="closeCcsModelSelect"
    >
      <div class="space-y-4">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('keys.ccsModelSelect.description') }}
        </p>
        <p v-if="ccsModelsLoading" role="status" class="text-sm">{{ t('common.loading') }}</p>
        <div class="space-y-2">
          <label for="ccs-default-model" class="input-label mb-0">{{ t('keys.ccsModelSelect.title') }}</label>
          <select
            id="ccs-default-model"
            v-model="selectedCcsModel"
            :disabled="ccsModelsLoading || !ccsModelOptions.length"
            :aria-describedby="ccsModelsError ? 'ccs-model-error' : undefined"
            class="input"
          >
            <option v-for="model in ccsModelOptions" :key="model" :value="model">{{ model }}</option>
          </select>
          <p v-if="ccsModelsError" id="ccs-model-error" role="alert" class="input-error-text">{{ ccsModelsError }}</p>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-2">
          <button @click="closeCcsModelSelect" class="btn btn-secondary">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" :disabled="ccsModelsLoading || !selectedCcsModel" @click="handleCcsModelSelect">{{ t('common.confirm') }}</button>
        </div>
      </template>
    </BaseDialog>

    <!-- Group Selector Dropdown (Teleported to body to avoid overflow clipping) -->
    <Teleport to="body">
      <div
        v-if="groupSelectorKeyId !== null && dropdownPosition"
        ref="dropdownRef"
        @keydown.esc.stop="dismissGroup"
        @focusout="onGroupFocusOut"
        class="animate-in fade-in slide-in-from-top-2 fixed z-[100000020] flex w-[380px] flex-col max-w-[calc(100vw-16px)] overflow-hidden rounded-xl bg-white shadow-lg ring-1 ring-black/5 duration-200 sm:min-w-[380px] dark:bg-dark-800 dark:ring-white/10"
        style="pointer-events: auto !important;"
        :style="{
          top: dropdownPosition.top !== undefined ? dropdownPosition.top + 'px' : undefined,
          bottom: dropdownPosition.bottom !== undefined ? dropdownPosition.bottom + 'px' : undefined,
          left: dropdownPosition.left + 'px',
          maxHeight: 'calc(100dvh - ' + ((dropdownPosition.top ?? dropdownPosition.bottom ?? 0) + 8) + 'px)'
        }"
      >
        <!-- Search box -->
        <div class="border-b border-gray-100 p-2 dark:border-dark-700">
          <div class="relative">
            <svg class="absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
            <input
              v-model="groupSearchQuery"
              :aria-label="t('keys.searchGroup')"
              type="text"
              class="w-full rounded-lg border border-gray-200 bg-gray-50 py-1.5 pl-8 pr-3 text-sm text-gray-900 placeholder-gray-400 outline-none focus:border-primary-300 focus:ring-1 focus:ring-primary-300 dark:border-dark-600 dark:bg-dark-700 dark:text-white dark:placeholder-gray-500 dark:focus:border-primary-600 dark:focus:ring-primary-600"
              :placeholder="t('keys.searchGroup')"
              @click.stop
            />
          </div>
        </div>
        <!-- Group list -->
        <div class="max-h-80 overflow-y-auto overscroll-contain p-1.5">
          <button
            v-for="option in filteredGroupOptions"
            :key="option.value ?? 'null'"
            @click="changeGroup(selectedKeyForGroup!, option.value)"
            :class="[
              'flex w-full items-center justify-between rounded-lg px-3 py-2.5 text-sm transition-colors',
              'border-b border-gray-100 last:border-0 dark:border-dark-700',
              selectedKeyForGroup?.group_id === option.value ||
              (!selectedKeyForGroup?.group_id && option.value === null)
                ? 'bg-primary-50 dark:bg-primary-900/20'
                : 'hover:bg-gray-100 dark:hover:bg-dark-700'
            ]"
            :title="option.description || undefined"
          >
            <GroupOptionItem
              :name="option.label"
              :platform="option.platform" :media-type="option.mediaType"
              :subscription-type="option.subscriptionType"
              :rate-multiplier="option.rate"
              :user-rate-multiplier="option.userRate"
              :peak-rate-enabled="option.peakRateEnabled"
              :peak-start="option.peakStart"
              :peak-end="option.peakEnd"
              :peak-rate-multiplier="option.peakRateMultiplier"
              :description="option.description"
              :selected="
                selectedKeyForGroup?.group_id === option.value ||
                (!selectedKeyForGroup?.group_id && option.value === null)
              "
            />
          </button>
          <!-- Empty state when search has no results -->
          <div v-if="filteredGroupOptions.length === 0" class="py-4 text-center text-sm text-gray-400 dark:text-gray-500">
            {{ t('keys.noGroupFound') }}
          </div>
        </div>
      </div>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { inject } from 'vue'
import { routeLocationKey } from 'vue-router'
import { activeMediaKey } from '@/features/media/protocol'
import VariantDialog from '@/features/media/VariantDialog.vue'
import { options } from '@/features/media/variants'
import type { Product } from '@/features/media/catalog'
import MediaIcon from '@/features/media/MediaIcon.vue'
import ImageGuide from '@/features/media/ImageGuide.vue'
import MediaSummary from '@/features/media/MediaSummary.vue'
import { supportsExistingImages } from '@/features/media/legacy'
import { restrictProduct } from '@/features/media/variants'
import { groupKind, publicName, sizes, type ImageOffer, type Media } from '@/features/media/catalog'
import { useImageDirectory, useVideoDirectory, type Offer } from '@/features/video/directory'
import VideoGuide from '@/features/video/VideoGuide.vue'
import { supportsVideo } from '@/features/video/pricing'
import VideoDialog from '@/features/video/VideoDialog.vue'
	import { ref, reactive, computed, nextTick, watch, onMounted, onUnmounted, type ComponentPublicInstance } from 'vue'
	import { useI18n } from 'vue-i18n'
	import { useAppStore } from '@/stores/app'
	import { useOnboardingStore } from '@/stores/onboarding'
import { useCopyFeedback } from '@/composables/useCopyFeedback'
import { vTideResults } from '@/components/common/tideResults'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'

const { t } = useI18n()
import { keysAPI, authAPI, usageAPI, userGroupsAPI } from '@/api'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import BulkEditKeysModal from '@/components/keys/BulkEditKeysModal.vue'
	import DataTable from '@/components/common/DataTable.vue'
	import Pagination from '@/components/common/Pagination.vue'
	import BaseDialog from '@/components/common/BaseDialog.vue'
	import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
	import EmptyState from '@/components/common/EmptyState.vue'
	import Select from '@/components/common/Select.vue'
	import SearchInput from '@/components/common/SearchInput.vue'
	import Icon from '@/components/icons/Icon.vue'
	import UseKeyModal from '@/components/keys/UseKeyModal.vue'
	import EndpointPopover from '@/components/keys/EndpointPopover.vue'
	import GroupBadge from '@/components/common/GroupBadge.vue'
	import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
	import type { ApiKey, Group, PublicSettings, SubscriptionType, GroupPlatform, UpdateApiKeyRequest } from '@/types'
import type { Column } from '@/components/common/types'
import type { BatchApiKeyUsageStats } from '@/api/usage'
import { formatDateTime } from '@/utils/format'
import { buildGatewayUrl } from '@/api/client'
import AccessDeck from '@/components/keys/AccessDeck.vue'
import { useAuthStore } from '@/stores/auth'
import { maskApiKey } from '@/utils/maskApiKey'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { platformBadgeLightClass } from '@/utils/platformColors'
import { KEY_GROUP_PROVIDERS, KEY_GROUP_PROVIDER_ICONS, getKeyGroupProvider, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import {
  CC_SWITCH_USAGE_SCRIPT,
  buildCcSwitchImportDeeplink,
  loadCcSwitchModelOptions,
  type CcSwitchClientType
} from '@/utils/ccswitchImport'

// Helper to format date for datetime-local input
const formatDateTimeLocal = (isoDate: string): string => {
  const date = new Date(isoDate)
  const pad = (n: number) => n.toString().padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

interface GroupOption {
  mediaType?: Media
  value: number
  label: string
  description: string | null
  rate: number
  userRate: number | null
  peakRateEnabled: boolean
  peakStart: string
  peakEnd: string
  peakRateMultiplier: number
  subscriptionType: SubscriptionType
  platform: GroupPlatform
}

const appStore = useAppStore()
const onboardingStore = useOnboardingStore()
const authStore = useAuthStore()
const { copiedId: copiedKeyId, failedId: failedKeyId, copy } = useCopyFeedback()

const allColumns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name'), sortable: true },
  { key: 'id', label: t('keys.id'), sortable: true },
  { key: 'key', label: t('keys.apiKey'), sortable: false },
  { key: 'group', label: t('keys.group'), sortable: true },
  { key: 'current_concurrency', label: t('keys.currentConcurrency'), sortable: true },
  { key: 'usage', label: t('keys.usage'), sortable: false },
  { key: 'rate_limit', label: t('keys.rateLimitColumn'), sortable: false },
  { key: 'expires_at', label: t('keys.expiresAt'), sortable: true },
  { key: 'status', label: t('common.status'), sortable: true },
  { key: 'last_used_at', label: t('keys.lastUsedAt'), sortable: true },
  { key: 'last_used_ip', label: t('keys.lastUsedIP'), sortable: false },
  { key: 'created_at', label: t('keys.created'), sortable: true },
  { key: 'actions', label: t('common.actions'), sortable: false }
])

const ALWAYS_VISIBLE_COLUMNS = new Set(['name', 'actions'])
const DEFAULT_HIDDEN_COLUMNS = ['id', 'rate_limit', 'last_used_at', 'last_used_ip']
const HIDDEN_COLUMNS_KEY = 'api-key-hidden-columns'
const COLUMN_SETTINGS_VERSION_KEY = 'api-key-column-settings-version'
const COLUMN_SETTINGS_VERSION = 3
const VERSION_NEW_HIDDEN_COLUMNS: Record<number, string[]> = {
  2: ['last_used_ip'],
  3: ['id']
}

const toggleableColumns = computed(() =>
  allColumns.value.filter((col) => !ALWAYS_VISIBLE_COLUMNS.has(col.key))
)

const hiddenColumns = reactive<Set<string>>(new Set())

const saveColumnsToStorage = () => {
  try {
    localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
    localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
  } catch (error) {
    console.error('Failed to save API key table columns:', error)
  }
}

const loadSavedColumns = () => {
  hiddenColumns.clear()
  try {
    const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
    if (saved) {
      const parsed = JSON.parse(saved) as string[]
      const validColumnKeys = new Set(allColumns.value.map((col) => col.key))
      parsed
        .filter((key) =>
          typeof key === 'string' &&
          validColumnKeys.has(key) &&
          !ALWAYS_VISIBLE_COLUMNS.has(key)
        )
        .forEach((key) => hiddenColumns.add(key))
      const storedVersion = Number(localStorage.getItem(COLUMN_SETTINGS_VERSION_KEY) ?? '1')
      if (storedVersion < COLUMN_SETTINGS_VERSION) {
        for (let v = storedVersion + 1; v <= COLUMN_SETTINGS_VERSION; v++) {
          for (const key of VERSION_NEW_HIDDEN_COLUMNS[v] ?? []) {
            if (validColumnKeys.has(key) && !ALWAYS_VISIBLE_COLUMNS.has(key)) {
              hiddenColumns.add(key)
            }
          }
        }
        saveColumnsToStorage()
      } else {
        localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
      }
    } else {
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
      localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
    }
  } catch (error) {
    console.error('Failed to load API key table columns:', error)
    DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
  }
}

const toggleColumn = (key: string) => {
  if (ALWAYS_VISIBLE_COLUMNS.has(key)) return
  if (hiddenColumns.has(key)) {
    hiddenColumns.delete(key)
  } else {
    hiddenColumns.add(key)
  }
  saveColumnsToStorage()
}

const isColumnVisible = (key: string) => !hiddenColumns.has(key)

const columns = computed<Column[]>(() =>
  allColumns.value.filter((col) => ALWAYS_VISIBLE_COLUMNS.has(col.key) || !hiddenColumns.has(col.key))
)

const videoKey = ref<ApiKey | null>(null)
const apiKeys = ref<ApiKey[]>([])
const listFailed = ref(false)
const selectedIds = ref<number[]>([])
const showBulkEditModal = ref(false)
const selectedApiKeys = computed(() => apiKeys.value.filter((key) => selectedIds.value.includes(key.id)))

const handleSelectionChange = (ids: Array<string | number>) => {
  const visibleIds = new Set(apiKeys.value.map((key) => key.id))
  selectedIds.value = [...new Set(ids.map(Number))].filter((id) => visibleIds.has(id))
}

const handleBulkUpdated = (succeededIds: number[]) => {
  const succeeded = new Set(succeededIds)
  selectedIds.value = selectedIds.value.filter((id) => !succeeded.has(id))
  loadApiKeys()
}

const groups = ref<Group[]>([])
// Keep every selected group visible even if it is no longer available to select.
const getKeyDisplayGroups = (key: ApiKey) => (key.group_ids ?? []).map((id) => {
  const group = groups.value.find((group) => group.id === id) || (key.group?.id === id ? key.group : undefined)
  return { id, mediaType: group && kindOf(group), name: group ? groupLabel(group) : `${t('keys.group')} #${id}`, platform: group?.platform }
})
const loading = ref(false)
const submitting = ref(false)
const now = ref(new Date())
let resetTimer: ReturnType<typeof setInterval> | null = null
const usageStats = ref<Record<string, BatchApiKeyUsageStats>>({})
const usageLoading = ref(false)
const userGroupRates = ref<Record<number, number>>({})

const pagination = ref({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0
})
const sortState = ref({
  sort_by: 'created_at',
  sort_order: 'desc' as 'asc' | 'desc'
})

// Filter state
const filterSearch = ref('')
const filterStatus = ref('')
const filterGroupId = ref<string | number>('')

const showCreateModal = ref(false)
const showEditModal = ref(false)
const showDeleteDialog = ref(false)
const createdKey = ref<ApiKey | null>(null)
const deleting = ref(false)
const deleteFailed = ref(false)
const groupsFailed = ref(false)
const showResetQuotaDialog = ref(false)
const showResetRateLimitDialog = ref(false)
const showUseKeyModal = ref(false)
const showCcsClientSelect = ref(false)
const showCcsModelSelect = ref(false)
const showColumnDropdown = ref(false)
const pendingCcsRow = ref<ApiKey | null>(null)
const selectedCcsModel = ref('')
const ccsModelOptions = ref<string[]>([])
const ccsModelsLoading = ref(false)
const ccsModelsError = ref('')
let ccsModelsController: AbortController | null = null
const pendingCcsClient = ref<CcSwitchClientType>('claude')
const selectingCodexTransport = computed(() => pendingCcsRow.value?.group?.platform === 'openai')
const ccsClientOptions = computed(() => {
  if (selectingCodexTransport.value) {
    return [
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'codex-websocket', icon: 'terminal', label: 'codexWebSocket' }
    ] as const
  }
  if (pendingCcsRow.value?.group?.platform === 'composite') {
    // Composite Responses WebSocket only reaches OpenAI/Grok targets, so Codex
    // is imported over HTTP (same as the composite Codex config in UseKeyModal).
    return [
      { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
    ] as const
  }
  return [
    { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
    { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
  ] as const
})
const selectedKey = ref<ApiKey | null>(null)
const groupSelectorKeyId = ref<number | null>(null)
const publicSettings = ref<PublicSettings | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const columnTrigger = ref<HTMLButtonElement | null>(null)
const closeColumns = () => {
  showColumnDropdown.value = false
  columnTrigger.value?.focus()
}
const columnDropdownRef = ref<HTMLElement | null>(null)
const dropdownPosition = ref<{ top?: number; bottom?: number; left: number } | null>(null)
const groupButtonRefs = ref<Map<number, HTMLElement>>(new Map())
let abortController: AbortController | null = null

// Get the currently selected key for group change
const selectedKeyForGroup = computed(() => {
  if (groupSelectorKeyId.value === null) return null
  return apiKeys.value.find((k) => k.id === groupSelectorKeyId.value) || null
})

const setGroupButtonRef = (keyId: number, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) {
    groupButtonRefs.value.set(keyId, el)
  } else {
    groupButtonRefs.value.delete(keyId)
  }
}

const formData = ref({
  name: '',
  aggregate: false,
  group_ids: [] as number[],
  group_id: null as number | null,
  status: 'active' as 'active' | 'inactive',
  use_custom_key: false,
  custom_key: '',
  enable_ip_restriction: false,
  ip_whitelist: '',
  ip_blacklist: '',
  // Quota settings (empty = unlimited)
  enable_quota: false,
  quota: null as number | null,
  // Rate limit settings
  enable_rate_limit: false,
  rate_limit_5h: null as number | null,
  rate_limit_1d: null as number | null,
  rate_limit_7d: null as number | null,
  enable_expiration: false,
  expiration_preset: '30' as '7' | '30' | '90' | 'custom',
  expiration_date: ''
})

// 自定义Key验证
const customKeyError = computed(() => {
  if (!formData.value.use_custom_key || !formData.value.custom_key) {
    return ''
  }
  const key = formData.value.custom_key
  if (key.length < 16) {
    return t('keys.customKeyTooShort')
  }
  // 检查字符：只允许字母、数字、下划线、连字符
  if (!/^[a-zA-Z0-9_-]+$/.test(key)) {
    return t('keys.customKeyInvalidChars')
  }
  return ''
})

const statusOptions = computed(() => [
  { value: 'active', label: t('common.active') },
  { value: 'inactive', label: t('common.inactive') }
])

const shouldSubmitEditStatus = (key: ApiKey, status: 'active' | 'inactive') => {
  if (key.status === 'quota_exhausted' || key.status === 'expired') {
    return status === 'active'
  }
  return true
}

// Filter dropdown options
const groupFilterOptions = computed(() => [
  { value: '', label: t('keys.allGroups') },
  { value: 0, label: t('keys.noGroup') },
  ...groups.value.map((g) => ({ value: g.id, label: groupLabel(g) }))
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('keys.allStatus') },
  { value: 'active', label: t('keys.status.active') },
  { value: 'inactive', label: t('keys.status.inactive') },
  { value: 'quota_exhausted', label: t('keys.status.quota_exhausted') },
  { value: 'expired', label: t('keys.status.expired') }
])

const onFilterChange = () => {
  selectedIds.value = []
  pagination.value.page = 1
  loadApiKeys()
}

const hasFilters = computed(() => !!filterSearch.value || !!filterStatus.value || filterGroupId.value !== '')

const clearFilters = () => {
  filterSearch.value = ''
  filterStatus.value = ''
  filterGroupId.value = ''
  onFilterChange()
}

const onGroupFilterChange = (value: string | number | boolean | null) => {
  filterGroupId.value = value as string | number
  onFilterChange()
}

const onStatusFilterChange = (value: string | number | boolean | null) => {
  filterStatus.value = value as string
  onFilterChange()
}

// Convert groups to Select options format with rate multiplier and subscription type
const groupOptions = computed(() =>
  groups.value.map((group) => {
    const mediaType = kindOf(group)
    const count = mediaType ? 0 : group.model_rate_multiplier_count ?? 0
    const rateSummary = count > 0 ? t('keys.modelRateSummary', { count }) : ''
    return {
      value: group.id,
      mediaType,
      label: groupLabel(group),
      rateSummary,
      description: mediaType ? groupModels(group.id, mediaType) : 'media_models' in group ? rateSummary : rateSummary ? [rateSummary, group.description].filter(Boolean).join('\n') : group.description,
      rate: group.rate_multiplier,
      userRate: userGroupRates.value[group.id] ?? null,
      peakRateEnabled: group.peak_rate_enabled,
      peakStart: group.peak_start,
      peakEnd: group.peak_end,
      peakRateMultiplier: group.peak_rate_multiplier,
      subscriptionType: group.subscription_type,
      platform: group.platform
    }
  })
)

const selectedRateSummary = computed(() =>
  groupOptions.value.find((option) => option.value === formData.value.group_id)?.rateSummary
)

const createProvider = ref<KeyGroupProvider>('anthropic')
const createProviderOptions = computed(() => KEY_GROUP_PROVIDERS.map((value) => ({
  value,
  label: t(`keys.providers.${value}`),
  count: groups.value.filter((group) => !kindOf(group) && getKeyGroupProvider(group.platform) === value).length
})))

const purposes = ['general', 'imageUse', 'videoUse'] as const
const purpose = ref<typeof purposes[number]>('general')
const route = inject(routeLocationKey, null)
const { catalog: videoCatalog, offers: videoSales, busy: directoryBusy, failed: directoryFailed, reload } = useVideoDirectory(computed(() => true))
const { catalog: imageCatalog, offers: imageSales, busy: imagesBusy, failed: imagesFailed, reload: reloadImages } = useImageDirectory(computed(() => true))
// A new group declaration narrows the authenticated directory, never grants an offer.
function bindable<T extends Product>(items: T[]): T[] {
  if (groupsFailed.value) return []
  return items.flatMap<T>(o => {
    const group = groups.value.find(g => g.id === o.group_id)
    if (!group) return o.variants ? [] : [o]
    if (group.available === false || group.status === 'inactive' ||
      (group.media_type && group.media_type !== (o.media_type ?? 'video'))) return []
    if (!('media_models' in group)) return [o]
    return restrictProduct(o, group.media_models) ?? []
  })
}
const offers = computed(() => bindable(videoSales.value))
const images = computed(() => bindable(imageSales.value))
function legacyImages(g: Group) {
  return !imageCatalog.value.some(o => o.group_id === g.id && o.variants) && supportsExistingImages(g)
}
const createdImage = ref<ImageOffer>()
const imageSize = ref('')
const mediaBusy = computed(() => purpose.value === 'imageUse'
  ? imagesBusy.value
  : directoryBusy.value)
const mediaFailed = computed(() => groupsFailed.value || (purpose.value === 'imageUse' ? imagesFailed.value : directoryFailed.value))
function kindOf(group: Partial<Group>) {
  const current = groups.value.find(g => g.id === group.id) ?? group
  return groupKind(current, videoCatalog.value, imageCatalog.value)
}
function groupLabel(group: Group) {
  const kind = kindOf(group)
  const current = groups.value.find(g => g.id === group.id) ?? group
  return kind || 'media_models' in current ? publicName(current.name, t(kind ? 'video.' + kind + 'Use' : 'keys.group')) : group.name
}
function groupModels(id: number, type: Media) {
  return (type === 'video' ? offers.value : images.value).filter(o => o.group_id === id).map(o => o.model).join(' · ')
}
const mediaForm = computed(() => purpose.value !== 'general' || !!groupOptions.value.find(g => g.value === formData.value.group_id)?.mediaType)
const selectedProducts = computed(() => (purpose.value === 'imageUse' ? images.value : offers.value)
  .filter(o => o.group_id === formData.value.group_id))
const matching = ref(false)
const matches = ref<ApiKey[]>([])
const matchError = ref('')
const incoming = ref<Product>()
const variantSession = ref<{ apiKey: ApiKey; products: Product[]; initialModel: string; initialVariant?: string } | null>(null)
function preferred(o: Product) {
  const q = route?.query
  return q && q[o.unit === 'image' ? 'image' : 'video'] === o.model && Number(q.group) === o.group_id &&
    typeof q.variant === 'string' ? q.variant : undefined
}
function allowedSelection(o: Product) {
  if (route?.query.variant == null) return true
  return options(o).some(v => v.id === preferred(o))
}
function variantsFor(key: ApiKey) {
  const group = groups.value.find(g => g.id === key.group_id) ?? key.group
  if (!group || group.status === 'inactive' || group.available === false || !activeMediaKey(key)) return []
  const list = [...images.value, ...(canGenerate(key) ? offers.value : [])]
  return list.filter(o => o.group_id === key.group_id && !!o.variants)
}
function variantActions(key: ApiKey) {
  const items = variantsFor(key)
  return items.filter((item, i) => items.findIndex(o => o.media_type === item.media_type) === i)
}
function openVariant(key: ApiKey, item?: Product) {
  const products = variantsFor(key).filter(o => !item || o.media_type === item.media_type)
  const initial = item ?? products[0]
  if (!initial || !products.some(p => p.model === initial.model && p.group_id === initial.group_id)) return
  dismissMatch()
  createdKey.value = null
  variantSession.value = { apiKey: key, products, initialModel: initial.model, initialVariant: item && preferred(item) }
}
const createdOffer = ref<Offer>()
const createdProduct = computed(() => createdImage.value ?? createdOffer.value)
const fromPlaza = ref(false)
const chosenModel = ref('')
const chosenResolution = ref('')
// Follow a changed media group only while the name is still our suggestion.
const suggestedName = ref('')
watch(() => formData.value.group_id, (id, previous) => {
  if (!showCreateModal.value || !previous || id === previous) return
  fromPlaza.value = false
  if (suggestedName.value && formData.value.name === suggestedName.value) {
    suggestedName.value = selectedProducts.value[0]?.model ?? ''
    formData.value.name = suggestedName.value
  }
})
const formOffers = computed(() => offers.value.filter(o => o.group_id === formData.value.group_id))
const eligibleGroups = computed(() => groupOptions.value.filter(option => {
    const g = groups.value.find(group => group.id === option.value)
    return g && g.available !== false && g.status !== 'inactive' &&
      (!option.mediaType || !!option.description || (option.mediaType === 'image' && legacyImages(g)))
  }))
const formGroupOptions = computed(() => showEditModal.value
  ? eligibleGroups.value
  : groupOptions.value.filter(group => {
    const g = groups.value.find(g => g.id === group.value)
    if (!g || g.status === 'inactive' || g.available === false) return false
    if (purpose.value === 'videoUse') return (group.mediaType === 'video' || 'media_models' in g) && offers.value.some(o => o.group_id === group.value)
    if (purpose.value === 'imageUse') return group.mediaType !== 'video' && g.media_type !== 'text' &&
      (images.value.some(o => o.group_id === group.value) || legacyImages(g))
    return !group.mediaType && getKeyGroupProvider(group.platform) === createProvider.value
  })
)

function setPurpose(value: typeof purpose.value) {
  if (value === purpose.value) return
  purpose.value = value
  formData.value.aggregate = false
  formData.value.group_ids = []
  formData.value.group_id = null
  fromPlaza.value = false
}
watch(formGroupOptions, options => {
  if (showEditModal.value || purpose.value === 'general') return
  if (!options.some(g => g.value === formData.value.group_id)) {
    formData.value.group_id = options.length === 1 ? options[0].value : null
  }
}, { immediate: true })

function canGenerate(key: ApiKey) {
  const group = groups.value.find(g => g.id === key.group_id) ?? key.group
  if (!activeMediaKey(key) ||
    !group || group.status === 'inactive' || group.available === false) return false
  return offers.value.some(o => o.group_id === key.group_id &&
    (o.variants || (kindOf(group) === 'video' && supportsVideo(key, groups.value))))
}

let lookup: AbortController | undefined
function dismissMatch() {
  lookup?.abort()
  matching.value = false
  matches.value = []
  matchError.value = ''
}

function openVideo(key: ApiKey, offer?: Offer) {
  if (!canGenerate(key)) return
  dismissMatch()
  createdKey.value = null
  chosenModel.value = offer?.model ?? ''
  chosenResolution.value = offer && offer.model === route?.query.video && typeof route.query.resolution === 'string'
    ? route.query.resolution : ''
  videoKey.value = key
}

function createForVideo() {
  if (!incoming.value) return
  const noKey = !matches.value.length
  dismissMatch()
  setPurpose(incoming.value.unit === 'image' ? 'imageUse' : 'videoUse')
  fromPlaza.value = noKey
  formData.value.group_id = incoming.value.group_id
  formData.value.name = suggestedName.value = incoming.value.model
  showCreateModal.value = true
}

async function matchVideo() {
  const image = typeof route?.query.image === 'string'
  const name = image ? route?.query.image : route?.query.video
  if (typeof name !== 'string') return
  dismissMatch()
  const offer = (image ? images.value : offers.value).find(o => o.model === name && o.group_id === Number(route?.query.group))
  if (!offer || !allowedSelection(offer) || !groups.value.some(g => g.id === offer.group_id &&
      ('media_models' in g || kindOf(g) === (image ? 'image' : 'video')) && g.status !== 'inactive' && g.available !== false)) {
    matchError.value = groupsFailed.value || (image ? imagesFailed.value : directoryFailed.value)
      ? image ? 'video.imageErrorList' : 'video.loadError' : 'video.unavailable'
    return
  }
  if (image && !offer.variants) {
    setPurpose('imageUse')
    formData.value.group_id = offer.group_id
    formData.value.name = suggestedName.value = offer.model
    showCreateModal.value = true
    return
  }
  incoming.value = offer
  const controller = lookup = new AbortController()
  matching.value = true
  try {
    const eligible: ApiKey[] = []
    for (let page = 1; ; page++) {
      const result = await keysAPI.list(page, 100, { status: 'active', group_id: offer.group_id }, { signal: controller.signal })
      if (controller.signal.aborted) return
      eligible.push(...result.items.filter(k => k.group_id === offer.group_id &&
        (offer.variants ? variantsFor(k).some(o => o.model === offer.model && o.media_type === offer.media_type) : canGenerate(k))))
      if (!result.items.length || page >= result.pages || page * result.page_size >= result.total) break
    }
    if (eligible.length === 0) createForVideo()
    else if (eligible.length === 1) {
      if (offer.variants) openVariant(eligible[0], offer)
      else if (offer.unit !== 'image') openVideo(eligible[0], offer)
    }
    else matches.value = eligible
  } catch {
    if (!controller.signal.aborted) matchError.value = 'video.matchingError'
  } finally {
    if (!controller.signal.aborted) matching.value = false
  }
}
async function refreshVideo() {
  const retryMatch = !!matchError.value
  await Promise.all([reload(), reloadImages(), loadGroups()])
  if (retryMatch && matchError.value) void matchVideo()
}

const selectCreateProvider = (provider: KeyGroupProvider) => {
  if (createProvider.value === provider) return
  createProvider.value = provider
  formData.value.group_id = null
}

// Also handles groups arriving after the create dialog has already opened.
watch([showCreateModal, createProviderOptions], ([isOpen, providers], [wasOpen]) => {
  if (!isOpen || purpose.value !== 'general') return
  if (!wasOpen || !providers.some((provider) => provider.value === createProvider.value && provider.count > 0)) {
    selectCreateProvider(providers.find((provider) => provider.count > 0)?.value ?? 'anthropic')
  }
  if (!formGroupOptions.value.some((group) => group.value === formData.value.group_id)) {
    formData.value.group_id = null
  }
})

// Group dropdown search
const groupSearchQuery = ref('')
const filteredGroupOptions = computed(() => {
  const query = groupSearchQuery.value.trim().toLowerCase()
  const eligible = eligibleGroups.value
  if (!query) return eligible
  return eligible.filter((opt) => {
    return opt.label.toLowerCase().includes(query) ||
      (opt.description && opt.description.toLowerCase().includes(query))
  })
})

const isAbortError = (error: unknown) => {
  if (!error || typeof error !== 'object') return false
  const { name, code } = error as { name?: string; code?: string }
  return name === 'AbortError' || code === 'ERR_CANCELED'
}

const loadApiKeys = async () => {
  abortController?.abort()
  const controller = new AbortController()
  abortController = controller
  const { signal } = controller
  loading.value = true
  usageStats.value = {}
  usageLoading.value = false
  try {
    // Build filters
    const filters: {
      search?: string
      status?: string
      group_id?: number | string
      sort_by?: string
      sort_order?: 'asc' | 'desc'
    } = {}
    if (filterSearch.value) filters.search = filterSearch.value
    if (filterStatus.value) filters.status = filterStatus.value
    if (filterGroupId.value !== '') filters.group_id = filterGroupId.value
    filters.sort_by = sortState.value.sort_by
    filters.sort_order = sortState.value.sort_order

    const response = await keysAPI.list(pagination.value.page, pagination.value.page_size, filters, {
      signal
    })
    if (signal.aborted) return
    listFailed.value = false
    apiKeys.value = response.items
    handleSelectionChange(selectedIds.value)
    pagination.value.total = response.total
    pagination.value.pages = response.pages

    // 用量统计要聚合 30 天的 usage_logs，可能比列表慢很多：不阻塞表格渲染，单独加载
    usageLoading.value = response.items.length > 0
    if (response.items.length > 0) {
      void loadUsageStats(response.items.map((k) => k.id), signal)
    }
  } catch (error) {
    if (isAbortError(error)) {
      return
    }
    if (signal.aborted) return
    listFailed.value = true
    appStore.showError(t('keys.failedToLoad'))
  } finally {
    if (abortController === controller) {
      loading.value = false
    }
  }
}

const loadUsageStats = async (keyIds: number[], signal: AbortSignal) => {
  try {
    const usageResponse = await usageAPI.getDashboardApiKeysUsage(keyIds, { signal })
    if (signal.aborted) return
    usageStats.value = usageResponse?.stats ?? {}
  } catch (e) {
    if (!signal.aborted && !isAbortError(e)) {
      usageStats.value = {}
      console.error('Failed to load usage stats:', e)
    }
  } finally {
    if (!signal.aborted) {
      usageLoading.value = false
    }
  }
}

const loadGroups = async () => {
  groupsFailed.value = false
  try {
    groups.value = await userGroupsAPI.getAvailable()
  } catch (error) {
    groupsFailed.value = true
    console.error('Failed to load groups:', error)
  }
}

const loadUserGroupRates = async () => {
  try {
    userGroupRates.value = await userGroupsAPI.getUserGroupRates()
  } catch (error) {
    console.error('Failed to load user group rates:', error)
  }
}

const loadPublicSettings = async () => {
  try {
    publicSettings.value = await authAPI.getPublicSettings()
  } catch (error) {
    console.error('Failed to load public settings:', error)
  }
}

const openUseKeyModal = (key: ApiKey) => {
  const group = key.group ?? groups.value.find((item) => item.id === key.group_id)
  selectedKey.value = { ...key, group }
  showUseKeyModal.value = true
}

const useCreatedKey = () => {
  const key = createdKey.value
  if (!key) return
  createdKey.value = null
  void nextTick(() => openUseKeyModal(key))
}

const closeUseKeyModal = () => {
  showUseKeyModal.value = false
  selectedKey.value = null
}

const handlePageChange = (page: number) => {
  selectedIds.value = []
  pagination.value.page = page
  loadApiKeys()
}

const handlePageSizeChange = (pageSize: number) => {
  selectedIds.value = []
  pagination.value.page_size = pageSize
  pagination.value.page = 1
  loadApiKeys()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  selectedIds.value = []
  sortState.value.sort_by = key
  sortState.value.sort_order = order
  pagination.value.page = 1
  loadApiKeys()
}

const editKey = (key: ApiKey) => {
  selectedKey.value = key
  const hasIPRestriction = (key.ip_whitelist?.length > 0) || (key.ip_blacklist?.length > 0)
  const hasExpiration = !!key.expires_at
  formData.value = {
    name: key.name,
    aggregate: (key.group_ids?.length ?? 0) > 1,
    group_ids: [...(key.group_ids ?? [])],
    group_id: key.group_id,
    status: key.status === 'quota_exhausted' || key.status === 'expired' ? 'inactive' : key.status,
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: hasIPRestriction,
    ip_whitelist: (key.ip_whitelist || []).join('\n'),
    ip_blacklist: (key.ip_blacklist || []).join('\n'),
    enable_quota: key.quota > 0,
    quota: key.quota > 0 ? key.quota : null,
    enable_rate_limit: (key.rate_limit_5h > 0) || (key.rate_limit_1d > 0) || (key.rate_limit_7d > 0),
    rate_limit_5h: key.rate_limit_5h || null,
    rate_limit_1d: key.rate_limit_1d || null,
    rate_limit_7d: key.rate_limit_7d || null,
    enable_expiration: hasExpiration,
    expiration_preset: 'custom',
    expiration_date: key.expires_at ? formatDateTimeLocal(key.expires_at) : ''
  }
  showEditModal.value = true
}

const toggleKeyStatus = async (key: ApiKey) => {
  const newStatus = key.status === 'active' ? 'inactive' : 'active'
  try {
    await keysAPI.toggleStatus(key.id, newStatus)
    appStore.showSuccess(
      newStatus === 'active' ? t('keys.keyEnabledSuccess') : t('keys.keyDisabledSuccess')
    )
    loadApiKeys()
  } catch (error) {
    appStore.showError(t('keys.failedToUpdateStatus'))
  }
}

const openGroupSelector = (key: ApiKey) => {
  if ((key.group_ids?.length ?? 0) > 1) { editKey(key); return }
  if (groupSelectorKeyId.value === key.id) {
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
  } else {
    const buttonEl = groupButtonRefs.value.get(key.id)
    if (buttonEl) {
      const rect = buttonEl.getBoundingClientRect()
      const dropdownEstHeight = 400 // estimated max dropdown height
      const dropdownEstWidth = Math.min(380, window.innerWidth - 16)
      const spaceBelow = window.innerHeight - rect.bottom
      const spaceAbove = rect.top
      // 夹取 left，避免窄屏下浮层超出视口右缘
      const left = Math.max(8, Math.min(rect.left, window.innerWidth - dropdownEstWidth - 8))

      if (spaceBelow < dropdownEstHeight && spaceAbove > spaceBelow) {
        // Not enough space below, pop upward
        dropdownPosition.value = {
          bottom: window.innerHeight - rect.top + 4,
          left
        }
      } else {
        // Default: pop downward
        dropdownPosition.value = {
          top: rect.bottom + 4,
          left
        }
      }
    }
    groupSelectorKeyId.value = key.id
    groupSearchQuery.value = ''
    void nextTick(() => dropdownRef.value?.querySelector('input')?.focus({ preventScroll: true }))
  }
}

const dismissGroup = () => {
  const keyId = groupSelectorKeyId.value
  groupSelectorKeyId.value = null
  dropdownPosition.value = null
  if (keyId !== null) groupButtonRefs.value.get(keyId)?.focus()
}

const onGroupFocusOut = (event: FocusEvent) => {
  if (event.relatedTarget instanceof Node && !dropdownRef.value?.contains(event.relatedTarget)) {
    if (groupSelectorKeyId.value !== null && groupButtonRefs.value.get(groupSelectorKeyId.value) === event.relatedTarget) return
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
  }
}

const changeGroup = async (key: ApiKey, newGroupId: number | null) => {
  dismissGroup()
  if (key.group_id === newGroupId) return

  try {
    await keysAPI.update(key.id, { group_id: newGroupId })
    appStore.showSuccess(t('keys.groupChangedSuccess'))
    loadApiKeys()
  } catch (error) {
    appStore.showError(t('keys.failedToChangeGroup'))
  }
}

const closeGroupSelector = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  // Check if click is inside the dropdown or the trigger button
  if (!target.closest('.group\\/dropdown') && !dropdownRef.value?.contains(target)) {
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
  }
  if (columnDropdownRef.value && !columnDropdownRef.value.contains(target)) {
    showColumnDropdown.value = false
  }
}

const confirmDelete = (key: ApiKey) => {
  deleteFailed.value = false
  selectedKey.value = key
  showDeleteDialog.value = true
}

const cancelDelete = () => {
  if (deleting.value) return
  showDeleteDialog.value = false
  selectedKey.value = null
}

const handleSubmit = async () => {
  if (submitting.value) return
  if (!showEditModal.value && formData.value.aggregate && groupOptions.value.some(group =>
    group.mediaType && formData.value.group_ids.includes(group.value))) {
    appStore.showError(t('video.oneGroup'))
    return
  }
  if (purpose.value !== 'general' && (mediaBusy.value || groupsFailed.value || formData.value.aggregate || !formGroupOptions.value.some(g => g.value === formData.value.group_id))) {
    appStore.showError(t('keys.groupRequired'))
    return
  }
  // Validate group_id is required
  if (formData.value.aggregate ? formData.value.group_ids.length < 2 : formData.value.group_id === null) {
    appStore.showError(t(formData.value.aggregate ? 'keys.aggregate.required' : 'keys.groupRequired'))
    return
  }

  // Validate custom key if enabled
  if (!showEditModal.value && formData.value.use_custom_key) {
    if (!formData.value.custom_key) {
      appStore.showError(t('keys.customKeyRequired'))
      return
    }
    if (customKeyError.value) {
      appStore.showError(customKeyError.value)
      return
    }
  }

  // Parse IP lists only if IP restriction is enabled
  const parseIPList = (text: string): string[] =>
    text.split('\n').map(ip => ip.trim()).filter(ip => ip.length > 0)
  const ipWhitelist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_whitelist) : []
  const ipBlacklist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_blacklist) : []

  // Calculate quota value (null/empty/0 = unlimited, stored as 0)
  const quota = formData.value.quota && formData.value.quota > 0 ? formData.value.quota : 0

  // Calculate expiration
  let expiresInDays: number | undefined
  let expiresAt: string | null | undefined
  if (formData.value.enable_expiration && formData.value.expiration_date) {
    if (!showEditModal.value) {
      // Create mode: calculate days from date
      const expDate = new Date(formData.value.expiration_date)
      const now = new Date()
      const diffDays = Math.ceil((expDate.getTime() - now.getTime()) / (1000 * 60 * 60 * 24))
      expiresInDays = diffDays > 0 ? diffDays : 1
    } else {
      // Edit mode: use custom date directly
      expiresAt = new Date(formData.value.expiration_date).toISOString()
    }
  } else if (showEditModal.value) {
    // Edit mode: if expiration disabled or date cleared, send empty string to clear
    expiresAt = ''
  }

  // Calculate rate limit values (send 0 when toggle is off)
  const rateLimitData = formData.value.enable_rate_limit ? {
    rate_limit_5h: formData.value.rate_limit_5h && formData.value.rate_limit_5h > 0 ? formData.value.rate_limit_5h : 0,
    rate_limit_1d: formData.value.rate_limit_1d && formData.value.rate_limit_1d > 0 ? formData.value.rate_limit_1d : 0,
    rate_limit_7d: formData.value.rate_limit_7d && formData.value.rate_limit_7d > 0 ? formData.value.rate_limit_7d : 0,
  } : { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }

  submitting.value = true
  try {
    if (showEditModal.value && selectedKey.value) {
      const updates: UpdateApiKeyRequest = {
        name: formData.value.name,
        ...(formData.value.aggregate
          ? { group_ids: formData.value.group_ids }
          : { group_id: formData.value.group_id }),
        ip_whitelist: ipWhitelist,
        ip_blacklist: ipBlacklist,
        quota: quota,
        expires_at: expiresAt,
        rate_limit_5h: rateLimitData.rate_limit_5h,
        rate_limit_1d: rateLimitData.rate_limit_1d,
        rate_limit_7d: rateLimitData.rate_limit_7d,
      }
      if (shouldSubmitEditStatus(selectedKey.value, formData.value.status)) {
        updates.status = formData.value.status
      }
      await keysAPI.update(selectedKey.value.id, updates)
      appStore.showSuccess(t('keys.keyUpdatedSuccess'))
    } else {
      const customKey = formData.value.use_custom_key ? formData.value.custom_key : undefined
      const result = await keysAPI.create(
        formData.value.name,
        formData.value.aggregate ? formData.value.group_ids[0] : formData.value.group_id,
        customKey,
        ipWhitelist,
        ipBlacklist,
        quota,
        expiresInDays,
        { ...rateLimitData, ...(formData.value.aggregate ? { group_ids: formData.value.group_ids } : {}) }
      )
      appStore.showSuccess(t('keys.keyCreatedSuccess'))
      // Only advance tour if active, on submit step, and creation succeeded
      if (onboardingStore.isCurrentStep('[data-tour="key-form-submit"]')) {
        onboardingStore.nextStep(500)
      } else if (result?.key) {
        createdImage.value = purpose.value !== 'imageUse' ? undefined : images.value.find(o => o.group_id === result.group_id && o.model === route?.query.image) ??
          images.value.find(o => o.group_id === result.group_id)
        imageSize.value = createdImage.value && sizes(createdImage.value).includes(String(route?.query.size)) ? String(route?.query.size) : ''
        createdOffer.value = purpose.value !== 'videoUse' ? undefined : formOffers.value.find(o => o.model === incoming.value?.model) ?? formOffers.value[0]
        createdKey.value = result
      }
    }
    closeModals()
    loadApiKeys()
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToSave')
    appStore.showError(errorMsg)
    // Don't advance tour on error
  } finally {
    submitting.value = false
  }
}

/**
 * 处理删除 API Key 的操作
 * 优化：错误处理改进，优先显示后端返回的具体错误消息（如权限不足等），
 * 若后端未返回消息则显示默认的国际化文本
 */
const handleDelete = async () => {
  if (!showDeleteDialog.value || !selectedKey.value || deleting.value) return
  deleting.value = true
  deleteFailed.value = false

  try {
    await keysAPI.delete(selectedKey.value.id)
    appStore.showSuccess(t('keys.keyDeletedSuccess'))
    showDeleteDialog.value = false
    selectedKey.value = null
    if (apiKeys.value.length === 1 && pagination.value.page > 1) pagination.value.page--
    loadApiKeys()
  } catch (error: any) {
    deleteFailed.value = true
    // 优先使用后端返回的错误消息，提供更具体的错误信息给用户
    const errorMsg = error?.message || t('keys.failedToDelete')
    appStore.showError(errorMsg)
  } finally {
    deleting.value = false
  }
}

const closeModals = () => {
  suggestedName.value = ''
  purpose.value = 'general'
  fromPlaza.value = false
  showCreateModal.value = false
  showEditModal.value = false
  selectedKey.value = null
  formData.value = {
    name: '',
    aggregate: false,
    group_ids: [],
    group_id: null,
    status: 'active',
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: false,
    ip_whitelist: '',
    ip_blacklist: '',
    enable_quota: false,
    quota: null,
    enable_rate_limit: false,
    rate_limit_5h: null,
    rate_limit_1d: null,
    rate_limit_7d: null,
    enable_expiration: false,
    expiration_preset: '30',
    expiration_date: ''
  }
}

// Show reset quota confirmation dialog
const confirmResetQuota = () => {
  showResetQuotaDialog.value = true
}

// Set expiration date based on quick select days
const setExpirationDays = (days: number) => {
  formData.value.expiration_preset = days.toString() as '7' | '30' | '90'
  const expDate = new Date()
  expDate.setDate(expDate.getDate() + days)
  formData.value.expiration_date = formatDateTimeLocal(expDate.toISOString())
}

// Reset quota used for an API key
const resetQuotaUsed = async () => {
  const key = selectedKey.value
  if (!key) return
  showResetQuotaDialog.value = false
  try {
    const updatedKey = await keysAPI.update(key.id, { reset_quota: true })
    appStore.showSuccess(t('keys.quotaResetSuccess'))
    key.quota_used = updatedKey.quota_used
    if (key.status !== updatedKey.status) {
      key.status = updatedKey.status
      if (selectedKey.value?.id === key.id) {
        formData.value.status = updatedKey.status === 'active' ? 'active' : 'inactive'
      }
    }
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToResetQuota')
    appStore.showError(errorMsg)
  }
}

// Show reset rate limit confirmation dialog (from edit modal)
const confirmResetRateLimit = () => {
  showResetRateLimitDialog.value = true
}

// Show reset rate limit confirmation dialog (from table row)
const confirmResetRateLimitFromTable = (row: ApiKey) => {
  selectedKey.value = row
  showResetRateLimitDialog.value = true
}

// Reset rate limit usage for an API key
const resetRateLimitUsage = async () => {
  if (!selectedKey.value) return
  showResetRateLimitDialog.value = false
  try {
    await keysAPI.update(selectedKey.value.id, { reset_rate_limit_usage: true })
    appStore.showSuccess(t('keys.rateLimitResetSuccess'))
    // Refresh key data
    await loadApiKeys()
    // Update the editing key with fresh data
    const refreshedKey = apiKeys.value.find(k => k.id === selectedKey.value!.id)
    if (refreshedKey) {
      selectedKey.value = refreshedKey
    }
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToResetRateLimit')
    appStore.showError(errorMsg)
  }
}

const importToCcswitch = (row: ApiKey) => {
  if ((row.group_ids?.length ?? 0) > 1) {prepareCcsImport(row, 'claude'); return}
  const platform = row.group?.platform || 'anthropic'

  if (platform === 'antigravity' || platform === 'openai' || platform === 'composite') {
    pendingCcsRow.value = row
    showCcsClientSelect.value = true
    return
  }
  prepareCcsImport(row, row.group?.platform === 'gemini' ? 'gemini' : 'claude')
}

const prepareCcsImport = async (row: ApiKey, clientType: CcSwitchClientType) => {
  const aggregate = (row.group_ids?.length ?? 0) > 1
  if (!aggregate && !row.group?.model_allowlist?.enabled) {
    executeCcsImport(row, clientType)
    return
  }
  closeCcsModelSelect()
  pendingCcsRow.value = row
  pendingCcsClient.value = clientType
  showCcsModelSelect.value = true
  ccsModelsLoading.value = true
  const controller = new AbortController()
  ccsModelsController = controller
  try {
    const baseUrl = publicSettings.value?.api_base_url || window.location.origin
    const options = await loadCcSwitchModelOptions(aggregate ? ['*'] : row.group?.model_allowlist?.models || [], {
      baseUrl, platform: aggregate ? 'composite' : row.group?.platform, clientType, apiKey: row.key, signal: controller.signal
    })
    if (controller.signal.aborted) return
    ccsModelOptions.value = options
    selectedCcsModel.value = options[0] || ''
    if (!options.length) ccsModelsError.value = t('keys.ccsModelSelect.empty')
  } catch {
    if (!controller.signal.aborted) ccsModelsError.value = t('keys.ccsModelSelect.loadFailed')
  } finally {
    if (!controller.signal.aborted) ccsModelsLoading.value = false
  }
}

const executeCcsImport = (row: ApiKey, clientType: CcSwitchClientType, model?: string) => {
  const baseUrl = publicSettings.value?.api_base_url || window.location.origin
  const platform = (row.group_ids?.length ?? 0) > 1 ? 'composite' : row.group?.platform || 'anthropic'

  const usageScript = CC_SWITCH_USAGE_SCRIPT
  const providerName = (publicSettings.value?.site_name || 'sub2api').trim() || 'sub2api'
  const siteLogo = publicSettings.value?.site_logo?.trim()
  const iconUrl = siteLogo
    ? siteLogo.startsWith('data:image/')
      ? buildGatewayUrl('/api/v1/settings/site-logo')
      : new URL(siteLogo, window.location.origin).toString()
    : undefined
  const deeplink = buildCcSwitchImportDeeplink({
    baseUrl,
    platform,
    clientType,
    providerName,
    apiKey: row.key,
    usageScript,
    iconUrl,
    model
  })

  try {
    window.open(deeplink, '_self')

    // Check if the protocol handler worked by detecting if we're still focused
    setTimeout(() => {
      if (document.hasFocus()) {
        // Still focused means the protocol handler likely failed
        appStore.showError(t('keys.ccSwitchNotInstalled'))
      }
    }, 100)
  } catch (error) {
    appStore.showError(t('keys.ccSwitchNotInstalled'))
  }
}

const handleCcsClientSelect = (clientType: CcSwitchClientType) => {
  const row = pendingCcsRow.value
  closeCcsClientSelect()
  if (row) prepareCcsImport(row, clientType)
}

const closeCcsClientSelect = () => {
  showCcsClientSelect.value = false
  pendingCcsRow.value = null
}

const handleCcsModelSelect = () => {
  if (!ccsModelsLoading.value && pendingCcsRow.value && ccsModelOptions.value.includes(selectedCcsModel.value)) {
    executeCcsImport(pendingCcsRow.value, pendingCcsClient.value, selectedCcsModel.value)
  }
  closeCcsModelSelect()
}

const closeCcsModelSelect = () => {
  ccsModelsController?.abort()
  ccsModelsController = null
  ccsModelsLoading.value = false
  ccsModelsError.value = ''
  showCcsModelSelect.value = false
  pendingCcsRow.value = null
  selectedCcsModel.value = ''
  ccsModelOptions.value = []
}

function formatResetTime(resetAt: string | null): string {
  if (!resetAt) return ''
  const diff = new Date(resetAt).getTime() - now.value.getTime()
  if (diff <= 0) return t('keys.resetNow')
  const days = Math.floor(diff / 86400000)
  const hours = Math.floor((diff % 86400000) / 3600000)
  const mins = Math.floor((diff % 3600000) / 60000)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

const groupsReady = ref(false)
const stopMatching = watch([groupsReady, directoryBusy, imagesBusy], ([ready, busy, loadingImages]) => {
  if (ready && !(route?.query.image ? loadingImages : busy)) {
    stopMatching()
    void matchVideo()
  }
})
onMounted(() => {
  loadSavedColumns()
  loadApiKeys()
  void loadGroups().then(() => { groupsReady.value = true })
  loadUserGroupRates()
  loadPublicSettings()
  document.addEventListener('click', closeGroupSelector)
  resetTimer = setInterval(() => { now.value = new Date() }, 60000)
})

onUnmounted(() => {
  lookup?.abort()
  abortController?.abort()
  ccsModelsController?.abort()
  document.removeEventListener('click', closeGroupSelector)
  if (resetTimer) clearInterval(resetTimer)
})
</script>

<style scoped>
.key-page { gap: 1rem; }
@media (pointer: coarse) {
  .key-page .tide-copy { min-width: 44px; min-height: 44px; }
}
.key-filters {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .625rem;
}
.key-filters > * { min-width: 0; }
.selection-strip, .key-mask, #key-form > .space-y-3, .ccs-choices button {
  border-radius: var(--control-radius);
  background: var(--well);
  color: var(--ink);
}
.selection-strip { padding: .5rem .75rem; border-inline-start: 3px solid var(--swell); }
.key-mask { padding: .35rem .5rem; white-space: nowrap; }
.column-list {
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--control-radius);
  box-shadow: 0 10px 28px rgb(14 44 64 / 15%);
  max-height: min(20rem, 55dvh);
}
.key-tools { display: flex; align-items: stretch; gap: .125rem; }
.key-tools button {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: .25rem;
  min-width: 2.75rem;
  padding: .4rem;
  color: var(--muted);
  border-radius: var(--control-radius);
  transition: background-color .18s var(--ease-tide);
}
.key-tools .key-use, .key-tools button:hover { color: var(--link); background: var(--well); }
.key-tools .key-use { font-weight: 650; padding-inline: .75rem; }
.key-tools .key-delete:hover { @apply bg-red-50 text-red-700 dark:bg-red-950/40 dark:text-red-300; }
#key-form > .space-y-3 { padding: .875rem; }
#key-form [role="switch"]:focus-visible, .key-tools button:focus-visible, .column-list button:focus-visible {
  outline: 2px solid var(--focus);
  outline-offset: -2px;
}
.ccs-choices button { border: 1px solid var(--line); overflow-wrap: anywhere; }
.ccs-choices button:hover { border-color: var(--link); }
@media (min-width: 40rem) {
  .key-filters { grid-template-columns: minmax(0, 2fr) repeat(2, minmax(0, 1fr)) auto; }
}
@media (max-width: 639px) {
  .key-tools { flex-wrap: wrap; }
  .key-tools button { flex-grow: 1; }
}
</style>
