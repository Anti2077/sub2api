<template>
  <AppLayout>
    <AdminListLayout :title="t('admin.redeem.title')" :total="pagination.total" :loading="loading"
      :fields="[searchQuery, filters.type, filters.status]" :failed="failed" :busy="deleting || batchUpdating"
      @reset="resetFilters" @retry="loadCodes">
      <template #filters>
        <div class="flex flex-wrap items-center gap-3">
          <!-- Left: Search + Filters -->
          <div class="min-w-40 flex-1 sm:max-w-64">
            <input
              v-model="searchQuery"
              type="text"
              :aria-label="t('admin.redeem.searchCodes')" :placeholder="t('admin.redeem.searchCodes')"
              class="input"
              @input="handleSearch"
            />
          </div>
          <Select
            v-model="filters.type"
            :options="filterTypeOptions"
            class="w-36"
            @change="applyFilters"
          />
          <Select
            v-model="filters.status"
            :options="filterStatusOptions"
            class="w-36"
            @change="applyFilters"
          />

        </div>
      </template>
      <template #tools>
        <button type="button" class="btn btn-secondary" @click="loadCodes" :disabled="loading || deleting || batchUpdating" :aria-label="t('common.refresh')"><Icon name="refresh" size="md" :class="{ 'motion-safe:animate-spin': loading }" /></button>
        <button ref="issueTrigger" type="button" class="btn btn-primary" @click="showGenerateDialog = true">{{ uncertainBatch ? (locale.startsWith('zh') ? '查看待确认批次' : 'Review batch') : t('admin.redeem.generateCodes') }}</button>
        <RowActions :label="t('admin.redeem.title')">
          <button type="button" class="btn" :disabled="loading || failed" @click="handleExportCodes">{{ t('admin.redeem.exportCsv') }}</button>
        </RowActions>
      </template>
      <template #selection>
        <div v-if="selectedCount" class="card tide-enter flex flex-wrap items-center gap-2 p-3 text-sm">
          <div class="mr-auto" role="status">
            <strong>{{ t('admin.workbench.pageCount', { count: selectedCount }) }}</strong>
            <span class="ml-2 text-xs text-[var(--muted)]">{{ t('admin.workbench.pageOnly') }}</span>
          </div>
          <button type="button" class="btn btn-secondary" @click="clearSelectedCodes">{{ t('admin.redeem.clearSelection') }}</button>
          <button v-if="stockReceipt && eligibleStock.length" type="button" class="btn btn-primary" :disabled="locked"
            @click="saleItems = eligibleStock">{{ locale.startsWith('zh') ? '备码已收款' : 'Record payment' }}</button>
          <button type="button" class="btn btn-primary" data-test="batch-update-open" :disabled="locked" @click="openBatchUpdateDialog">{{ t('admin.redeem.batchUpdate') }}</button>
          <button v-if="canDeleteSelected" type="button" class="btn btn-danger" data-test="delete-selected" :disabled="locked" @click="prepareDeletion(selectedRows)">{{ t('admin.workbench.selectedUnused') }}</button>
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="codes"
          :loading="loading"
          :server-side-sort="true"
          default-sort-key="id"
          default-sort-order="desc"
          @sort="handleSort"
        >
          <template #header-select>
            <input
              data-test="select-all-codes"
              type="checkbox"
              class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500"
              :aria-label="t('rewards.selectPage')" :disabled="locked || !codes.length"
              :indeterminate="selectedCount > 0 && !allVisibleSelected" :checked="allVisibleSelected"
              @click.stop
              @change="toggleSelectAllVisible($event)"
            />
          </template>

          <template #cell-select="{ row }">
            <input
              data-test="select-code"
              type="checkbox"
              class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500"
              :aria-label="t('rewards.manageSelect', { name: `#${row.id}` })" :disabled="locked" :checked="selectedCodeIds.has(row.id)"
              @click.stop
              @change="toggleSelectRow(row.id, $event)"
            />
          </template>

          <template #cell-code="{ value }">
            <div class="flex items-center space-x-2">
              <code class="font-mono text-sm text-gray-900 dark:text-gray-100">{{ value }}</code>
              <button
                @click="copyToClipboard(value)"
                :class="[
                  'flex items-center transition-colors',
                  copiedCode === value
                    ? 'text-green-500'
                    : 'text-gray-400 hover:text-gray-600 dark:hover:text-gray-300'
                ]"
                :title="copiedCode === value ? t('admin.redeem.copied') : t('keys.copyToClipboard')"
              >
                <Icon v-if="copiedCode !== value" name="copy" size="sm" :stroke-width="2" />
                <svg v-else class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-width="2"
                    d="M5 13l4 4L19 7"
                  />
                </svg>
              </button>
            </div>
          </template>

          <template #cell-type="{ value }">
            <span
              :class="[
                'badge',
                value === 'balance'
                  ? 'badge-success'
                  : value === 'subscription'
                    ? 'badge-warning'
                    : 'badge-primary'
              ]"
            >
              {{ t('admin.redeem.types.' + value) }}
            </span>
          </template>

          <template #cell-value="{ value, row }">
            <span class="text-sm font-medium text-gray-900 dark:text-white">
              <template v-if="row.type === 'balance'">${{ value.toFixed(2) }}</template>
              <template v-else-if="row.type === 'subscription'">
                {{ row.validity_days || 30 }} {{ t('admin.redeem.days') }}
                <span v-if="row.group" class="ml-1 text-xs text-gray-500 dark:text-gray-400"
                  >({{ row.group.name }})</span
                >
              </template>
              <template v-else-if="row.type==='card'">{{ t('rewards.cards') }}</template><template v-else>{{ value }}</template>
              <small v-if="row.ledger_stock" class="block">{{ locale.startsWith('zh') ? '备码' : 'Stock' }} {{ row.ledger_stock.unit_cny ? '¥' + row.ledger_stock.unit_cny : '' }}</small>
            </span>
          </template>

          <template #cell-status="{ value }">
            <span
              :class="[
                'badge',
                value === 'unused'
                  ? 'badge-success'
                  : value === 'used'
                    ? 'badge-gray'
                    : 'badge-danger'
              ]"
            >
              {{ t('admin.redeem.status.' + value) }}
            </span>
          </template>

          <template #cell-used_by="{ value, row }">
            <span class="text-sm text-gray-500 dark:text-dark-400">
              {{ row.user?.email || (value ? t('admin.redeem.userPrefix', { id: value }) : '-') }}
            </span>
          </template>

          <template #cell-used_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">{{
              value ? formatDateTime(value) : '-'
            }}</span>
          </template>

          <template #cell-expires_at="{ value, row }">
            <span
              :class="[
                'text-sm',
                row.status === 'expired'
                  ? 'text-red-600 dark:text-red-400'
                  : 'text-gray-500 dark:text-dark-400'
              ]"
            >
              {{ value ? formatDateTime(value) : t('admin.redeem.neverExpires') }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <RowActions :label="`#${row.id}`">
              <button type="button" class="btn" :disabled="locked" @click="copyToClipboard(row.code)"><Icon name="copy" size="sm" />{{ t('keys.copyToClipboard') }}</button>
              <button v-if="row.status === 'unused'" type="button" class="btn text-red-600 dark:text-red-300" :disabled="locked" @click="prepareDeletion([row])"><Icon name="trash" size="sm" />{{ t('common.delete') }}</button>
            </RowActions>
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
    </AdminListLayout>

    <ConfirmDialog :show="!!deleteIds.length" :title="t('admin.redeem.deleteCode')"
      :message="t('admin.workbench.deleteScope', { count: deleteIds.length })" :busy="deleting"
      :confirm-text="t('common.delete')" danger @confirm="confirmDelete" @cancel="deleteIds = []">
      <p class="max-h-40 overflow-auto break-words tide-number">{{ t('admin.workbench.checkTargets', { ids: deleteIds.join(', ') }) }}</p>
      <p v-if="deleteError" role="alert" class="text-red-600 dark:text-red-300">{{ deleteError }}</p>
    </ConfirmDialog>

    <!-- Generate Codes Dialog -->
    <Teleport to="body">
      <div v-if="showGenerateDialog" class="fixed inset-0 z-50 flex items-center justify-center p-3">
        <div class="fixed inset-0 bg-black/50" @click="closeGenerator"></div>
        <div
          role="dialog" aria-modal="true" aria-labelledby="issue-title" ref="issueDialog" tabindex="-1"
          class="relative z-10 max-h-[92dvh] w-full max-w-md overflow-y-auto rounded-xl bg-white p-5 shadow-xl dark:bg-dark-800"
        >
          <h2 id="issue-title" class="mb-4 text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('admin.redeem.generateCodesTitle') }}
          </h2>
          <form @submit.prevent="handleGenerateCodes" class="space-y-4" data-test="generate-codes">
            <fieldset class="space-y-4" :inert="generating || uncertainBatch || undefined" :disabled="generating || uncertainBatch">
            <div>
              <label class="input-label">{{ t('admin.redeem.codeType') }}</label>
              <Select v-model="generateForm.type" :options="typeOptions" />
            </div>
            <!-- 余额/并发类型：显示数值输入 -->
            <div v-if="generateForm.type !== 'subscription' && generateForm.type !== 'invitation'">
              <label class="input-label">
                {{
                  generateForm.type === 'balance'
                    ? t('admin.redeem.amount')
                    : t('admin.redeem.columns.value')
                }}
              </label>
              <input
                v-model.number="generateForm.value"
                type="number"
                :step="generateForm.type === 'balance' ? '0.01' : '1'"
                :min="generateForm.type === 'balance' ? '0.01' : '1'"
                required
                class="input"
              />
            </div>
            <!-- 邀请码类型：显示提示信息 -->
            <div v-if="generateForm.type === 'invitation'" class="rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
              <p class="text-sm text-blue-700 dark:text-blue-300">
                {{ t('admin.redeem.invitationHint') }}
              </p>
            </div>
            <!-- 订阅类型：显示分组选择和有效天数 -->
            <template v-if="generateForm.type === 'subscription'">
              <div>
                <label class="input-label">{{ t('admin.redeem.selectGroup') }}</label>
                <Select
                  v-model="generateForm.group_id"
                  :options="subscriptionGroupOptions"
                  :placeholder="t('admin.redeem.selectGroupPlaceholder')"
                >
                  <template #selected="{ option }">
                    <GroupBadge
                      v-if="option"
                      :name="(option as unknown as GroupOption).label"
                      :platform="(option as unknown as GroupOption).platform"
                      :subscription-type="(option as unknown as GroupOption).subscriptionType"
                      :rate-multiplier="(option as unknown as GroupOption).rate"
                    />
                    <span v-else class="text-gray-400">{{
                      t('admin.redeem.selectGroupPlaceholder')
                    }}</span>
                  </template>
                  <template #option="{ option, selected }">
                    <GroupOptionItem
                      :name="(option as unknown as GroupOption).label"
                      :platform="(option as unknown as GroupOption).platform"
                      :subscription-type="(option as unknown as GroupOption).subscriptionType"
                      :rate-multiplier="(option as unknown as GroupOption).rate"
                      :description="(option as unknown as GroupOption).description"
                      :selected="selected"
                    />
                  </template>
                </Select>
              </div>
              <div>
                <label class="input-label">{{ t('admin.redeem.validityDays') }}</label>
                <input
                  v-model.number="generateForm.validity_days"
                  type="number"
                  min="1"
                  max="36500"
                  required
                  class="input"
                />
              </div>
            </template>
            <div>
              <label class="input-label">{{ t('admin.redeem.codeExpiry') }}</label>
              <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
                <button
                  v-for="option in redeemCodeExpiryOptions"
                  :key="option.value"
                  type="button"
                  @click="generateForm.expiry_option = option.value"
                  :class="[
                    'rounded-lg border px-3 py-2 text-sm transition-colors',
                    generateForm.expiry_option === option.value
                      ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/20 dark:text-primary-300'
                      : 'border-gray-200 text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700'
                  ]"
                >
                  {{ option.label }}
                </button>
              </div>
              <input
                v-if="generateForm.expiry_option === 'custom'"
                v-model.number="generateForm.custom_expiry_days"
                type="number"
                min="1"
                max="3650"
                required
                class="input mt-2"
                :placeholder="t('admin.redeem.customExpiryDays')"
              />
            </div>
            <div>
              <label class="input-label">{{ t('admin.redeem.count') }}</label>
              <input
                v-model.number="generateForm.count"
                type="number"
                min="1"
                max="100"
                required
                class="input"
              />
            </div>
            <template v-if="balancePricing && pricing === 'estimate'">
              <label class="block text-sm">
                {{ isZh ? '本批实收人民币（元）' : 'Cash received for this batch (CNY)' }}
                <input v-model.trim="price" class="input mt-1" inputmode="decimal" autocomplete="off"
                  :placeholder="isZh ? '留空表示未收款' : 'Leave blank if unpaid'"
                  :aria-invalid="invalidPrice" aria-describedby="receipt-hint" />
              </label>
              <p id="receipt-hint" class="text-sm" :role="invalidPrice ? 'alert' : undefined">
                {{ invalidPrice ? (isZh ? '请输入非负金额，最多两位小数。' : 'Enter a non-negative amount with up to two decimals.')
                  : (isZh ? '留空为未收款，填 0 表示确认零元。' : 'Blank means unpaid. Enter 0 for a confirmed zero payment.') }}
              </p>
              <p v-if="quoting" role="status">{{ isZh ? '正在估算…' : 'Calculating…' }}</p>
              <p v-if="quoteFailed" role="alert">{{ isZh ? '估算失败，请核对输入并重试。' : 'Preview failed. Check the inputs and retry.' }}</p>
              <p v-if="quoteExpired" role="alert">{{ isZh ? '预览已过期，请重新预览。' : 'Preview expired. Preview again.' }}</p>
              <CodeBatchEstimate v-if="quote" :count="generateForm.count" :face="quote.face_value_cny" :credit="quote.face_value_credit"
                :received="quote.received_amount_cny" :unpaid="!price" :cost="quote.estimated_cost_cny"
                :margin="quote.gross_margin_cny" :loss-warning="quote.loss_warning"
                :basis="quote.report_version === 'redeem-estimate-v1-pending-basis'
                  ? (isZh ? '面值按站内额度显示。缺少成本换算依据，暂时无法判断盈亏。' : 'Face value is in site credits. Cost data is missing, so profit or loss is unknown.')
                  : quote.warning || (isZh ? '成本与毛利仅为预估，不计入凭证成本。' : 'Cost and profit are estimates only.')" />
              <details v-if="quote && quote.allocations.length > 1" class="text-sm">
                <summary class="cursor-pointer">{{ isZh ? '查看逐码分摊' : 'Per-code allocation' }}</summary>
                <table class="mt-2 w-full table-fixed text-right tabular-nums">
                  <thead><tr><th scope="col">#</th><th scope="col">{{ isZh ? '面值' : 'Face value' }}</th><th scope="col">{{ isZh ? '实收' : 'Received' }}</th></tr></thead>
                  <tbody><tr v-for="(item,i) in quote.allocations" :key="i" class="break-all">
                    <th scope="row">{{ i + 1 }}</th>
                    <td>{{ displayAmount(item.face_value_cny) ?? displayCredit(quote.payload?.credit, isZh) ?? (isZh ? '待核' : 'Pending') }}</td>
                    <td>{{ displayAmount(item.received_amount_cny) ?? (isZh ? '未收款' : 'Unpaid') }}</td>
                  </tr></tbody>
                </table>
              </details>
            </template>
            <CodePriceField v-if="balancePricing && pricing === 'on'" v-model:price="price"
              v-model:mode="mode" :count="generateForm.count" />
            </fieldset>
            <p v-if="balancePricing && pricing === 'off'" class="text-sm">
              {{ locale.startsWith('zh') ? '当前仅生成兑换码，不记录售价。' : 'Code only. No price recorded.' }}
            </p>
            <button v-if="balancePricing && pricing === 'failed'" type="button" class="btn" @click="checkPricing">
              {{ locale.startsWith('zh') ? '售价设置读取失败，点击重试' : 'Price settings unavailable. Retry' }}
            </button>
            <p v-if="conflictingBatch" role="alert">{{ locale.startsWith('zh') ? '批次号冲突，请先核对发码流水，不要重新发码。' : 'Batch conflict. Verify issuance before continuing.' }}</p>
            <p v-else-if="uncertainBatch" role="alert">{{ locale.startsWith('zh') ? '结果待查。原单重试会先查结果，未找到才重试。' : 'Check the original batch. Retry only if not found.' }}</p>
            <div class="flex justify-end gap-3 pt-2">
              <button type="button" :disabled="generating" @click="closeGenerator" class="btn btn-secondary">
                {{ uncertainBatch ? (locale.startsWith('zh') ? '暂时收起' : 'Minimize') : t('common.cancel') }}
              </button>
              <button type="submit" :disabled="!canGenerate" class="btn btn-primary">
                {{ generating ? t('admin.redeem.generating') : uncertainBatch ? (locale.startsWith('zh') ? '原单重试' : 'Retry batch') : needsPreview ? (isZh ? '预览核算' : 'Preview batch') : t('admin.redeem.generate') }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>

    <BaseDialog v-if="saleItems.length" :show="true" :title="locale.startsWith('zh') ? '备码收款' : 'Stock payment'"
      :close-on-escape="!saleLocked" :show-close-button="!saleLocked" @close="closeStock">
      <StockReceipt :items="saleItems" @lock="saleLocked = $event" @saved="stockSaved" />
    </BaseDialog>
    <BaseDialog :show="showBatchUpdateDialog" :title="t('admin.redeem.batchUpdateTitle')"
      :close-on-escape="!batchUpdating" :show-close-button="!batchUpdating" @close="closeBatchUpdateDialog">
          <p class="mb-2 text-sm">{{ t('admin.redeem.selectedCount', { count: batchIds.length }) }}</p>
          <p class="mb-4 max-h-32 overflow-auto break-words text-sm tide-number">{{ t('admin.workbench.checkTargets', { ids: batchIds.join(', ') }) }}</p>
          <form data-test="batch-update-form" :inert="batchUpdating" class="space-y-4" @submit.prevent="handleBatchUpdate">
            <div class="space-y-2">
              <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
                <input
                  data-test="batch-field-status"
                  v-model="batchUpdateForm.update_status"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                />
                {{ t('admin.redeem.batchFields.status') }}
              </label>
              <Select
                v-if="batchUpdateForm.update_status"
                v-model="batchUpdateForm.status"
                data-test="batch-status-select"
                :options="batchStatusOptions"
              />
            </div>

            <div class="space-y-2">
              <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
                <input
                  v-model="batchUpdateForm.update_expires_at"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                />
                {{ t('admin.redeem.batchFields.expiresAt') }}
              </label>
              <template v-if="batchUpdateForm.update_expires_at">
                <Select v-model="batchUpdateForm.expires_mode" :options="batchExpiryModeOptions" />
                <input
                  v-if="batchUpdateForm.expires_mode === 'custom'"
                  v-model="batchUpdateForm.expires_at_local"
                  type="datetime-local"
                  class="input"
                />
                <p v-if="batchUpdateForm.expires_mode === 'custom'" class="input-hint">
                  {{ t('admin.redeem.localTimeZoneHint', { timezone: browserTimeZone }) }}
                </p>
              </template>
            </div>

            <div class="space-y-2">
              <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
                <input
                  data-test="batch-field-notes"
                  v-model="batchUpdateForm.update_notes"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                />
                {{ t('admin.redeem.batchFields.notes') }}
              </label>
              <textarea
                v-if="batchUpdateForm.update_notes"
                data-test="batch-notes-input"
                v-model="batchUpdateForm.notes"
                rows="3"
                class="input"
                :placeholder="t('admin.redeem.batchNotesPlaceholder')"
              ></textarea>
            </div>

            <div class="space-y-2">
              <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
                <input
                  v-model="batchUpdateForm.update_group_id"
                  type="checkbox"
                  class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                />
                {{ t('admin.redeem.batchFields.group') }}
              </label>
              <Select
                v-if="batchUpdateForm.update_group_id"
                v-model="batchUpdateForm.group_id"
                :options="batchGroupOptions"
                :placeholder="t('admin.redeem.selectGroupPlaceholder')"
              />
            </div>

            <div class="flex justify-end gap-3 pt-2">
              <button type="button" @click="closeBatchUpdateDialog" class="btn btn-secondary">
                {{ t('common.cancel') }}
              </button>
              <button
                data-test="batch-update-submit"
                type="submit"
                :disabled="batchUpdating"
                class="btn btn-primary"
              >
                {{ batchUpdating ? t('common.submitting') : t('admin.redeem.batchUpdate') }}
              </button>
            </div>
          </form>
    </BaseDialog>

    <!-- Generated Codes Result Dialog -->
    <Teleport to="body">
      <div v-if="showResultDialog" class="fixed inset-0 z-50 flex items-center justify-center p-4">
        <div class="fixed inset-0 bg-black/50" @click="closeResultDialog"></div>
        <div ref="resultDialog" role="dialog" aria-modal="true" aria-labelledby="issued-title" tabindex="-1"
          class="relative z-10 w-full max-w-lg rounded-xl bg-white shadow-xl dark:bg-dark-800">
          <!-- Header -->
          <div
            class="flex items-center justify-between border-b border-gray-200 px-5 py-4 dark:border-dark-600"
          >
            <div class="flex items-center gap-3">
              <div
                class="flex h-10 w-10 items-center justify-center rounded-full bg-green-100 dark:bg-green-900/30"
              >
                <svg
                  class="h-5 w-5 text-green-600 dark:text-green-400"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-width="2"
                    d="M5 13l4 4L19 7"
                  />
                </svg>
              </div>
              <div>
                <h2 id="issued-title" class="text-base font-semibold text-gray-900 dark:text-white">
                  {{ t('admin.redeem.generatedSuccessfully') }}
                </h2>
                <p class="text-sm text-gray-500 dark:text-gray-400">
                  {{ t('admin.redeem.codesCreated', { count: generatedCodes.length }) }}
                </p>
              </div>
            </div>
            <button
              @click="closeResultDialog"
              :aria-label="t('common.close')"
              class="rounded-lg p-1.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
            >
              <Icon name="x" size="md" :stroke-width="2" />
            </button>
          </div>
          <!-- Content -->
          <div class="p-5">
            <div class="relative">
              <textarea
                readonly
                :value="generatedCodesText"
                :style="{ height: textareaHeight }"
                class="w-full resize-none rounded-lg border border-gray-200 bg-gray-50 p-3 font-mono text-sm text-gray-800 focus:outline-none dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200"
              ></textarea>
            </div>
          </div>
          <!-- Footer -->
          <div
            class="flex justify-end gap-2 rounded-b-xl border-t border-gray-200 bg-gray-50 px-5 py-4 dark:border-dark-600 dark:bg-dark-700/50"
          >
            <button
              @click="copyGeneratedCodes"
              :class="[
                'btn flex items-center gap-2 transition-all',
                copiedAll ? 'btn-success' : 'btn-secondary'
              ]"
            >
              <Icon v-if="!copiedAll" name="copy" size="sm" :stroke-width="2" />
              <svg v-else class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M5 13l4 4L19 7"
                />
              </svg>
              {{ copiedAll ? t('admin.redeem.copied') : t('admin.redeem.copyAll') }}
            </button>
            <button @click="downloadGeneratedCodes" class="btn btn-primary flex items-center gap-2">
              <Icon name="download" size="sm" :stroke-width="2" />
              {{ t('admin.redeem.download') }}
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { useTableSelection } from '@/composables/useTableSelection'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { adminAPI } from '@/api/admin'
import {
  formatDateTime,
  getBrowserTimeZone,
  parseDateTimeLocalInput
} from '@/utils/format'
import type {
  RedeemCode,
  RedeemCodeType,
  Group,
  GroupPlatform,
  SubscriptionType,
  BatchUpdateRedeemCodeFields
} from '@/types'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import AdminListLayout from '@/components/admin/AdminListLayout.vue'
import RowActions from '@/components/admin/RowActions.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import Icon from '@/components/icons/Icon.vue'

