<template>
  <div data-testid="api-key-model-breakdown">
    <!-- Toolbar: 模型口径 / 展示上限 / 展开折叠 / CSV 导出 -->
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700/50 sm:px-6">
      <p class="text-xs text-gray-400 dark:text-gray-500">{{ t('admin.usage.keyModelBreakdown.subtitle') }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <div class="w-36">
          <Select
            v-model="modelSource"
            data-testid="key-model-source"
            :options="modelSourceOptions"
            @change="load"
          />
        </div>
        <div class="w-28">
          <Select
            v-model="limit"
            data-testid="key-model-limit"
            :options="limitOptions"
            @change="load"
          />
        </div>
        <button
          type="button"
          data-testid="key-model-toggle-all"
          class="btn btn-secondary px-3"
          :disabled="items.length === 0"
          @click="toggleAll"
        >
          {{ allExpanded ? t('admin.usage.keyModelBreakdown.collapseAll') : t('admin.usage.keyModelBreakdown.expandAll') }}
        </button>
        <button
          type="button"
          data-testid="key-model-export"
          class="btn btn-secondary px-3"
          :disabled="loading || items.length === 0"
          @click="exportCSV"
        >
          {{ t('admin.usage.keyModelBreakdown.exportCsv') }}
        </button>
      </div>
    </div>

    <!-- 截断提示：显式告知只展示了部分 Key，绝不静默丢数据 -->
    <div
      v-if="truncated"
      data-testid="key-model-truncated"
      class="border-b border-amber-200 bg-amber-50 px-4 py-2 text-xs text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300 sm:px-6"
    >
      {{ t('admin.usage.keyModelBreakdown.truncated', { shown: items.length, total: totalKeys }) }}
    </div>

    <div class="overflow-x-auto">
      <table class="w-full min-w-max divide-y divide-gray-200 dark:divide-dark-700">
        <thead class="bg-gray-50 dark:bg-dark-800">
          <tr>
            <th class="w-10 px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500 dark:text-dark-400" />
            <th class="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500 dark:text-dark-400">
              {{ t('admin.usage.keyModelBreakdown.columns.key') }}
            </th>
            <th class="whitespace-nowrap px-4 py-3 text-right text-xs font-medium uppercase tracking-wider text-gray-500 dark:text-dark-400">
              {{ t('admin.usage.keyModelBreakdown.columns.modelCount') }}
            </th>
            <th
              v-for="col in breakdownColumns"
              :key="col.key"
              :data-testid="col.sortKey ? `key-model-sort-${col.key}` : `key-model-col-${col.key}`"
              class="select-none whitespace-nowrap px-4 py-3 text-right text-xs font-medium uppercase tracking-wider transition-colors"
              :class="[
                col.sortKey ? 'cursor-pointer hover:bg-gray-100 dark:hover:bg-dark-700' : '',
                col.sortKey && sortBy === col.sortKey
                  ? 'text-primary-600 dark:text-primary-400'
                  : 'text-gray-500 dark:text-dark-400',
              ]"
              @click="onHeaderClick(col)"
            >
              {{ t(col.label) }}
              <span v-if="col.sortKey && sortBy === col.sortKey" aria-hidden="true">↓</span>
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-200 bg-white dark:divide-dark-700 dark:bg-dark-900">
          <tr v-if="loading && items.length === 0">
            <td :colspan="TABLE_COLUMN_COUNT" class="py-12 text-center">
              <LoadingSpinner />
            </td>
          </tr>
          <tr v-else-if="error">
            <td :colspan="TABLE_COLUMN_COUNT" class="py-10 text-center">
              <p data-testid="key-model-error" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
              <button type="button" data-testid="key-model-retry" class="btn btn-secondary mt-3 px-3" @click="load">
                {{ t('admin.usage.keyModelBreakdown.retry') }}
              </button>
            </td>
          </tr>
          <tr v-else-if="items.length === 0">
            <td :colspan="TABLE_COLUMN_COUNT" class="py-12 text-center text-sm text-gray-400">
              {{ t('admin.usage.keyModelBreakdown.empty') }}
            </td>
          </tr>
          <template v-else>
            <template v-for="item in items" :key="item.api_key_id">
            <tr
              data-testid="key-model-key-row"
              class="cursor-pointer transition-colors hover:bg-gray-50 dark:hover:bg-dark-700/40"
              @click="toggle(item.api_key_id)"
            >
              <td class="px-4 py-3">
                <button
                  type="button"
                  data-testid="key-model-expand"
                  class="inline-flex h-6 w-6 items-center justify-center rounded text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                  :aria-expanded="isExpanded(item.api_key_id)"
                  @click.stop="toggle(item.api_key_id)"
                >
                  <span aria-hidden="true">{{ isExpanded(item.api_key_id) ? '▾' : '▸' }}</span>
                </button>
              </td>
              <td class="max-w-[320px] px-4 py-3">
                <div class="flex items-center gap-2">
                  <button
                    type="button"
                    data-testid="key-model-key-link"
                    class="truncate text-sm font-medium text-primary-600 hover:underline dark:text-primary-400"
                    :title="t('admin.usage.keyModelBreakdown.keyRowHint')"
                    @click.stop="drillDown(item)"
                  >
                    {{ keyName(item) }}
                  </button>
                  <span v-if="item.api_key_name" class="whitespace-nowrap text-xs text-gray-400 dark:text-gray-500">#{{ item.api_key_id }}</span>
                  <span
                    v-if="item.api_key_deleted"
                    class="whitespace-nowrap rounded bg-red-100 px-1.5 py-0.5 text-[10px] font-medium text-red-600 dark:bg-red-500/20 dark:text-red-400"
                  >
                    {{ t('admin.usage.keyModelBreakdown.deletedBadge') }}
                  </span>
                </div>
                <div class="mt-0.5 truncate text-xs text-gray-400 dark:text-gray-500" :title="userLabel(item)">
                  {{ userLabel(item) }}
                  <span v-if="item.user_deleted" class="ml-1 rounded bg-red-100 px-1.5 py-0.5 text-[10px] font-medium text-red-600 dark:bg-red-500/20 dark:text-red-400">
                    {{ t('admin.usage.keyModelBreakdown.deletedBadge') }}
                  </span>
                </div>
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ item.model_count.toLocaleString() }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ item.requests.toLocaleString() }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(item.input_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(item.output_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(cacheTokens(item)) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ fmtTokens(item.total_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm font-medium tabular-nums text-green-600 dark:text-green-400">¥{{ fmtCost(item.actual_cost) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-amber-600 dark:text-amber-400">¥{{ fmtCost(item.account_cost) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">¥{{ fmtCost(item.cost) }}</td>
            </tr>
            <tr
              v-for="model in item.models"
              v-if="isExpanded(item.api_key_id)"
              :key="`${item.api_key_id}-${model.model}`"
              data-testid="key-model-model-row"
              class="bg-gray-50/60 dark:bg-dark-800/40"
            >
              <td class="px-4 py-2" />
              <td class="max-w-[320px] px-4 py-2 pl-8">
                <button
                  type="button"
                  data-testid="key-model-model-link"
                  class="truncate text-sm text-gray-600 hover:text-primary-600 hover:underline dark:text-gray-300 dark:hover:text-primary-400"
                  :title="t('admin.usage.keyModelBreakdown.modelRowHint')"
                  @click.stop="drillDown(item, model.model)"
                >
                  {{ model.model || t('admin.usage.keyModelBreakdown.unknownModel') }}
                </button>
              </td>
              <td class="px-4 py-2 text-right text-sm text-gray-400 dark:text-gray-500">—</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ model.requests.toLocaleString() }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(model.input_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(model.output_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">{{ fmtTokens(cacheTokens(model)) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-900 dark:text-gray-100">{{ fmtTokens(model.total_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-green-600 dark:text-green-400">¥{{ fmtCost(model.actual_cost) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-amber-600 dark:text-amber-400">¥{{ fmtCost(model.account_cost) }}</td>
              <td class="whitespace-nowrap px-4 py-2 text-right text-sm tabular-nums text-gray-500 dark:text-gray-400">¥{{ fmtCost(model.cost) }}</td>
            </tr>
            </template>
          </template>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getAPIKeyModelBreakdown,
  type APIKeyModelBreakdownItem,
  type APIKeyModelBreakdownModel,
  type APIKeyModelBreakdownParams,
} from '@/api/admin/dashboard'
import { formatCompactNumber, formatCostFixed } from '@/utils/format'
import Select from '@/components/common/Select.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

type ModelSource = 'requested' | 'upstream' | 'mapping'
type SortKey = NonNullable<APIKeyModelBreakdownParams['sort_by']>

export interface ApiKeyModelDrilldownPayload {
  apiKeyId: number
  apiKeyName: string
  userId: number
  userEmail: string
  model?: string
}

const props = defineProps<{
  startDate: string
  endDate: string
  filters: Record<string, unknown>
  model?: string
}>()

const emit = defineEmits<{
  (e: 'select-key', payload: ApiKeyModelDrilldownPayload): void
}>()

const { t } = useI18n()

const modelSourceOptions = computed(() => [
  { value: 'requested', label: t('admin.usage.keyModelBreakdown.modelSource.requested') },
  { value: 'upstream', label: t('admin.usage.keyModelBreakdown.modelSource.upstream') },
  { value: 'mapping', label: t('admin.usage.keyModelBreakdown.modelSource.mapping') },
])

const limitOptions = [
  { value: 20, label: 'Top 20' },
  { value: 50, label: 'Top 50' },
  { value: 100, label: 'Top 100' },
  { value: 200, label: 'Top 200' },
]

type BreakdownColumn = {
  key: string
  label: string
  sortKey?: SortKey
}

// 表头顺序必须与 Key 汇总行/模型子行的单元格顺序完全一致：
// 展开列 + Key + 模型数 + 8 个指标列 = 11 列。
const breakdownColumns: BreakdownColumn[] = [
  { key: 'requests', label: 'admin.usage.keyModelBreakdown.columns.requests', sortKey: 'requests' },
  { key: 'input_tokens', label: 'admin.usage.keyModelBreakdown.columns.inputTokens' },
  { key: 'output_tokens', label: 'admin.usage.keyModelBreakdown.columns.outputTokens' },
  { key: 'cache_tokens', label: 'admin.usage.keyModelBreakdown.columns.cacheTokens' },
  { key: 'total_tokens', label: 'admin.usage.keyModelBreakdown.columns.totalTokens', sortKey: 'total_tokens' },
  { key: 'actual_cost', label: 'admin.usage.keyModelBreakdown.columns.actualCost', sortKey: 'actual_cost' },
  { key: 'account_cost', label: 'admin.usage.keyModelBreakdown.columns.accountCost', sortKey: 'account_cost' },
  { key: 'cost', label: 'admin.usage.keyModelBreakdown.columns.cost', sortKey: 'cost' },
]

const TABLE_COLUMN_COUNT = 3 + breakdownColumns.length

const onHeaderClick = (col: BreakdownColumn) => {
  if (col.sortKey) setSort(col.sortKey)
}

const modelSource = ref<ModelSource>('requested')
const limit = ref(50)
const sortBy = ref<SortKey>('actual_cost')
const items = ref<APIKeyModelBreakdownItem[]>([])
const totalKeys = ref(0)
const truncated = ref(false)
const loading = ref(false)
// 接口失败必须显式展示错误并提供重试，绝不能渲染成「暂无数据」。
const error = ref<string | null>(null)
const expanded = ref<Set<number>>(new Set())
let reqSeq = 0

const fmtTokens = (value: number) => formatCompactNumber(value)
const fmtCost = (value: number) => formatCostFixed(value, 6)
const cacheTokens = (row: { cache_creation_tokens: number; cache_read_tokens: number }) =>
  row.cache_creation_tokens + row.cache_read_tokens

const keyName = (item: APIKeyModelBreakdownItem) => {
  // 软删除但主键行还在时保留真实名称；只有查无名称才用带 #id 的占位
  if (!item.api_key_name) {
    return t('admin.usage.keyModelBreakdown.deletedKey', { id: item.api_key_id })
  }
  return item.api_key_name
}

const userLabel = (item: APIKeyModelBreakdownItem) => {
  if (item.user_email) return item.user_email
  if (item.user_id > 0) return t('admin.usage.keyModelBreakdown.deletedUser', { id: item.user_id })
  return t('admin.usage.keyModelBreakdown.unknownUser')
}

const isExpanded = (apiKeyID: number) => expanded.value.has(apiKeyID)

const toggle = (apiKeyID: number) => {
  const next = new Set(expanded.value)
  if (next.has(apiKeyID)) {
    next.delete(apiKeyID)
  } else {
    next.add(apiKeyID)
  }
  expanded.value = next
}

const allExpanded = computed(
  () => items.value.length > 0 && items.value.every((item) => expanded.value.has(item.api_key_id))
)

const toggleAll = () => {
  if (allExpanded.value) {
    expanded.value = new Set()
    return
  }
  expanded.value = new Set(items.value.map((item) => item.api_key_id))
}

const setSort = (key: SortKey) => {
  if (sortBy.value === key) return
  sortBy.value = key
  void load()
}

const drillDown = (item: APIKeyModelBreakdownItem, model?: string) => {
  // /admin/usage 的 model 筛选固定按 requested 口径匹配：
  // upstream 模型名与 mapping 的 "a -> b" 都不能写进 requested 筛选框。
  // 非 requested 口径只按 api_key_id 下钻；空模型名同样视为按 Key 下钻。
  const requestedModel = modelSource.value === 'requested' ? model : undefined
  emit('select-key', {
    apiKeyId: item.api_key_id,
    apiKeyName: item.api_key_name,
    userId: item.user_id,
    userEmail: item.user_email,
    ...(requestedModel ? { model: requestedModel } : {}),
  })
}

const load = async () => {
  const seq = ++reqSeq
  loading.value = true
  try {
    const params: APIKeyModelBreakdownParams = {
      ...props.filters,
      start_date: props.startDate,
      end_date: props.endDate,
      model_source: modelSource.value,
      sort_by: sortBy.value,
      limit: limit.value,
    }
    if (props.model) params.model = props.model
    const response = await getAPIKeyModelBreakdown(params)
    if (seq !== reqSeq) return
    items.value = response.keys || []
    totalKeys.value = response.total_keys || 0
    truncated.value = response.truncated === true
    error.value = null
    // 收起已不在当前结果集里的 Key，避免展开状态泄漏到下一次筛选。
    const visible = new Set(items.value.map((item) => item.api_key_id))
    expanded.value = new Set([...expanded.value].filter((id) => visible.has(id)))
  } catch (err) {
    if (seq !== reqSeq) return
    items.value = []
    totalKeys.value = 0
    truncated.value = false
    error.value = t('admin.usage.keyModelBreakdown.loadFailed')
    console.error('Failed to load API key model breakdown:', err)
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

const escapeCSVValue = (value: unknown): string => {
  if (value == null) return ''
  const str = String(value)
  const escaped = str.replace(/"/g, '""')
  if (str === '-') return str
  if (/^[=+\-@\t\r]/.test(str)) return `"\'${escaped}"`
  if (/[,"\n\r]/.test(str)) return `"${escaped}"`
  return str
}

const exportCSV = () => {
  const headers = [
    t('admin.usage.keyModelBreakdown.csv.keyId'),
    t('admin.usage.keyModelBreakdown.csv.keyName'),
    t('admin.usage.keyModelBreakdown.csv.user'),
    t('admin.usage.keyModelBreakdown.csv.model'),
    t('admin.usage.keyModelBreakdown.csv.requests'),
    t('admin.usage.keyModelBreakdown.csv.inputTokens'),
    t('admin.usage.keyModelBreakdown.csv.outputTokens'),
    t('admin.usage.keyModelBreakdown.csv.cacheTokens'),
    t('admin.usage.keyModelBreakdown.csv.totalTokens'),
    t('admin.usage.keyModelBreakdown.csv.actualCost'),
    t('admin.usage.keyModelBreakdown.csv.accountCost'),
    t('admin.usage.keyModelBreakdown.csv.cost'),
  ]

  const rows: string[] = []
  for (const item of items.value) {
    const models: (APIKeyModelBreakdownModel | null)[] = item.models.length > 0 ? item.models : [null]
    for (const model of models) {
      rows.push([
        item.api_key_id,
        keyName(item),
        userLabel(item),
        model?.model || '',
        model?.requests ?? item.requests,
        model?.input_tokens ?? item.input_tokens,
        model?.output_tokens ?? item.output_tokens,
        model ? cacheTokens(model) : cacheTokens(item),
        model?.total_tokens ?? item.total_tokens,
        (model?.actual_cost ?? item.actual_cost).toFixed(6),
        (model?.account_cost ?? item.account_cost).toFixed(6),
        (model?.cost ?? item.cost).toFixed(6),
      ].map(escapeCSVValue).join(','))
    }
  }

  const csvContent = [headers.map(escapeCSVValue).join(','), ...rows].join('\n')
  const blob = new Blob(['\uFEFF' + csvContent], { type: 'text/csv;charset=utf-8;' })
  const url = window.URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `api_key_model_breakdown_${props.startDate}_to_${props.endDate}.csv`
  link.click()
  window.URL.revokeObjectURL(url)
}

watch(
  () => [props.startDate, props.endDate, props.model, JSON.stringify(props.filters)],
  () => load(),
  { immediate: true }
)

defineExpose({ reload: load })
</script>