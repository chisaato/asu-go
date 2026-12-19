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

// useSettings 只负责运行时概览与引擎探测；动态配置由 useRegistrySettings 管理。
export function useSettings() {
  const api = useAdminApi()
  const settings = ref<SettingsData | null>(null)
  const loading = ref(false)
  const probing = ref(false)
  const error = ref<string | null>(null)

  async function fetchSettings() {
    loading.value = true
    error.value = null
    try {
      settings.value = await api<SettingsData>('/settings')
    } catch (e) {
      error.value = getApiErrorMessage(e, '无法获取系统设置')
    } finally {
      loading.value = false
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
    } finally {
      probing.value = false
    }
  }

  return {
    settings,
    loading,
    probing,
    error,
    fetchSettings,
    probeEngine
  }
}