import CodeBatchEstimate from './CodeBatchEstimate.vue'
import { batchDraft, previewBatch, generateBatch, batchReceipt, validUntil, type BatchQuote } from '@/api/admin/redeemEstimate'
import { displayAmount, displayCredit } from '@/api/admin/costEstimate'
import CodePriceField from './CodePriceField.vue'
import StockReceipt from './StockReceipt.vue'
import {
  stockTargets, type StockTarget, unitCents, pricingMode, stockReceiptEnabled, issuePricedCodes, operationKey,
  type PriceMode, batchStorageKey, confirmedCodes, lookupOperation, unresolvedWrite, keyConflict
} from '@/api/admin/ownerLedger'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { copyToClipboard: clipboardCopy } = useClipboard()
const browserTimeZone = getBrowserTimeZone()

interface GroupOption {
  value: number
  label: string
  description: string | null
  platform: GroupPlatform
  subscriptionType: SubscriptionType
  rate: number
}

const showGenerateDialog = ref(false)
const showResultDialog = ref(false)
const issueTrigger = ref<HTMLButtonElement>()
const issueDialog = ref<HTMLElement>()
const resultDialog = ref<HTMLElement>()

function dialogControls(dialog: HTMLElement) {
  return Array.from(dialog.querySelectorAll<HTMLElement>(
    'button, input, select, textarea, a[href], summary, [tabindex]'
  )).filter(el => el.tabIndex >= 0 && !el.matches(':disabled, input[type="hidden"]') &&
    !el.closest('[inert], [hidden]') && getComputedStyle(el).display !== 'none' &&
    getComputedStyle(el).visibility !== 'hidden')
}

