import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'

import ApiKeyModelBreakdown from '../ApiKeyModelBreakdown.vue'

const getAPIKeyModelBreakdown = vi.fn()

vi.mock('@/api/admin/dashboard', () => ({
  getAPIKeyModelBreakdown: (...args: unknown[]) => getAPIKeyModelBreakdown(...args),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) => {
        if (!params) return key
        if (typeof params.id === 'number') return `${key}#${params.id}`
        return key
      },
    }),
  }
})

// Select stub keeps v-model semantics and emits change, so switching model_source /
// limit exercises the same reload path as the real component.
const SelectStub = defineComponent({
  props: {
    modelValue: { type: [String, Number], default: '' },
    options: { type: Array, default: () => [] },
  },
  emits: ['update:modelValue', 'change'],
  setup(props, { emit }) {
    const onChange = (event: Event) => {
      const raw = (event.target as HTMLSelectElement).value
      const matched = (props.options as Array<{ value: string | number }>).find(
        (option) => String(option.value) === raw
      )
      emit('update:modelValue', matched ? matched.value : raw)
      emit('change')
    }
    return { onChange }
  },
  template: `<select :value="String(modelValue)" @change="onChange">
    <option v-for="option in options" :key="String(option.value)" :value="String(option.value)">{{ option.label }}</option>
  </select>`,
})

const sampleResponse = () => ({
  keys: [
    {
      api_key_id: 11,
      api_key_name: 'key-eleven',
      api_key_deleted: false,
      user_id: 7,
      user_email: 'seven@test.com',
      user_deleted: false,
      model_count: 2,
      requests: 3,
      input_tokens: 100,
      output_tokens: 40,
      cache_creation_tokens: 5,
      cache_read_tokens: 6,
      total_tokens: 151,
      cost: 0.11,
      actual_cost: 0.12,
      account_cost: 0.13,
      models: [
        {
          model: 'model-a',
          requests: 2,
          input_tokens: 80,
          output_tokens: 30,
          cache_creation_tokens: 4,
          cache_read_tokens: 5,
          total_tokens: 119,
          cost: 0.08,
          actual_cost: 0.09,
          account_cost: 0.1,
        },
        {
          model: 'model-"quoted",b',
          requests: 1,
          input_tokens: 20,
          output_tokens: 10,
          cache_creation_tokens: 1,
          cache_read_tokens: 1,
          total_tokens: 32,
          cost: 0.03,
          actual_cost: 0.03,
          account_cost: 0.03,
        },
      ],
    },
    {
      api_key_id: 12,
      api_key_name: '',
      api_key_deleted: true,
      user_id: 8,
      user_email: '',
      user_deleted: true,
      model_count: 1,
      requests: 1,
      input_tokens: 10,
      output_tokens: 4,
      cache_creation_tokens: 0,
      cache_read_tokens: 0,
      total_tokens: 14,
      cost: 0.01,
      actual_cost: 0.02,
      account_cost: 0.03,
      models: [
        {
          model: 'model-c',
          requests: 1,
          input_tokens: 10,
          output_tokens: 4,
          cache_creation_tokens: 0,
          cache_read_tokens: 0,
          total_tokens: 14,
          cost: 0.01,
          actual_cost: 0.02,
          account_cost: 0.03,
        },
      ],
    },
  ],
  total_keys: 2,
  truncated: false,
  start_date: '2026-07-01',
  end_date: '2026-07-08',
  model_source: 'requested',
  sort_by: 'actual_cost',
  limit: 50,
})

const mountBreakdown = (props: Record<string, unknown> = {}) =>
  mount(ApiKeyModelBreakdown, {
    props: {
      startDate: '2026-07-01',
      endDate: '2026-07-08',
      filters: {},
      ...props,
    },
    global: { stubs: { Select: SelectStub, LoadingSpinner: true } },
  })

