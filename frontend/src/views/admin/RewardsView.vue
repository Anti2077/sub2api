<template>
<AppLayout><div class="mx-auto max-w-6xl space-y-6"><header><h1 class="text-2xl font-semibold">{{ t('rewards.admin') }}</h1><p class="mt-2 text-sm text-gray-600 dark:text-dark-300">{{ t('rewards.typeNote') }}</p></header>
<nav class="card tide-enter flex flex-wrap items-center gap-2 p-3" :aria-label="t('rewards.admin')">
  <button v-for="section in tabs" :key="section" type="button" class="btn min-h-11" :aria-pressed="section === tab"
    :class="tab === section ? 'btn-primary' : 'btn-secondary'" :disabled="busy" @click="switchTab(section)">{{ t(`rewards.${section}`) }}</button>
  <button type="button" class="btn btn-secondary ml-auto" :disabled="busy" @click="load">
    <Icon name="refresh" :class="{ 'motion-safe:animate-spin': busy }" size="sm" />{{ t('rewards.refresh') }}
  </button>
</nav>
<p v-if="busy" role="status" class="text-sm">{{ t('common.loading') }}</p>
<p v-if="error" role="alert" class="text-red-700 dark:text-red-300">{{ error }}</p><p v-if="notice" role="status" class="text-emerald-700 dark:text-emerald-300">{{ notice }}</p>
<section v-if="tab==='templates'" class="space-y-4">
<form v-if="editor" class="card space-y-4 p-6" @submit.prevent="saveTemplate">
<fieldset :disabled="busy" class="space-y-4"><TemplateFields ref="templateFields" :key="editor.id" v-model="editor" :groups="groups" :disabled="busy" />
<div class="flex gap-2"><button class="btn btn-primary">{{ t('rewards.save') }}</button><button type="button" class="btn btn-secondary" @click="editor=undefined">{{ t('rewards.cancel') }}</button></div></fieldset></form>
<TemplateManager :templates="templates" :groups="groups" :busy="busy || !!editor" :reload="reloadData" @edit="editTemplate" @busy="busy=$event" />
</section>
<CardGrantManager v-if="tab==='grants'" :cards="cards" :templates="templates" :groups="groups" :busy="busy" :reload="reloadData" @busy="busy=$event" />
<CodeManager v-if="tab==='codes'" :templates="templates" :groups="groups" :busy="busy" @busy="busy=$event" />
<form v-if="tab==='config' && config" class="card space-y-6 p-6" @submit.prevent="saveConfig">
  <fieldset :disabled="busy" class="space-y-4">
    <label v-for="key in boolKeys" :key="key" class="flex min-h-11 items-center gap-3">
      <input v-model="config[key]" type="checkbox">{{ t(`rewards.${key}`) }}
    </label>
    <button class="btn btn-primary" :disabled="busy || !hasDraft()">{{ t('rewards.save') }}</button>
  </fieldset>
</form>
<RecordsManager v-if="tab==='audit'" :items="audit" :title="t('rewards.audit')" />
</div></AppLayout>
</template>
<script setup lang="ts">
import {onMounted,onBeforeUnmount,ref} from 'vue'
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import {useI18n} from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import TemplateFields from '@/components/rewards/TemplateFields.vue'
import {validModelIDs,templateModels} from '@/components/rewards/templateValidation'
import TemplateManager from '@/components/rewards/TemplateManager.vue'
import CardGrantManager from '@/components/rewards/CardGrantManager.vue'
import CodeManager from '@/components/rewards/CodeManager.vue'
import RecordsManager from '@/components/rewards/RecordsManager.vue'
import {adminAPI} from '@/api/admin'
import type {AdminGroup} from '@/types'
import {rewardsAPI,rewardError,type RewardConfig,type CardTemplate,type RewardCard,type Audit} from '@/api/rewards'
const { t } = useI18n()
const tabs = ['templates', 'grants', 'codes', 'config', 'audit']
const tab = ref('templates')
const busy = ref(false)
const error = ref('')
const notice = ref('')
const templates = ref<CardTemplate[]>([])
const cards = ref<RewardCard[]>([])
const config = ref<RewardConfig>()
const audit = ref<Audit[]>([])
const groups = ref<AdminGroup[]>([])
const editor = ref<CardTemplate>()
const templateFields=ref<InstanceType<typeof TemplateFields>>()
const configBaseline=ref('')
const configState=()=>JSON.stringify(config.value)
const hasDraft=()=>!!editor.value||!!configBaseline.value&&configState()!==configBaseline.value
function allowDiscard(){return !hasDraft()||window.confirm(t('rewards.manageDiscardDraft'))}
function switchTab(value:string){if(value===tab.value||busy.value||!allowDiscard())return;editor.value=undefined;if(configBaseline.value){config.value=JSON.parse(configBaseline.value)}notice.value='';tab.value=value}
function beforeUnload(e:BeforeUnloadEvent){if(hasDraft()||busy.value){e.preventDefault();e.returnValue=''}}
onBeforeRouteLeave(()=>!busy.value&&allowDiscard())
onBeforeRouteUpdate(()=>{if(busy.value||!allowDiscard())return false;editor.value=undefined;if(configBaseline.value){config.value=JSON.parse(configBaseline.value)}return true})
window.addEventListener('beforeunload',beforeUnload)
onBeforeUnmount(()=>window.removeEventListener('beforeunload',beforeUnload))
const boolKeys = ['enabled', 'activation_enabled'] as const
async function reloadData() {
  const results = await Promise.all([
    rewardsAPI.templates(), rewardsAPI.cards(true), rewardsAPI.config(), rewardsAPI.audit(), adminAPI.groups.getAll()
  ])
  ;[templates.value, cards.value, config.value, audit.value, groups.value] = results
  configBaseline.value = configState()
}
async function load(){if(busy.value||!allowDiscard())return;editor.value=undefined;busy.value=true;error.value='';notice.value='';try{await reloadData()}catch(e){error.value=rewardError(e)}finally{busy.value=false}}
async function run(fn:()=>Promise<unknown>){if(busy.value)return;busy.value=true;error.value='';notice.value='';try{await fn();notice.value=t('rewards.success');await reloadData()}catch(e){error.value=rewardError(e)}finally{busy.value=false}}
function editTemplate(v?:CardTemplate){editor.value=v?JSON.parse(JSON.stringify(v)):{id:0,version:0,name:'',kind:'model_day',model:'',models:[],group_ids:[],rate:0.35,tokens:100000,hours:24,claim_days:30,published:false}}
function saveTemplate(){if(!templateFields.value?.prepare())return;if(editor.value&&editor.value.kind!=='group_rate'&&!validModelIDs(templateModels(editor.value))){error.value=t('rewards.invalidModels');return}if(editor.value&&editor.value.kind==='group_rate'&&editor.value.group_ids.length!==1){error.value=t('rewards.rateGroupRequired');return}if(editor.value&&!editor.value.group_ids.length){error.value=t('rewards.manageTemplateGroupRequired');return}void run(async()=>{if(!editor.value)return;await rewardsAPI.saveTemplate(editor.value);editor.value=undefined})}
function saveConfig() {
  const next = config.value
  if (!next || !hasDraft()) return
  void run(async () => {
    config.value = await rewardsAPI.saveConfig(next)
    configBaseline.value = configState()
  })
}
onMounted(load)
</script>