watch([showGenerateDialog, showResultDialog], ([issuing, issued], _, onCleanup) => {
  const dialog = issued ? resultDialog.value : issuing ? issueDialog.value : undefined
  if (!dialog) {
    issueTrigger.value?.focus()
    return
  }
  const initial = dialogControls(dialog)[0] ?? dialog
  initial.focus()
  function handleKey(event: KeyboardEvent) {
    // A teleported select handles its own Escape. Disabled controls may drop focus to body.
    if (event.defaultPrevented || !dialog) return
    if (event.key === 'Escape' && !event.isComposing) {
      if (event.target !== document.body && !dialog.contains(event.target as Node)) return
      event.preventDefault()
      if (issued) closeResultDialog()
      else closeGenerator()
    } else if (event.key === 'Tab') {
      const controls = dialogControls(dialog)
      const index = controls.findIndex(el => el === document.activeElement)
      if (index < 0 || (event.shiftKey ? index === 0 : index === controls.length - 1)) {
        event.preventDefault()
        const target = controls[event.shiftKey ? controls.length - 1 : 0] ?? dialog
        target.focus()
      }
    }
  }
  document.addEventListener('keydown', handleKey)
  onCleanup(() => document.removeEventListener('keydown', handleKey))
}, { flush: 'post' })

