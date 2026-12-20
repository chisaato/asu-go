import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { createDefaultModPreviewForm } from '../app/utils/mods'

const apiMock = vi.fn()

beforeEach(() => {
  vi.stubGlobal('ref', ref)
  vi.stubGlobal('useAdminApi', () => apiMock)
  vi.stubGlobal('getApiErrorMessage', (error: unknown, fallback = '操作失败') => {
    if (typeof error === 'object' && error !== null && 'message' in error) {
      return String((error as { message?: string }).message || fallback)
    }
    return fallback
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
  apiMock.mockReset()
})

describe('useMods composable', () => {
  it('加载 Mod 列表（含 when 与 changes）并在切换成功时发送 PUT', async () => {
    const { useMods } = await import('../app/composables/useMods')
    const store = useMods()

    apiMock.mockResolvedValueOnce({
      mods: [
        {
          id: 'mirror_cache',
          name: '内嵌镜像缓存',
          description: '缓存上游仓库',
          enabled: true,
          when: { distros: [], targets: [], profiles: [], packages: [], filesystems: [] },
          changes: ['把 downloads.openwrt.org 重写到内嵌缓存']
        }
      ]
    })
    await store.fetchMods()

    expect(store.mods.value).toHaveLength(1)
    expect(store.mods.value[0]?.enabled).toBe(true)
    expect(store.mods.value[0]?.when.targets).toEqual([])
    expect(store.mods.value[0]?.changes).toEqual(['把 downloads.openwrt.org 重写到内嵌缓存'])

    apiMock.mockResolvedValueOnce({ id: 'mirror_cache', enabled: false })
    const ok = await store.toggleMod('mirror_cache', false)

    expect(ok).toBe(true)
    expect(store.mods.value[0]?.enabled).toBe(false)
    expect(store.toggleError.value).toBeNull()
    expect(apiMock).toHaveBeenLastCalledWith('/mods/mirror_cache', {
      method: 'PUT',
      body: { enabled: false }
    })
  })

  it('PUT 失败时回滚开关状态并记录错误提示', async () => {
    const { useMods } = await import('../app/composables/useMods')
    const store = useMods()

    apiMock.mockResolvedValueOnce({
      mods: [
        {
          id: 'image_formats',
          name: '只构建 sysupgrade 镜像',
          description: '禁用虚拟机镜像',
          enabled: true,
          when: null,
          changes: ['在 .config 中关闭 CONFIG_QCOW2_IMAGES']
        }
      ]
    })
    await store.fetchMods()

    apiMock.mockRejectedValueOnce({ message: '数据库写入失败' })
    const ok = await store.toggleMod('image_formats', false)

    expect(ok).toBe(false)
    expect(store.mods.value[0]?.enabled).toBe(true)
    expect(store.toggleError.value).toBe('只构建 sysupgrade 镜像：数据库写入失败')
    expect(store.isToggling('image_formats')).toBe(false)
  })

  it('运行 Dry run 并在之后切换 Mod 时标记结果可能过期', async () => {
    const { useMods } = await import('../app/composables/useMods')
    const store = useMods()

    apiMock.mockResolvedValueOnce({
      mods: [
        { id: 'mirror_cache', name: '内嵌镜像缓存', description: '缓存', enabled: true }
      ]
    })
    await store.fetchMods()

    apiMock.mockResolvedValueOnce({
      applied: [{ id: 'mirror_cache', name: '内嵌镜像缓存', effects: { mirrors: [], config: null, script: null } }],
      skipped: null,
      mirrors: null,
      config: null
    })
    const form = createDefaultModPreviewForm()
    const res = await store.runPreview(form)

    expect(res?.applied).toHaveLength(1)
    expect(res?.skipped).toEqual([])
    expect(store.stalePreview.value).toBe(false)

    apiMock.mockResolvedValueOnce({ id: 'mirror_cache', enabled: false })
    await store.toggleMod('mirror_cache', false)
    expect(store.stalePreview.value).toBe(true)
  })
})
