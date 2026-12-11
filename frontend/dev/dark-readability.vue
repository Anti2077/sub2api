<template>
  <div class="preview-shell min-h-screen">
    <aside class="preview-sidebar w-56 shrink-0 border-r border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900 lg:block">
      <p class="mb-8 px-3 text-lg font-semibold">Sub2API</p>
      <p class="sidebar-section-title">工作空间</p>
      <a href="#overview" class="sidebar-link sidebar-link-active">概览</a>
      <a href="#accounts" class="sidebar-link">账号管理</a>
      <a href="#usage" class="sidebar-link">用量与账单</a>
      <a href="#settings" class="sidebar-link">系统设置</a>
    </aside>
    <main class="min-w-0 flex-1 space-y-6 p-4 sm:p-6">
      <header id="overview" class="flex flex-wrap items-start justify-between gap-4">
        <div><h1 class="page-title">工作台</h1><p class="page-description">查看请求状态、渠道用量与账户健康情况</p></div>
        <button class="btn btn-primary" @click="showModal = true">创建账号</button>
      </header>
      <div class="grid gap-4 sm:grid-cols-3">
        <StatCard title="今日请求" :value="12864" :change="12.8" change-type="up" :icon="ActivityIcon" />
        <StatCard title="今日消费" value="$128.42" icon-variant="success" :icon="ActivityIcon" />
        <StatCard title="待处理异常" :value="2" icon-variant="warning" :icon="ActivityIcon" />
      </div>
      <section id="accounts" class="card overflow-hidden">
        <div class="card-header flex flex-wrap items-center justify-between gap-3">
          <div><h2 class="font-semibold">账号管理</h2><p class="mt-1 text-sm text-gray-500 dark:text-dark-400">正常、限流和异常状态均有文字说明</p></div>
          <div class="flex flex-wrap gap-3"><div class="w-44"><SearchInput v-model="search" placeholder="搜索账号名称" /></div><div class="w-36"><Select v-model="status" aria-label="账号状态" :options="options" searchable /></div></div>
        </div>
        <div class="flex h-[310px] flex-col">
          <DataTable :columns="columns" :data="rows" selectable v-model:selected-keys="selected" :sticky-first-column="true" :sticky-actions-column="true" selection-label="选择示例账号">
            <template #cell-name="{ row }"><div class="font-medium">{{ row.name }}</div><div class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ row.detail }}</div></template>
            <template #cell-status="{ row }"><span :class="['badge', row.badge]">{{ row.status }}</span></template>
            <template #cell-usage="{ row }"><div class="tabular-nums">{{ row.usage }}</div><div class="text-xs text-gray-500 dark:text-dark-400">最近更新 12:30</div></template>
            <template #cell-actions><button class="btn btn-ghost btn-sm" @click="showModal = true">编辑</button></template>
          </DataTable>
        </div>
        <Pagination :page="2" :page-size="10" :total="38" :show-page-size-selector="false" />
      </section>
      <div class="grid items-start gap-6 xl:grid-cols-2">
        <section id="settings" class="card p-5">
          <h2 class="mb-4 font-semibold">基本设置</h2>
          <div class="space-y-4">
            <Input id="fixture-name" v-model="name" label="账号名称" hint="使用便于识别的名称" />
            <Input id="fixture-empty" model-value="" label="备注" placeholder="例如：主力渠道" />
            <Input id="fixture-error" model-value="无效地址" label="服务地址" error="请输入有效的 HTTPS 地址" />
            <Input id="fixture-disabled" model-value="由管理员管理" label="只读设置" disabled />
            <label class="input-label">传输模式</label><Select v-model="transport" aria-label="传输模式" :options="[{ value: 'http', label: 'HTTP' }, { value: 'ws', label: 'WebSocket' }, { value: 'legacy', label: '旧版模式（不可用）', disabled: true }]" />
            <div class="flex items-center justify-between"><span class="text-sm text-gray-700 dark:text-gray-300">启用自动刷新</span><Toggle v-model="enabled" aria-label="启用自动刷新" /></div>
            <div class="flex flex-wrap gap-3"><button class="btn btn-primary">保存设置</button><button class="btn btn-secondary">取消</button><button class="btn btn-primary" disabled>正在同步</button></div>
          </div>
        </section>
        <section id="usage" class="space-y-4">
          <ModelDistributionChart :model-stats="modelStats" :enable-breakdown="false" />
          <div class="card p-5"><h2 class="mb-3 font-semibold">用量筛选</h2><DateRangePicker start-date="2026-12-01" end-date="2026-12-08" /></div>
          <div class="card p-5"><h2 class="font-semibold">暂无新的告警</h2><p class="mt-2 text-sm text-gray-500 dark:text-dark-400">所有待处理记录将在这里显示。</p><p class="mt-3 text-sm text-primary-500">查看使用帮助</p></div>
        </section>
      </div>
    </main>
    <BaseDialog :show="showModal" title="编辑账号" @close="showModal = false">
      <div class="space-y-4"><Input id="modal-name" v-model="name" label="账号名称" /><Select v-model="transport" aria-label="弹窗内传输模式" :options="[{ value: 'http', label: 'HTTP' }, { value: 'ws', label: 'WebSocket' }]" /><p class="input-hint">浮层使用不透明背景，避免正文互相干扰。</p></div>
      <template #footer><button class="btn btn-secondary" @click="showModal = false">取消</button><button class="btn btn-primary" @click="showModal = false">保存</button></template>
    </BaseDialog>
  </div>