const generatedCodes = ref<RedeemCode[]>([])
const subscriptionGroups = ref<Group[]>([])

// 订阅类型分组选项
const subscriptionGroupOptions = computed(() => {
  return subscriptionGroups.value
    .filter((g) => g.subscription_type === 'subscription')
    .map((g) => ({
      value: g.id,
      label: g.name,
      description: g.description,
      platform: g.platform,
      subscriptionType: g.subscription_type,
      rate: g.rate_multiplier
    }))
})

const batchGroupOptions = computed(() => [
  { value: null, label: t('admin.redeem.clearGroup') },
  ...subscriptionGroupOptions.value
])

const generatedCodesText = computed(() => {
  return generatedCodes.value.map((code) => code.code).join('\n')
})

const textareaHeight = computed(() => {
  const lineCount = generatedCodes.value.length
  const lineHeight = 24 // approximate line height in px
  const padding = 24 // top + bottom padding
  const minHeight = 60
  const maxHeight = 240
  const calculatedHeight = Math.min(
    Math.max(lineCount * lineHeight + padding, minHeight),
    maxHeight
  )
  return `${calculatedHeight}px`
})

const copiedAll = ref(false)

const closeResultDialog = () => {
  showResultDialog.value = false
  generatedCodes.value = []
  copiedAll.value = false
}

