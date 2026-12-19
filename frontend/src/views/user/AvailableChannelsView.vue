<template>
  <AppLayout>
    <TablePageLayout>
      <template #actions>
        <ModelServiceNav :busy="loading" :failed="failed || ratesFailed" :model="linkedModel(names)"
          :summary="failed ? t('serviceRail.failed') : t('serviceRail.channels', { count: filteredChannels.length, models: names.length })" />
      </template>
      <template #filters>
        <div class="flex flex-wrap items-center gap-2">
          <label class="relative min-w-0 flex-1 sm:max-w-md">
            <Icon name="search" size="md" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
            <input v-model="searchQuery" type="search" :aria-label="t('availableChannels.searchPlaceholder')"
              :placeholder="t('availableChannels.searchPlaceholder')" class="input pl-10" />
          </label>
          <button v-if="searchQuery" type="button" class="btn btn-secondary" @click="searchQuery = ''">{{ t('common.clear') }}</button>
          <button type="button" :disabled="loading" class="btn btn-secondary sm:ml-auto" :aria-label="t('common.refresh')" @click="loadChannels">
            <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" />
            <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
          </button>
        </div>
        <div v-if="failed || ratesFailed" role="alert" class="mt-3 flex flex-wrap items-center gap-2 text-sm text-amber-800 dark:text-amber-300">
          <Icon name="infoCircle" size="sm" />
          {{ failed ? t('serviceRail.channelsFailed') : t('serviceRail.ratesFailed') }}
          <button type="button" class="underline" :disabled="loading" @click="loadChannels">{{ t('common.tryAgain') }}</button>
        </div>
      </template>

      <template #table>
        <AvailableChannelsTable
          :columns="columnLabels"
          :rows="filteredChannels"
          :loading="loading && !channels.length"
          :user-group-rates="userGroupRates"
          pricing-key-prefix="availableChannels.pricing"
          :no-pricing-label="t('availableChannels.noPricing')"
          :no-models-label="t('availableChannels.noModels')"
          :empty-label="failed ? t('serviceRail.failed') : query ? t('serviceRail.noChannel') : t('availableChannels.empty')"
        />
      </template>
    </TablePageLayout>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import AvailableChannelsTable from '@/components/channels/AvailableChannelsTable.vue'
import userChannelsAPI, { type UserAvailableChannel } from '@/api/channels'
import userGroupsAPI from '@/api/groups'
import ModelServiceNav from '@/components/modelPlaza/ModelServiceNav.vue'
import { useModelSearch } from '@/composables/useModelSearch'

const { t } = useI18n()
const { searchQuery, query, exact, matches, linkedModel } = useModelSearch()

const channels = ref<UserAvailableChannel[]>([])
const userGroupRates = ref<Record<number, number>>({})
const loading = ref(false)
const failed = ref(false)
const ratesFailed = ref(false)

const columnLabels = computed(() => ({
  name: t('availableChannels.columns.name'),
  description: t('availableChannels.columns.description'),
  platform: t('availableChannels.columns.platform'),
  groups: t('availableChannels.columns.groups'),
  supportedModels: t('availableChannels.columns.supportedModels'),
}))

const filteredChannels = computed(() => {
  if (!query.value) return channels.value
  return channels.value.flatMap(channel => {
    if (!exact.value && [channel.name, channel.description || ''].some(matches)) return [channel]
    const platforms = channel.platforms.flatMap(section => {
      if (!exact.value && (matches(section.platform) || section.groups.some(group => matches(group.name)))) return [section]
      const models = section.supported_models.filter(model => matches(model.name))
      return models.length ? [{ ...section, supported_models: models }] : []
    })
    return platforms.length ? [{ ...channel, platforms }] : []
  })
})
const names = computed(() => [...new Set(filteredChannels.value.flatMap(channel =>
  channel.platforms.flatMap(section => section.supported_models.map(model => model.name))))])

async function loadChannels() {
  if (loading.value) return
  loading.value = true
  try {
    const [list, rates] = await Promise.all([
      userChannelsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates().catch(() => null),
    ])
    channels.value = list
    userGroupRates.value = rates ?? {}
    ratesFailed.value = rates === null
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(loadChannels)
</script>
