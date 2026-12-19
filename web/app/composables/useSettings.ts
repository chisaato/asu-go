import type { OverlayPayload } from '~/utils/settings'
import { cloneTree, diffPaths, extractFieldErrors, isEmptyValue, managedPaths, omitManagedValues, omitPath } from '~/utils/settings'

export interface SettingsData {
  server: {
    listen: string
    cors_origins: string[]
    log_level: string
    log_format: string
  }
  storage: {
    data_dir: string
    ttl: Record<string, string>
    driver: string
  }
  runner: {
    concurrency: number
    engine_type: string
    engine_socket: string
    network: string
  }
  build: {
    default_distro: string
  }
  version: {
    version: string
    build_time: string
    go_version: string
  }
  engine?: {
    type: string
    version: string
    socket: string
    latency_ms: number
    containers: number
  }
}

export interface JobTimeoutData {
  job_timeout: string
  configured: boolean
}

export function useSettings() {
  const api = useAdminApi()
  const settings = ref<SettingsData | null>(null)
  const jobTimeout = ref<JobTimeoutData | null>(null)
  const configOverlay = ref('')
  const configConfigured = ref(false)
  const loading = ref(false)
  const savingConfig = ref(false)
  const savingJobTimeout = ref(false)
  const probing = ref(false)
  const error = ref<string | null>(null)

  // 结构化配置覆盖：values/effective 都是扁平的「点路径 → 值」映射。
  const overlay = ref<OverlayPayload | null>(null)
  const overlayDraft = ref<Record<string, unknown>>({})
  const overlayLoading = ref(false)
  const savingOverlay = ref(false)
  const deletingOverlay = ref(false)
  const overlayError = ref<string | null>(null)
  const overlayUnavailable = ref(false)
  const overlayFieldErrors = ref<Record<string, string>>({})
  const overlayGeneralError = ref<string | null>(null)
  const overlaySavedMessage = ref('')

  // 受管字段（managed_by 非空，如 queue.job_timeout）不计入 dirty：
  // 它们不进入 draft，旧覆盖残留值也不能算作用户改动。
  const dirtyPaths = computed(() => {
    if (!overlay.value) return []
    const managed = managedPaths(overlay.value.schema)
    return diffPaths(overlay.value.values ?? {}, overlayDraft.value).filter(path => !managed.has(path))
  })

  async function fetchSettings() {
    loading.value = true
    error.value = null
    try {
      settings.value = await api<SettingsData>('/settings')
    } catch (e) {
      if (getHttpStatus(e) === 404) {
        // 降级只读配置示例
        settings.value = {
          server: {
            listen: ':8000',
            cors_origins: ['*'],
            log_level: 'info',
            log_format: 'text'
          },
          storage: {
            data_dir: './data',
            ttl: {
              defaults: '7d',
              versioned: '30d',
              failed: '1d'
            },
            driver: 'sqlite'
          },
          runner: {
            concurrency: 4,
            engine_type: 'podman',
            engine_socket: '/run/podman/podman.sock',
            network: 'bridge'
          },
          build: {
            default_distro: 'openwrt'
          },
          version: {
            version: 'v1.0.0-dev',
            build_time: '2026-10-28',
            go_version: 'go1.24'
          },
          engine: {
            type: 'podman',
            version: '5.2.0',
            socket: '/run/podman/podman.sock',
            latency_ms: 2,
            containers: 1
          }
        }
      } else {
        error.value = getApiErrorMessage(e, '无法获取系统设置')
      }
    } finally {
      loading.value = false
    }
  }

  async function fetchJobTimeout() {
    try {
      jobTimeout.value = await api<JobTimeoutData>('/settings/job-timeout')
    } catch {
      // 旧后端没有该端点时降级为未设置状态
      jobTimeout.value = { job_timeout: '10m0s', configured: false }
    }
  }

  async function saveJobTimeout(value: string) {
    savingJobTimeout.value = true
    try {
      jobTimeout.value = await api<JobTimeoutData>('/settings/job-timeout', {
        method: 'PUT',
        body: { job_timeout: value }
      })
    } finally {
      savingJobTimeout.value = false
    }
  }

  function applyOverlay(payload: OverlayPayload) {
    overlay.value = payload
    // 受管字段由独立卡片管理：不进入 draft，旧覆盖残留值也不回传（后端会对受管路径返回 422）。
    overlayDraft.value = omitManagedValues(cloneTree(payload.values ?? {}), managedPaths(payload.schema))
    overlayFieldErrors.value = {}
    overlayGeneralError.value = null
  }

  async function fetchOverlay() {
    overlayLoading.value = true
    overlayError.value = null
    try {
      const res = await api<OverlayPayload>('/settings/overlay')
      overlayUnavailable.value = false
      applyOverlay(res)
    } catch (e) {
      if (getHttpStatus(e) === 404) {
        // 旧后端没有结构化接口时退回专家模式
        overlay.value = null
        overlayUnavailable.value = true
      } else {
        overlayError.value = getApiErrorMessage(e, '无法加载结构化配置')
      }
    } finally {
      overlayLoading.value = false
    }
  }

  async function saveOverlay(): Promise<boolean> {
    const current = overlay.value
    if (!current) return false
    savingOverlay.value = true
    overlayFieldErrors.value = {}
    overlayGeneralError.value = null
    overlaySavedMessage.value = ''
    try {
      const res = await api<OverlayPayload>('/settings/overlay', {
        method: 'PUT',
        // 双保险：draft 入口已剔除受管路径，发送前再按 schema 兜底剔除一次。
        body: { values: omitManagedValues(cloneTree(overlayDraft.value), managedPaths(current.schema)) }
      })
      applyOverlay(res)
      overlaySavedMessage.value = '已保存，重启后生效'
      return true
    } catch (e) {
      const parsed = extractFieldErrors(e)
      const fields = { ...parsed.fields }
      let general = parsed.general
      // 后端 422 只返回 detail 文本时，尽量把提到字段路径的错误落到对应字段下。
      if (general && overlay.value) {
        outer: for (const section of overlay.value.schema.sections) {
          for (const field of section.fields) {
            if (general.includes(field.path)) {
              fields[field.path] = general
              general = null
              break outer
            }
          }
        }
      }
      overlayFieldErrors.value = fields
      overlayGeneralError.value = general ?? (Object.keys(fields).length ? null : getApiErrorMessage(e, '保存失败'))
      return false
    } finally {
      savingOverlay.value = false
    }
  }

  async function deleteOverlay(): Promise<boolean> {
    deletingOverlay.value = true
    overlayGeneralError.value = null
    overlaySavedMessage.value = ''
    try {
      await api('/settings/overlay', { method: 'DELETE' })
      if (overlay.value) applyOverlay({ ...overlay.value, configured: false, values: {}, secrets_set: [] })
      else overlayDraft.value = {}
      overlaySavedMessage.value = '已删除全部覆盖，重启后生效'
      return true
    } catch (e) {
      overlayGeneralError.value = getApiErrorMessage(e, '删除失败')
      return false
    } finally {
      deletingOverlay.value = false
    }
  }

  // 空值（空字符串、空数组）视为未覆盖：直接从稀疏覆盖里删除。
  function setDraftValue(path: string, value: unknown) {
    // 受管字段由对应卡片管理，不允许经 draft 编辑或回传。
    if (overlay.value && managedPaths(overlay.value.schema).has(path)) return
    if (isEmptyValue(value)) overlayDraft.value = omitPath(overlayDraft.value, path)
    else overlayDraft.value = { ...overlayDraft.value, [path]: cloneTree(value) }
    overlaySavedMessage.value = ''
  }

  function resetDraftValue(path: string) {
    overlayDraft.value = omitPath(overlayDraft.value, path)
    overlaySavedMessage.value = ''
  }

  function discardDraft() {
    // 放弃改动回到服务器状态时同样剔除受管字段，保持「受管值不进 draft」的不变式。
    const managed = overlay.value ? managedPaths(overlay.value.schema) : new Set<string>()
    overlayDraft.value = omitManagedValues(cloneTree(overlay.value?.values ?? {}), managed)
  }

  async function fetchConfigOverlay() {
    try {
      const res = await api<{ config: string, configured: boolean }>('/settings/config')
      configOverlay.value = res.config ?? ''
      configConfigured.value = !!res.configured
    } catch {
      /* 旧后端没有该端点时留空 */
    }
  }

  async function saveConfigOverlay(value: string) {
    savingConfig.value = true
    try {
      const res = await api<{ config: string, configured: boolean }>('/settings/config', {
        method: 'PUT',
        body: { config: value }
      })
      configOverlay.value = res.config ?? value
      configConfigured.value = true
    } finally {
      savingConfig.value = false
    }
  }

  async function probeEngine() {
    probing.value = true
    try {
      const res = await api<SettingsData['engine']>('/engine/probe', { method: 'POST' })
      if (settings.value && res) {
        settings.value.engine = res
      }
      return res
    } catch (e) {
      if (getHttpStatus(e) === 404) {
        // 模拟探测
        if (settings.value?.engine) {
          settings.value.engine.latency_ms = Math.floor(Math.random() * 5) + 1
        }
        return settings.value?.engine
      }
      throw e
    } finally {
      probing.value = false
    }
  }

  return {
    settings,
    jobTimeout,
    configOverlay,
    configConfigured,
    loading,
    savingConfig,
    savingJobTimeout,
    probing,
    error,
    overlay,
    overlayDraft,
    overlayLoading,
    savingOverlay,
    deletingOverlay,
    overlayError,
    overlayUnavailable,
    overlayFieldErrors,
    overlayGeneralError,
    overlaySavedMessage,
    dirtyPaths,
    fetchSettings,
    fetchJobTimeout,
    fetchOverlay,
    saveOverlay,
    deleteOverlay,
    setDraftValue,
    resetDraftValue,
    discardDraft,
    fetchConfigOverlay,
    saveConfigOverlay,
    saveJobTimeout,
    probeEngine
  }
}