const copyGeneratedCodes = async () => {
  const success = await clipboardCopy(generatedCodesText.value, t('admin.redeem.copied'))
  if (success) {
    copiedAll.value = true
    setTimeout(() => {
      copiedAll.value = false
    }, 2000)
  }
}

const downloadGeneratedCodes = () => {
  const blob = new Blob([generatedCodesText.value], { type: 'text/plain' })
  const url = window.URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `redeem-codes-${new Date().toISOString().split('T')[0]}.txt`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  window.URL.revokeObjectURL(url)
}

const columns = computed<Column[]>(() => [
  { key: 'select', label: '' },
  { key: 'code', label: t('admin.redeem.columns.code') },
  { key: 'type', label: t('admin.redeem.columns.type'), sortable: true },
  { key: 'value', label: t('admin.redeem.columns.value'), sortable: true },
  { key: 'status', label: t('admin.redeem.columns.status'), sortable: true },
  { key: 'used_by', label: t('admin.redeem.columns.usedBy') },
  { key: 'used_at', label: t('admin.redeem.columns.usedAt'), sortable: true },
  { key: 'expires_at', label: t('admin.redeem.columns.expiresAt'), sortable: true },
  { key: 'actions', label: t('admin.redeem.columns.actions') }
])

const typeOptions = computed(() => [
  { value: 'balance', label: t('admin.redeem.balance') },
  { value: 'concurrency', label: t('admin.redeem.concurrency') },
  { value: 'subscription', label: t('admin.redeem.subscription') },
  { value: 'invitation', label: t('admin.redeem.invitation') }
])

const filterTypeOptions = computed(() => [
  { value: 'card', label: t('rewards.cards') },
  { value: '', label: t('admin.redeem.allTypes') },
  { value: 'balance', label: t('admin.redeem.balance') },
  { value: 'concurrency', label: t('admin.redeem.concurrency') },
  { value: 'subscription', label: t('admin.redeem.subscription') },
  { value: 'invitation', label: t('admin.redeem.invitation') }
])

const filterStatusOptions = computed(() => [
  { value: '', label: t('admin.redeem.allStatus') },
  { value: 'unused', label: t('admin.redeem.unused') },
  { value: 'used', label: t('admin.redeem.used') },
  { value: 'expired', label: t('admin.redeem.status.expired') },
  { value: 'disabled', label: t('admin.redeem.status.disabled') }
])

const batchStatusOptions = computed(() => [
  { value: 'unused', label: t('admin.redeem.status.unused') },
  { value: 'disabled', label: t('admin.redeem.status.disabled') }
])

const batchExpiryModeOptions = computed(() => [
  { value: 'clear', label: t('admin.redeem.neverExpires') },
  { value: 'custom', label: t('admin.redeem.customExpiry') }
])

const codes = ref<RedeemCode[]>([])
const loading = ref(false)
const generating = ref(false)
const batchUpdating = ref(false)
const searchQuery = ref('')
const filters = reactive({
  type: '',
  status: ''
})
const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0
})
const sortState = reactive({
  sort_by: 'id',
  sort_order: 'desc' as 'asc' | 'desc'
})

let abortController: AbortController | null = null

const failed = ref(false)
const deleting = ref(false)
const deleteError = ref('')
const deleteIds = ref<number[]>([])
const batchIds = ref<number[]>([])
const locked = computed(() => loading.value || failed.value || deleting.value || batchUpdating.value)
const showBatchUpdateDialog = ref(false)
const copiedCode = ref<string | null>(null)

const {
  selectedSet: selectedCodeIds,
  selectedCount,
  allVisibleSelected,
  select,
  deselect,
  clear: clearSelectedCodes,
  toggleVisible
} = useTableSelection<RedeemCode>({
  rows: codes,
  getId: (code) => code.id
})

