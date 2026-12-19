import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'

// Nuxt 自动导入在纯 vitest 环境不存在：stub 掉 ref/computed/useAdminApi 等全局标识符。
const apiMock = vi.fn()

beforeEach(() => {
  vi.stubGlobal('ref', ref)
  vi.stubGlobal('computed', computed)
  vi.stubGlobal('useAdminApi', () => apiMock)
  vi.stubGlobal('getApiErrorMessage', () => '接口错误')
})

afterEach(() => {
  vi.unstubAllGlobals()
  apiMock.mockReset()
})

const schema = { sections: [] }

function state(revision: string, values: Record<string, unknown> = {}) {
  return { revision, values, effective: values, defaults: {}, secrets_set: {} }
}

async function setup() {
  apiMock.mockResolvedValueOnce(schema)
  apiMock.mockResolvedValueOnce(state('rev-1', { 'queue.max_pending_jobs': 10 }))
  apiMock.mockResolvedValueOnce({ entries: [], note: '' })
  const mod = await import('../app/composables/useRegistrySettings')
  const composable = mod.useRegistrySettings()
  await composable.load()
  return composable
}

describe('注册表保存与 revision', () => {
  it('保存时携带加载时的 revision，成功后应用服务端状态', async () => {
    const settings = await setup()
    settings.setValue('queue.max_pending_jobs', 20)
    apiMock.mockResolvedValueOnce(state('rev-2', { 'queue.max_pending_jobs': 20 }))

    const ok = await settings.save()

    expect(ok).toBe(true)
    const putCall = apiMock.mock.calls.find(([, init]) => (init as { method?: string } | undefined)?.method === 'PUT')
    expect(putCall).toBeDefined()
    const body = (putCall?.[1] as { body: { values: Record<string, unknown>, reset: string[], revision: string } }).body
    expect(body.revision).toBe('rev-1')
    expect(body.values).toEqual({ 'queue.max_pending_jobs': 20 })
    expect(body.reset).toEqual([])
    expect(settings.state.value?.revision).toBe('rev-2')
    expect(settings.dirtyCount.value).toBe(0)
  })

  it('409 时提示冲突并刷新为服务端最新值', async () => {
    const settings = await setup()
    settings.setValue('queue.max_pending_jobs', 20)
    apiMock.mockRejectedValueOnce({
      status: 409,
      data: {
        error: '配置已被其他会话修改，请刷新后重试',
        state: state('rev-2', { 'queue.max_pending_jobs': 30 })
      }
    })

    const ok = await settings.save()

    expect(ok).toBe(false)
    expect(settings.conflict.value).toBe(true)
    expect(settings.saveError.value).toContain('已刷新为最新配置')
    expect(settings.state.value?.revision).toBe('rev-2')
    expect(settings.draft.value).toEqual({ 'queue.max_pending_jobs': 30 })
    expect(settings.dirtyCount.value).toBe(0)
  })

  it('400 保留草稿并显示后端错误', async () => {
    const settings = await setup()
    settings.setValue('queue.max_pending_jobs', -1)
    apiMock.mockRejectedValueOnce({ status: 400, data: { error: 'queue.max_pending_jobs: 必须大于 0' } })

    const ok = await settings.save()

    expect(ok).toBe(false)
    expect(settings.saveError.value).toBe('queue.max_pending_jobs: 必须大于 0')
    expect(settings.conflict.value).toBe(false)
    expect(settings.dirtyCount.value).toBe(1)
  })

  it('恢复默认后保存走 reset，成功后不再脏', async () => {
    const settings = await setup()
    settings.resetField('queue.max_pending_jobs')
    apiMock.mockResolvedValueOnce(state('rev-2', {}))

    const ok = await settings.save()

    expect(ok).toBe(true)
    const putCall = apiMock.mock.calls.find(([, init]) => (init as { method?: string } | undefined)?.method === 'PUT')
    const body = (putCall?.[1] as { body: { values: Record<string, unknown>, reset: string[] } }).body
    expect(body.values).toEqual({})
    expect(body.reset).toEqual(['queue.max_pending_jobs'])
    expect(settings.dirtyCount.value).toBe(0)
  })
})