</template>
<script setup lang="ts">
import { h, ref } from 'vue'
import DataTable from '../src/components/common/DataTable.vue'
import Input from '../src/components/common/Input.vue'
import SearchInput from '../src/components/common/SearchInput.vue'
import Select from '../src/components/common/Select.vue'
import StatCard from '../src/components/common/StatCard.vue'
import BaseDialog from '../src/components/common/BaseDialog.vue'
import Pagination from '../src/components/common/Pagination.vue'
import DateRangePicker from '../src/components/common/DateRangePicker.vue'
import Toggle from '../src/components/common/Toggle.vue'
import ModelDistributionChart from '../src/components/charts/ModelDistributionChart.vue'
import type { ModelStat } from '../src/types'
const ActivityIcon = () => h('span', { class: 'text-xl', 'aria-hidden': 'true' }, '↗')
const showModal = ref(false), search = ref(''), status = ref('all'), transport = ref('http'), name = ref('OpenAI · 主力渠道'), enabled = ref(true)
const selected = ref<Array<string | number>>([1])
const options = [{ value: 'all', label: '全部状态' }, { value: 'active', label: '正常' }, { value: 'warning', label: '限流' }, { value: 'error', label: '异常' }]
const columns = [{ key: 'name', label: '账号名称', sortable: true }, { key: 'status', label: '状态' }, { key: 'usage', label: '今日用量', class: 'text-right' }, { key: 'actions', label: '操作' }]
const rows = [
  { id: 1, name: 'OpenAI · 主力渠道', detail: 'API Key · 生产', status: '正常', badge: 'badge-success', usage: '$42.18 / $100.00' },
  { id: 2, name: 'Gemini · 图像服务', detail: 'OAuth · 图像', status: '限流', badge: 'badge-warning', usage: '$18.50 / $50.00' },
  { id: 3, name: '测试渠道 · 长名称用于检查窄屏和固定列', detail: '上游返回错误，请检查账号配置', status: '异常', badge: 'badge-danger', usage: '$0.00 / $20.00' }
]
const modelStats: ModelStat[] = [
  { model: '示例模型 A', requests: 8642, input_tokens: 520000, output_tokens: 180000, total_tokens: 700000, actual_cost: 86.42, cost: 96.0 },
  { model: '示例模型 B', requests: 4222, input_tokens: 210000, output_tokens: 90000, total_tokens: 300000, actual_cost: 42.0, cost: 48.0 }
]
</script>

<style scoped>
.preview-sidebar { display: none; }
@media (min-width: 1024px) {
  .preview-shell { display: flex; }
  .preview-sidebar { display: block; }
}
</style>