const selectedRows = computed(() => codes.value.filter(row => selectedCodeIds.value.has(row.id)))
const eligibleStock = computed(() => selectedRows.value.length === selectedCount.value ? stockTargets(selectedRows.value) : [])
const stockReceipt = ref(false)
let stockRequest: AbortController | undefined
watch(eligibleStock, (rows, _, cleanup) => {
  stockRequest?.abort()
  stockReceipt.value = false
  if (!rows.length) return
  const request = new AbortController()
  stockRequest = request
  cleanup(() => request.abort())
  void stockReceiptEnabled(request.signal).then(enabled => {
    if (!request.signal.aborted) stockReceipt.value = enabled
  }).catch(() => { if (!request.signal.aborted) stockReceipt.value = false })
})
const saleItems = ref<StockTarget[]>([])
const saleLocked = ref(false)
function closeStock() {
  if (!saleLocked.value) saleItems.value = []
}
function stockSaved() {
  saleItems.value = []
  saleLocked.value = false
  appStore.showSuccess(locale.value.startsWith('zh') ? '已计入实收' : 'Receipt recorded')
  void loadCodes()
}
const canDeleteSelected = computed(() => selectedCount.value > 0 && selectedRows.value.length === selectedCount.value && selectedRows.value.every(row => row.status === 'unused'))

const batchUpdateForm = reactive({
  update_status: false,
  status: 'disabled' as 'unused' | 'disabled',
  update_expires_at: false,
  expires_mode: 'clear' as 'clear' | 'custom',
  expires_at_local: '',
  update_notes: false,
  notes: '',
  update_group_id: false,
  group_id: null as number | null
})

type RedeemCodeExpiryOption = 'never' | '1' | '3' | '7' | 'custom'

const redeemCodeExpiryOptions = computed<{ value: RedeemCodeExpiryOption; label: string }[]>(() => [
  { value: 'never', label: t('admin.redeem.neverExpires') },
  { value: '1', label: t('admin.redeem.expiryPresetDays', { days: 1 }) },
  { value: '3', label: t('admin.redeem.expiryPresetDays', { days: 3 }) },
  { value: '7', label: t('admin.redeem.expiryPresetDays', { days: 7 }) },
  { value: 'custom', label: t('admin.redeem.customExpiry') }
])

const generateForm = reactive({
  type: 'balance' as RedeemCodeType,
  value: 10,
  count: 1,
  group_id: null as number | null,
  validity_days: 30,
  expiry_option: 'never' as RedeemCodeExpiryOption,
  custom_expiry_days: 7
})

const balancePricing = computed(() => generateForm.type === 'balance')
const price = ref('')
const mode = ref<PriceMode>('paid')
const pricing = ref<'loading' | 'on' | 'off' | 'estimate' | 'failed'>('loading')
const uncertainBatch = ref(false)
const conflictingBatch = ref(false)
let priceRequest: AbortController | undefined
let batchKey = ''
let storageKey = ''

const isZh = computed(() => locale.value.startsWith('zh'))
const quote = ref<BatchQuote>()
const quoting = ref(false)
const quoteFailed = ref(false)
const quoteExpired = ref(false)
let quoteRequest: AbortController | undefined
const invalidPrice = computed(() => !!price.value && !/^\d+(\.\d{1,2})?$/.test(price.value))
const draft = computed(() => batchDraft(generateForm.count, generateForm.value, getRedeemCodeExpiresInDays(), price.value))
const needsPreview = computed(() => balancePricing.value && pricing.value === 'estimate' && !quote.value && !uncertainBatch.value)

watch([showGenerateDialog, balancePricing, pricing, price, () => generateForm.count, () => generateForm.value,
  () => generateForm.expiry_option, () => generateForm.custom_expiry_days], () => {
  quoteRequest?.abort()
  if (!uncertainBatch.value) quote.value = undefined
  quoteExpired.value = false
  quoting.value = false
  quoteFailed.value = false
}, { flush: 'sync' })

async function loadPreview() {
  if (!draft.value || quoting.value) return
  quoteFailed.value = false
  quoteExpired.value = false
  quoting.value = true
  const request = new AbortController()
  quoteRequest = request
  try {
    const result = await previewBatch(draft.value, request.signal)
    if (!request.signal.aborted) quote.value = result
  } catch {
    if (!request.signal.aborted) quoteFailed.value = true
  } finally {
    if (!request.signal.aborted) quoting.value = false
  }
}

function restoreBatch(protocol: 'on' | 'estimate') {
  storageKey = batchStorageKey()
  const raw = sessionStorage.getItem(storageKey)
  if (!raw) return
  const saved = JSON.parse(raw)
  if ((saved.protocol ?? 'on') !== protocol || !/^[a-f0-9]{32}$/.test(saved.key) || !['gift','stock','paid'].includes(saved.mode) ||
    !Number.isInteger(saved.count) || saved.count < 1 || saved.count > 100 || !Number.isFinite(saved.value) || saved.value <= 0 ||
    typeof saved.price !== 'string' || (saved.days != null && (!Number.isInteger(saved.days) || saved.days < 1 || saved.days > 3650))) {
    throw new Error('Invalid pending batch')
  }
  batchKey = saved.key
  conflictingBatch.value = saved.conflict === true
  mode.value = saved.mode
  price.value = saved.price
  generateForm.count = saved.count
  generateForm.value = saved.value
  generateForm.expiry_option = saved.days ? 'custom' : 'never'
  generateForm.custom_expiry_days = saved.days ?? 7
  uncertainBatch.value = true
}
const canGenerate = computed(() => !generating.value && !quoting.value && !conflictingBatch.value &&
  (!balancePricing.value || pricing.value === 'off' || (pricing.value === 'estimate' && !!draft.value) ||
  (pricing.value === 'on' && (mode.value === 'gift' || (mode.value === 'stock' && !price.value) || !!unitCents(price.value)))))

function closeGenerator() {
  if (!generating.value) showGenerateDialog.value = false
}

async function checkPricing() {
  priceRequest?.abort()
  const request = new AbortController()
  priceRequest = request
  pricing.value = 'loading'
  let pending = false
  try {
    pending = !!localStorage.getItem('auth_user') && !!sessionStorage.getItem(batchStorageKey())
    const protocol = await pricingMode(request.signal)
    if (request.signal.aborted) return
    if (protocol !== 'off') restoreBatch(protocol)
    else if (pending) {
      throw new Error('Pending batch requires delivery permission')
    }
    pricing.value = protocol
  } catch (error) {
    if (!request.signal.aborted) pricing.value = !pending && (error as {status?:number}).status === 403 ? 'off' : 'failed'
  }
}

