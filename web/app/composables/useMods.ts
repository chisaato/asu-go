import type { ModItem, ModPreviewFormState, ModPreviewResponse } from '~/utils/mods'
import { buildModPreviewPayload, normalizeModItem, normalizeModPreviewResponse } from '~/utils/mods'

export function useMods() {
  const api = useAdminApi()
  const mods = ref<ModItem[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)
  const toggling = ref<Record<string, boolean>>({})
  const toggleError = ref<string | null>(null)

  const preview = ref<ModPreviewResponse | null>(null)
  const previewing = ref(false)
  const previewError = ref<string | null>(null)
  const stalePreview = ref(false)

  function isToggling(id: string): boolean {
    return Boolean(toggling.value[id])
  }

  async function fetchMods() {
    loading.value = true
    error.value = null
    try {
      const res = await api<{ mods?: unknown[] }>('/mods')
      mods.value = Array.isArray(res?.mods) ? res.mods.map(normalizeModItem) : []
    } catch (e) {
      error.value = getApiErrorMessage(e, '无法加载构建修改列表')
    } finally {
      loading.value = false
    }
  }

  async function toggleMod(id: string, nextEnabled: boolean): Promise<boolean> {
    const target = mods.value.find(item => item.id === id)
    if (!target || toggling.value[id]) return false

    const previousEnabled = target.enabled
    toggleError.value = null
    toggling.value = { ...toggling.value, [id]: true }
    mods.value = mods.value.map(item => item.id === id ? { ...item, enabled: nextEnabled } : item)

    try {
      const res = await api<{ id: string, enabled: boolean }>(`/mods/${encodeURIComponent(id)}`, {
        method: 'PUT',
        body: { enabled: nextEnabled }
      })
      const confirmed = typeof res?.enabled === 'boolean' ? res.enabled : nextEnabled
      mods.value = mods.value.map(item => item.id === id ? { ...item, enabled: confirmed } : item)
      if (preview.value !== null) stalePreview.value = true
      return true
    } catch (e) {
      mods.value = mods.value.map(item => item.id === id ? { ...item, enabled: previousEnabled } : item)
      toggleError.value = `${target.name}：${getApiErrorMessage(e, '切换状态失败')}`
      return false
    } finally {
      const next = { ...toggling.value }
      Reflect.deleteProperty(next, id)
      toggling.value = next
    }
  }

  async function runPreview(form: ModPreviewFormState): Promise<ModPreviewResponse | null> {
    previewing.value = true
    previewError.value = null
    try {
      const body = buildModPreviewPayload(form)
      const res = await api<unknown>('/mods/preview', { method: 'POST', body })
      const normalized = normalizeModPreviewResponse(res)
      preview.value = normalized
      stalePreview.value = false
      return normalized
    } catch (e) {
      previewError.value = getApiErrorMessage(e, 'Dry run 模拟评估失败')
      return null
    } finally {
      previewing.value = false
    }
  }

  return {
    mods,
    loading,
    error,
    toggling,
    toggleError,
    preview,
    previewing,
    previewError,
    stalePreview,
    isToggling,
    fetchMods,
    toggleMod,
    runPreview
  }
}
