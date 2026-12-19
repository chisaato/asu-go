import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { getPath, hasPath, managedPaths, omitManagedValues } from '../app/utils/settings'
import type { OverlayPayload } from '../app/utils/settings'

// Nuxt 自动导入（ref/computed/useAdminApi/getHttpStatus/getApiErrorMessage）在纯 vitest
// 环境不存在：composable 函数体内才解析这些标识符，这里用全局桩替身使其可单测。
const apiMock = vi.fn()

beforeEach(() => {
  vi.stubGlobal('ref', ref)
  vi.stubGlobal('computed', computed)
  vi.stubGlobal('useAdminApi', () => apiMock)
  vi.stubGlobal('getHttpStatus', (error: unknown) => (error as { status?: number } | null | undefined)?.status)
  vi.stubGlobal('getApiErrorMessage', () => '接口错误')
})

afterEach(() => {
  vi.unstubAllGlobals()
  apiMock.mockReset()
})

const schema = {
  sections: [
    {
      id: 'queue',
      label: '构建队列',
      description: '',
      icon: 'i-lucide-list-checks',
      fields: [
        { path: 'queue.job_timeout', label: '构建超时', description: '', type: 'duration', managed_by: 'job-timeout' },
        { path: 'queue.max_pending_jobs', label: '最大排队任务', description: '', type: 'int' }
      ]
    }
  ]
}

function overlayPayload(values: Record<string, unknown>): OverlayPayload {
  return { configured: true, values, effective: {}, secrets_set: [], schema }
}

// 加载 composable 并模拟 GET /settings/overlay 返回 initialValues
async function setupComposable(initialValues: Record<string, unknown>) {
  apiMock.mockResolvedValueOnce(overlayPayload(initialValues))
  const mod = await import('../app/composables/useSettings')
  const composable = mod.useSettings()
  await composable.fetchOverlay()
  return composable
}

describe('受管字段不进入设置覆盖草稿', () => {
  it('旧覆盖残留 queue.job_timeout 时，修改普通字段后保存 payload 不回传该路径', async () => {
    const { setDraftValue, saveOverlay } = await setupComposable({ 'queue.job_timeout': '30m' })

    setDraftValue('queue.max_pending_jobs', 50)
    apiMock.mockResolvedValueOnce(overlayPayload({ 'queue.max_pending_jobs': 50 }))
    const saved = await saveOverlay()

    expect(saved).toBe(true)
    const putCall = apiMock.mock.calls.find(([, init]) => (init as { method?: string } | undefined)?.method === 'PUT')
    expect(putCall).toBeDefined()
    const body = (putCall?.[1] as { body: { values: Record<string, unknown> } }).body
    expect(body.values['queue.job_timeout']).toBeUndefined()
    expect(body.values['queue.max_pending_jobs']).toBe(50)
  })

  it('受管字段不能经 setDraftValue 进入 draft，普通字段仍正常写入', async () => {
    const { overlayDraft, setDraftValue } = await setupComposable({})

    setDraftValue('queue.job_timeout', '5m')
    setDraftValue('queue.max_pending_jobs', 50)

    expect(hasPath(overlayDraft.value, 'queue.job_timeout')).toBe(false)
    expect(getPath(overlayDraft.value, 'queue.max_pending_jobs')).toBe(50)
  })

  it('受管字段的旧覆盖残留不计入 dirty，普通字段编辑正常标记', async () => {
    const { dirtyPaths, setDraftValue } = await setupComposable({ 'queue.job_timeout': '30m' })

    expect(dirtyPaths.value).toEqual([])
    setDraftValue('queue.max_pending_jobs', 50)
    expect(dirtyPaths.value).toEqual(['queue.max_pending_jobs'])
  })
})

describe('受管路径纯函数', () => {
  it('managedPaths 收集 managed_by 非空的字段路径', () => {
    expect([...managedPaths(schema)]).toEqual(['queue.job_timeout'])
  })

  it('omitManagedValues 只剔除受管路径', () => {
    const values = { 'queue.job_timeout': '30m', 'queue.max_pending_jobs': 50 }
    expect(omitManagedValues(values, managedPaths(schema))).toEqual({ 'queue.max_pending_jobs': 50 })
  })
})