describe('ApiKeyModelBreakdown', () => {
  beforeEach(() => {
    getAPIKeyModelBreakdown.mockReset()
    getAPIKeyModelBreakdown.mockResolvedValue(sampleResponse())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('loads on mount with shared filters and renders key summary rows', async () => {
    const wrapper = mountBreakdown({ filters: { group_id: 3 }, model: 'claude-x' })
    await flushPromises()

    expect(getAPIKeyModelBreakdown).toHaveBeenCalledWith(expect.objectContaining({
      group_id: 3,
      model: 'claude-x',
      start_date: '2026-07-01',
      end_date: '2026-07-08',
      model_source: 'requested',
      sort_by: 'actual_cost',
      limit: 50,
    }))

    const keyRows = wrapper.findAll('[data-testid="key-model-key-row"]')
    expect(keyRows).toHaveLength(2)
    expect(keyRows[0].text()).toContain('key-eleven')
    expect(keyRows[0].text()).toContain('#11')
    expect(keyRows[0].text()).toContain('seven@test.com')
    // 空名称 = 记录已不存在，必须显示删除占位而不是空白
    expect(keyRows[1].text()).toContain('admin.usage.keyModelBreakdown.deletedKey#12')
    // 缺失名称时占位已带 #id，旁边不得再重复一个 #id
    expect((keyRows[1].text().match(/#12/g) || [])).toHaveLength(1)
    expect(keyRows[1].text()).toContain('admin.usage.keyModelBreakdown.deletedUser#8')
    // 默认折叠：模型子行不渲染
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(0)
  })

  it('renders 11 header cells in the same order as key and model rows', async () => {
    const wrapper = mountBreakdown()
    await flushPromises()

    const headers = wrapper.findAll('thead th')
    expect(headers).toHaveLength(11)
    expect(headers.map((header) => header.text().replace(/\s*↓$/, ''))).toEqual([
      '',
      'admin.usage.keyModelBreakdown.columns.key',
      'admin.usage.keyModelBreakdown.columns.modelCount',
      'admin.usage.keyModelBreakdown.columns.requests',
      'admin.usage.keyModelBreakdown.columns.inputTokens',
      'admin.usage.keyModelBreakdown.columns.outputTokens',
      'admin.usage.keyModelBreakdown.columns.cacheTokens',
      'admin.usage.keyModelBreakdown.columns.totalTokens',
      'admin.usage.keyModelBreakdown.columns.actualCost',
      'admin.usage.keyModelBreakdown.columns.accountCost',
      'admin.usage.keyModelBreakdown.columns.cost',
    ])

    const keyCells = wrapper.findAll('[data-testid="key-model-key-row"]')[0].findAll('td')
    expect(keyCells).toHaveLength(11)
    await wrapper.findAll('[data-testid="key-model-expand"]')[0].trigger('click')
    const modelCells = wrapper.findAll('[data-testid="key-model-model-row"]')[0].findAll('td')
    expect(modelCells).toHaveLength(11)
  })

  it('expands one key, collapses it, and toggles all rows at once', async () => {
    const wrapper = mountBreakdown()
    await flushPromises()

    await wrapper.findAll('[data-testid="key-model-expand"]')[0].trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(2)
    await wrapper.findAll('[data-testid="key-model-expand"]')[0].trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(0)

    // 点击 Key 行本体同样原地展开/收起
    await wrapper.findAll('[data-testid="key-model-key-row"]')[0].trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(2)
    await wrapper.findAll('[data-testid="key-model-key-row"]')[0].trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(0)

    await wrapper.find('[data-testid="key-model-toggle-all"]').trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(3)
    expect(wrapper.find('[data-testid="key-model-toggle-all"]').text()).toBe('admin.usage.keyModelBreakdown.collapseAll')

    await wrapper.find('[data-testid="key-model-toggle-all"]').trigger('click')
    expect(wrapper.findAll('[data-testid="key-model-model-row"]')).toHaveLength(0)
  })

  it('reloads when model source, limit or sort changes', async () => {
    const wrapper = mountBreakdown()
    await flushPromises()

    const selects = wrapper.findAll('select')
    await selects[0].setValue('upstream')
    await flushPromises()
    expect(getAPIKeyModelBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ model_source: 'upstream' }))

    await selects[1].setValue('20')
    await flushPromises()
    expect(getAPIKeyModelBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 20 }))

    await wrapper.find('[data-testid="key-model-sort-requests"]').trigger('click')
    await flushPromises()
    expect(getAPIKeyModelBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ sort_by: 'requests' }))
  })

  it('keeps the real name of a soft-deleted key and shows #id only once', async () => {
    const response = sampleResponse()
    const namedDeletedKey = {
      ...response.keys[0],
      api_key_id: 13,
      api_key_name: 'key-thirteen',
      api_key_deleted: true,
      models: [],
      model_count: 0,
    }
    response.keys = [namedDeletedKey]
    response.total_keys = 1
    getAPIKeyModelBreakdown.mockResolvedValue(response)

    const wrapper = mountBreakdown()
    await flushPromises()

    const row = wrapper.find('[data-testid="key-model-key-row"]')
    expect(row.text()).toContain('key-thirteen')
    expect(row.text()).toContain('#13')
    expect(row.text()).toContain('admin.usage.keyModelBreakdown.deletedBadge')
    expect(row.text()).not.toContain('admin.usage.keyModelBreakdown.deletedKey')
    expect((row.text().match(/#13/g) || [])).toHaveLength(1)
  })

  it('shows an explicit error state and retries instead of rendering empty data', async () => {
    getAPIKeyModelBreakdown.mockRejectedValueOnce(new Error('boom'))
    const wrapper = mountBreakdown()
    await flushPromises()

    expect(wrapper.find('[data-testid="key-model-error"]').text()).toBe('admin.usage.keyModelBreakdown.loadFailed')
    expect(wrapper.find('[data-testid="key-model-key-row"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('admin.usage.keyModelBreakdown.empty')
    // 错误态占满 11 列，不能比表头窄
    expect(wrapper.find('td[colspan="11"]').exists()).toBe(true)

    await wrapper.find('[data-testid="key-model-retry"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="key-model-error"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="key-model-key-row"]')).toHaveLength(2)
  })

  it('uses an 11-column empty state when no keys are returned', async () => {
    getAPIKeyModelBreakdown.mockResolvedValue({ ...sampleResponse(), keys: [], total_keys: 0 })
    const wrapper = mountBreakdown()
    await flushPromises()

    const emptyCell = wrapper.find('td[colspan="11"]')
    expect(emptyCell.exists()).toBe(true)
    expect(emptyCell.text()).toBe('admin.usage.keyModelBreakdown.empty')
  })

  it('warns when the response is truncated and reloads with a bigger limit', async () => {
    const truncatedResponse = { ...sampleResponse(), total_keys: 9, truncated: true }
    getAPIKeyModelBreakdown.mockResolvedValue(truncatedResponse)
    const wrapper = mountBreakdown()
    await flushPromises()

    const banner = wrapper.find('[data-testid="key-model-truncated"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('admin.usage.keyModelBreakdown.truncated')

    await wrapper.findAll('select')[1].setValue('200')
    await flushPromises()
    expect(getAPIKeyModelBreakdown).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 200 }))
  })

  it('exports CSV with a UTF-8 BOM, escaped fields and the flattened model rows', async () => {
    const wrapper = mountBreakdown()
    await flushPromises()

    let csvContent = ''
    const OriginalBlob = globalThis.Blob
    vi.stubGlobal('Blob', vi.fn((parts: BlobPart[], options?: BlobPropertyBag) => {
      csvContent = parts.map((part) => String(part)).join('')
      return new OriginalBlob(parts, options)
    }))
    const createObjectURL = vi.fn(() => 'blob:key-model-export')
    const revokeObjectURL = vi.fn(() => {})
    const originalCreate = window.URL.createObjectURL
    const originalRevoke = window.URL.revokeObjectURL
    window.URL.createObjectURL = createObjectURL as typeof window.URL.createObjectURL
    window.URL.revokeObjectURL = revokeObjectURL as typeof window.URL.revokeObjectURL
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    try {
      await wrapper.find('[data-testid="key-model-export"]').trigger('click')

      expect(createObjectURL).toHaveBeenCalled()
      expect(clickSpy).toHaveBeenCalled()
      expect(csvContent.startsWith('\uFEFF')).toBe(true)

      const lines = csvContent.slice(1).split('\n')
      expect(lines).toHaveLength(4) // header + 3 model rows
      expect(lines[0]).toContain('admin.usage.keyModelBreakdown.csv.keyId')
      expect(lines[0]).toContain('admin.usage.keyModelBreakdown.csv.accountCost')
      expect(lines[1]).toContain('11,key-eleven,seven@test.com,model-a,')
      expect(lines[1]).toContain('0.090000,0.100000,0.080000')
      // 含逗号/引号的字段必须按 CSV 规则转义
      expect(csvContent).toContain('"model-""quoted"",b"')
      expect(lines[3]).toContain('12,admin.usage.keyModelBreakdown.deletedKey#12,admin.usage.keyModelBreakdown.deletedUser#8,model-c,')
    } finally {
      window.URL.createObjectURL = originalCreate
      window.URL.revokeObjectURL = originalRevoke
      clickSpy.mockRestore()
    }
  })

  it('emits drill-down payloads for a key row and a model row', async () => {
    const wrapper = mountBreakdown()
    await flushPromises()

    await wrapper.findAll('[data-testid="key-model-key-link"]')[0].trigger('click')
    expect(wrapper.emitted('select-key')![0]).toEqual([{
      apiKeyId: 11,
      apiKeyName: 'key-eleven',
      userId: 7,
      userEmail: 'seven@test.com',
    }])

    await wrapper.findAll('[data-testid="key-model-expand"]')[0].trigger('click')
    await wrapper.findAll('[data-testid="key-model-model-link"]')[0].trigger('click')
    expect(wrapper.emitted('select-key')![1]).toEqual([{
      apiKeyId: 11,
      apiKeyName: 'key-eleven',
      userId: 7,
      userEmail: 'seven@test.com',
      model: 'model-a',
    }])

    // upstream 口径：模型名不能写进 requested 筛选，只按 api_key_id 下钻
    await wrapper.findAll('select')[0].setValue('upstream')
    await flushPromises()
    await wrapper.findAll('[data-testid="key-model-model-link"]')[0].trigger('click')
    expect(wrapper.emitted('select-key')![2]).toEqual([{
      apiKeyId: 11,
      apiKeyName: 'key-eleven',
      userId: 7,
      userEmail: 'seven@test.com',
    }])

    // mapping 口径：同样不把 "a -> b" 写进 requested 筛选
    await wrapper.findAll('select')[0].setValue('mapping')
    await flushPromises()
    await wrapper.findAll('[data-testid="key-model-model-link"]')[0].trigger('click')
    expect(wrapper.emitted('select-key')![3]).toEqual([{
      apiKeyId: 11,
      apiKeyName: 'key-eleven',
      userId: 7,
      userEmail: 'seven@test.com',
    }])
  })
})