watch([showGenerateDialog, balancePricing], ([open, balance]) => {
  priceRequest?.abort()
  if (uncertainBatch.value) return
  price.value = ''
  mode.value = 'paid'
  batchKey = ''
  if (open && balance) void checkPricing()
})
onUnmounted(() => { quoteRequest?.abort(); priceRequest?.abort(); stockRequest?.abort() })

// 监听类型变化，邀请码类型时自动设置 value 为 0
watch(
  () => generateForm.type,
  (newType) => {
    if (newType === 'invitation') {
      generateForm.value = 0
    } else if (generateForm.value === 0) {
      generateForm.value = 10
    }
  }
)

const buildRedeemQueryFilters = () => ({
  type: (filters.type || undefined) as RedeemCodeType | undefined,
  status: (filters.status || undefined) as 'used' | 'expired' | 'unused' | 'disabled' | undefined,
  search: searchQuery.value || undefined,
  sort_by: sortState.sort_by,
  sort_order: sortState.sort_order
})

const loadCodes = async () => {
  clearTimeout(searchTimeout)
  clearSelectedCodes()
  failed.value = false
  if (abortController) {
    abortController.abort()
  }
  const currentController = new AbortController()
  abortController = currentController
  loading.value = true
  try {
    const response = await adminAPI.redeem.list(
      pagination.page,
      pagination.page_size,
      buildRedeemQueryFilters(),
      {
        signal: currentController.signal
      }
    )
    if (currentController.signal.aborted) {
      return
    }
    codes.value = response.items
    pagination.total = response.total
    pagination.pages = response.pages
  } catch (error: any) {
    if (
      currentController.signal.aborted ||
      error?.name === 'AbortError' ||
      error?.code === 'ERR_CANCELED'
    ) {
      return
    }
    failed.value = true
    appStore.showError(t('admin.redeem.failedToLoad'))
    console.error('Error loading redeem codes:', error)
  } finally {
    if (abortController === currentController && !currentController.signal.aborted) {
      loading.value = false
      abortController = null
    }
  }
}

let searchTimeout: ReturnType<typeof setTimeout>
function applyFilters() {
  pagination.page = 1
  void loadCodes()
}
function resetFilters() {
  searchQuery.value = filters.type = filters.status = ''
  applyFilters()
}
function handleSearch() {
  clearTimeout(searchTimeout)
  abortController?.abort()
  clearSelectedCodes()
  loading.value = true
  searchTimeout = setTimeout(applyFilters, 300)
}

const handlePageChange = (page: number) => {
  pagination.page = page
  loadCodes()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize
  pagination.page = 1
  loadCodes()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  sortState.sort_by = key
  sortState.sort_order = order
  pagination.page = 1
  loadCodes()
}

const toggleSelectRow = (id: number, event: Event) => {
  const target = event.target as HTMLInputElement
  if (target.checked) {
    select(id)
    return
  }
  deselect(id)
}

const toggleSelectAllVisible = (event: Event) => {
  const target = event.target as HTMLInputElement
  toggleVisible(target.checked)
}

const getRedeemCodeExpiresInDays = () => {
  if (generateForm.expiry_option === 'never') {
    return undefined
  }
  if (generateForm.expiry_option === 'custom') {
    if (
      !Number.isFinite(generateForm.custom_expiry_days) ||
      generateForm.custom_expiry_days < 1
    ) {
      return null
    }
    return Math.floor(generateForm.custom_expiry_days)
  }
  return Number(generateForm.expiry_option)
}

