<template>
  <section class="space-y-3 rounded-xl border border-gray-200 p-3 text-sm dark:border-dark-600">
    <label class="flex min-h-10 cursor-pointer items-center gap-2 font-semibold">
      <input v-model="draft.enabled" type="checkbox" class="h-4 w-4" data-testid="video-enable" @change="draft.configured = true" />
      {{ t('video.enable') }}
    </label>
    <template v-if="draft.enabled">
      <p class="text-amber-800 dark:text-amber-300">{{ t('video.exclusive') }}</p>
      <p>{{ t('video.billing') }}</p>
      <fieldset v-for="(m, i) in draft.models" :key="i" class="min-w-0 space-y-3 border-t pt-2">
        <legend class="pr-2 font-medium">{{ t('video.item', { n: i + 1 }) }}</legend>
        <label class="block">
          {{ t('video.model') }}
          <input v-model="m.model" class="input mt-1 font-mono" data-testid="video-model" autocomplete="off" />
        </label>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <label>
            {{ t('video.format') }}
            <select v-model="m.format" class="input mt-1">
              <option value="prompt">prompt</option>
              <option value="content">content · Seedance</option>
            </select>
          </label>
          <label>
            {{ t('video.unit') }}
            <select v-model="m.unit" class="input mt-1">
              <option value="request">{{ t('video.request') }}</option>
              <option value="second">{{ t('video.second') }}</option>
            </select>
          </label>
        </div>
        <label class="flex min-h-10 items-center gap-2">
          <input v-model="m.tiered" type="checkbox" />
          {{ t('video.tiered') }}
        </label>
        <template v-for="r in m.rows" :key="r.tier">
          <div v-if="m.tiered === (r.tier !== 'default')" class="grid grid-cols-2 items-end gap-2 sm:grid-cols-[6rem_1fr_1fr]">
            <label class="col-span-2 flex min-h-10 items-center gap-1 font-medium sm:col-span-1">
              <input v-if="m.tiered" v-model="r.selected" type="checkbox" />
              {{ m.tiered ? r.tier : t('video.uniform') }}
            </label>
            <template v-if="!m.tiered || r.selected">
              <label class="min-w-0">
                {{ t('video.sale') }} · {{ t('video.' + m.unit) }}
                <input v-model="r.price" class="input mt-1" inputmode="decimal" data-testid="video-price" />
              </label>
              <label class="min-w-0">
                {{ t('video.purchase') }} · {{ t('video.' + m.unit) }}
                <input v-model="r.cost" class="input mt-1" inputmode="decimal" data-testid="video-cost" />
              </label>
            </template>
          </div>
        </template>
        <button v-if="draft.models.length > 1" type="button" class="btn btn-secondary" @click="draft.models.splice(i, 1)">
          {{ t('video.remove', { n: i + 1 }) }}
        </button>
      </fieldset>
      <button type="button" class="btn btn-secondary" @click="add">{{ t('video.add') }}</button>
      <p v-if="problem" ref="warning" role="alert" tabindex="-1" class="rounded-lg bg-amber-50 p-2 text-amber-900 dark:bg-amber-950 dark:text-amber-200">
        {{ problem }}
      </p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import { buildAdapter, newModel, type VideoDraft } from './adapter'

const props = defineProps<{ base: string; ids: number[]; groups: Group[] }>()
const draft = defineModel<VideoDraft>({ required: true })
const { t } = useI18n()
const warning = ref<HTMLElement>()
const problem = computed(() => {
  const result = buildAdapter(draft.value, props.base, props.ids, props.groups)
  return 'error' in result ? t('video.' + result.error, { n: (result.index ?? 0) + 1 }) : ''
})

async function add(event: MouseEvent) {
  const button = event.currentTarget as HTMLElement
  draft.value.models.push(newModel())
  await nextTick()
  button.parentElement?.querySelectorAll<HTMLInputElement>('[data-testid="video-model"]')[draft.value.models.length - 1]?.focus()
}

defineExpose({ focusError: () => warning.value?.focus() })
</script>