const toDatetimeLocalInputValue = (date: Date) => {
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(
    date.getHours()
  )}:${pad(date.getMinutes())}`
}

const resetBatchUpdateForm = () => {
  batchUpdateForm.update_status = false
  batchUpdateForm.status = 'disabled'
  batchUpdateForm.update_expires_at = false
  batchUpdateForm.expires_mode = 'clear'
  batchUpdateForm.expires_at_local = toDatetimeLocalInputValue(
    new Date(Date.now() + 24 * 60 * 60 * 1000)
  )
  batchUpdateForm.update_notes = false
  batchUpdateForm.notes = ''
  batchUpdateForm.update_group_id = false
  batchUpdateForm.group_id = null
}

const openBatchUpdateDialog = () => {
  if (selectedCount.value === 0) {
    appStore.showInfo(t('admin.redeem.selectCodesFirst'))
    return
  }
  if (locked.value) return
  batchIds.value = selectedRows.value.map(row => row.id)
  resetBatchUpdateForm()
  showBatchUpdateDialog.value = true
}

const closeBatchUpdateDialog = () => {
  if (batchUpdating.value) return
  showBatchUpdateDialog.value = false
}

const buildBatchUpdateFields = (): BatchUpdateRedeemCodeFields | null => {
  const fields: BatchUpdateRedeemCodeFields = {}

  if (batchUpdateForm.update_status) {
    fields.status = batchUpdateForm.status
  }
  if (batchUpdateForm.update_expires_at) {
    if (batchUpdateForm.expires_mode === 'clear') {
      fields.expires_at = null
    } else {
      const expiresAt = parseDateTimeLocalInput(batchUpdateForm.expires_at_local)
      if (expiresAt === null) {
        appStore.showError(t('admin.redeem.expiryDateRequired'))
        return null
      }
      fields.expires_at = new Date(expiresAt * 1000).toISOString()
    }
  }
  if (batchUpdateForm.update_notes) {
    fields.notes = batchUpdateForm.notes
  }
  if (batchUpdateForm.update_group_id) {
    fields.group_id =
      batchUpdateForm.group_id == null ? null : Number(batchUpdateForm.group_id)
  }

  return Object.keys(fields).length > 0 ? fields : null
}

const handleGenerateCodes = async () => {
  if (!canGenerate.value) return
  // 订阅类型必须选择分组
  if (generateForm.type === 'subscription' && !generateForm.group_id) {
    appStore.showError(t('admin.redeem.groupRequired'))
    return
  }

  const expiresInDays = getRedeemCodeExpiresInDays()
  if (expiresInDays === null) {
    appStore.showError(t('admin.redeem.expiryDaysRequired'))
    return
  }

  if (needsPreview.value) return loadPreview()
  if (!uncertainBatch.value && quote.value && !validUntil(quote.value)) {
    quote.value = undefined
    quoteExpired.value = true
    return
  }
  generating.value = true
  try {
    const estimated = balancePricing.value && pricing.value === 'estimate'
    const priced = estimated || (balancePricing.value && pricing.value === 'on')
    if (priced && storageKey !== batchStorageKey()) throw new Error('Actor changed')
    if (priced && !batchKey) {
      const key = operationKey()
      if (sessionStorage.getItem(storageKey)) throw new Error('Pending batch')
      sessionStorage.setItem(storageKey, JSON.stringify({
        key, protocol: pricing.value, mode: mode.value, price: price.value, count: generateForm.count, value: generateForm.value, days: expiresInDays
      }))
      batchKey = key
    }
    const previous = uncertainBatch.value ? await lookupOperation(estimated ? 'redeem-batches' : 'owner-codes', batchKey) : null
    if (priced && storageKey !== batchStorageKey()) throw new Error('Actor changed')
    if (estimated && !previous && (!quote.value || !validUntil(quote.value))) {
      // Only an explicit not_found permits returning to preview after reload or expiry.
      if (uncertainBatch.value) {
        sessionStorage.removeItem(storageKey)
        uncertainBatch.value = false
        batchKey = ''
      }
      quote.value = undefined
      quoteExpired.value = true
      return
    }
    const result = previous
      ? estimated ? batchReceipt(previous, draft.value!, quote.value) : confirmedCodes(previous, generateForm.count, generateForm.value)
      : estimated ? await generateBatch(draft.value!, batchKey, quote.value!)
      : priced ? await issuePricedCodes(generateForm.count, generateForm.value, expiresInDays, {
      mode: mode.value,
      unit_cny: mode.value === 'gift' ? '0.00' : price.value ? (unitCents(price.value)! / 100).toFixed(2) : null
    }, batchKey) : await adminAPI.redeem.generate(
      generateForm.count,
      generateForm.type,
      generateForm.value,
      generateForm.type === 'subscription' ? generateForm.group_id : undefined,
      generateForm.type === 'subscription' ? generateForm.validity_days : undefined,
      expiresInDays
    )
    if (priced) sessionStorage.removeItem(storageKey)
    batchKey = ''
    uncertainBatch.value = false
    quote.value = undefined
    showGenerateDialog.value = false
    generatedCodes.value = result
    showResultDialog.value = true
    // 重置表单
    generateForm.group_id = null
    generateForm.validity_days = 30
    generateForm.expiry_option = 'never'
    generateForm.custom_expiry_days = 7
    loadCodes()
  } catch (error: any) {
    if (batchKey && (unresolvedWrite(error) || uncertainBatch.value)) {
      uncertainBatch.value = true
      if (keyConflict(error)) {
        conflictingBatch.value = true
        const pending = JSON.parse(sessionStorage.getItem(storageKey) ?? '{}')
        if (pending.key === batchKey) sessionStorage.setItem(storageKey,JSON.stringify({ ...pending, conflict:true }))
      }
    } else {
      if (batchKey) sessionStorage.removeItem(storageKey)
      quote.value = undefined
      uncertainBatch.value = false
      batchKey = ''
      appStore.showError(error.response?.data?.detail || t('admin.redeem.failedToGenerate'))
    }
  } finally {
    generating.value = false
  }
}

const copyToClipboard = async (text: string) => {
  const success = await clipboardCopy(text, t('admin.redeem.copied'))
  if (success) {
    copiedCode.value = text
    setTimeout(() => {
      copiedCode.value = null
    }, 2000)
  }
}

const handleExportCodes = async () => {
  try {
    const blob = await adminAPI.redeem.exportCodes(buildRedeemQueryFilters())

    // Create download link
    const url = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `redeem-codes-${new Date().toISOString().split('T')[0]}.csv`
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)

    appStore.showSuccess(t('admin.redeem.codesExported'))
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.redeem.failedToExport'))
    console.error('Error exporting codes:', error)
  }
}

function prepareDeletion(rows: RedeemCode[]) {
  if (locked.value || !rows.length || rows.some(row => row.status !== 'unused')) return
  deleteIds.value = rows.map(row => row.id)
  deleteError.value = ''
}

async function confirmDelete() {
  if (locked.value || !deleteIds.value.length) return
  const ids = [...deleteIds.value]
  deleting.value = true
  deleteError.value = ''
  try {
    const deleted = ids.length === 1
      ? await adminAPI.redeem.delete(ids[0]).then(() => 1)
      : (await adminAPI.redeem.batchDelete(ids)).deleted
    deleteIds.value = []
    if (deleted === ids.length) appStore.showSuccess(t('admin.redeem.codesDeleted', { count: deleted }))
    else appStore.showError(t('admin.workbench.unknownScope'))
    if (deleted === codes.value.length && pagination.page > 1) pagination.page--
    await loadCodes()
  } catch {
    deleteError.value = t('admin.redeem.failedToDelete')
  } finally {
    deleting.value = false
  }
}

const handleBatchUpdate = async () => {
  if (locked.value || !showBatchUpdateDialog.value) return
  const ids = [...batchIds.value]
  if (ids.length === 0) {
    appStore.showInfo(t('admin.redeem.selectCodesFirst'))
    return
  }

  const hasSelectedFields =
    batchUpdateForm.update_status ||
    batchUpdateForm.update_expires_at ||
    batchUpdateForm.update_notes ||
    batchUpdateForm.update_group_id
  if (!hasSelectedFields) {
    appStore.showError(t('admin.redeem.noBatchFieldsSelected'))
    return
  }

  const fields = buildBatchUpdateFields()
  if (!fields) {
    return
  }

  batchUpdating.value = true
  try {
    const result = await adminAPI.redeem.batchUpdate(ids, fields)
    if (result.updated === ids.length) appStore.showSuccess(t('admin.redeem.batchUpdateSuccess', { count: result.updated }))
    else appStore.showError(t('admin.workbench.unknownScope'))
    showBatchUpdateDialog.value = false
    clearSelectedCodes()
    loadCodes()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.redeem.failedToBatchUpdate'))
    console.error('Error batch updating codes:', error)
  } finally {
    batchUpdating.value = false
  }
}

// 加载订阅类型分组
const loadSubscriptionGroups = async () => {
  try {
    const groups = await adminAPI.groups.getAll()
    subscriptionGroups.value = groups
  } catch (error) {
    console.error('Error loading subscription groups:', error)
  }
}

onMounted(() => {
  if (window.location.hash === '#generate') showGenerateDialog.value = true
  try {
    if (localStorage.getItem('auth_user') && sessionStorage.getItem(batchStorageKey())) showGenerateDialog.value = true
  } catch {
    pricing.value = 'failed'
  }
  loadCodes()
  loadSubscriptionGroups()
})

onUnmounted(() => {
  clearTimeout(searchTimeout)
  abortController?.abort()
})
</script>
