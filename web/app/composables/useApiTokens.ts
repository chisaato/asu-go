import type { ApiToken, CreatedApiToken } from '~/utils/tokens'

export function useApiTokens() {
  const api = useAdminApi()
  const tokens = ref<ApiToken[]>([])
  const loading = ref(false)
  const creating = ref(false)
  const revoking = ref<string | null>(null)
  const error = ref<string | null>(null)
  const createError = ref<string | null>(null)

  async function fetchTokens() {
    loading.value = true
    error.value = null
    try {
      const res = await api<{ tokens: ApiToken[] }>('/tokens')
      tokens.value = res.tokens ?? []
    } catch (e) {
      error.value = getApiErrorMessage(e, '无法加载 API Token')
    } finally {
      loading.value = false
    }
  }

  async function createToken(name: string, expiresAt?: string | null): Promise<CreatedApiToken> {
    creating.value = true
    createError.value = null
    try {
      const body: Record<string, unknown> = { name }
      if (expiresAt) body.expires_at = expiresAt
      const created = await api<CreatedApiToken>('/tokens', { method: 'POST', body })
      await fetchTokens()
      return created
    } catch (e) {
      createError.value = getApiErrorMessage(e, '创建 Token 失败')
      throw e
    } finally {
      creating.value = false
    }
  }

  async function revokeToken(id: string): Promise<boolean> {
    revoking.value = id
    error.value = null
    try {
      await api(`/tokens/${id}`, { method: 'DELETE' })
      await fetchTokens()
      return true
    } catch (e) {
      error.value = getApiErrorMessage(e, '撤销 Token 失败')
      return false
    } finally {
      revoking.value = null
    }
  }

  return { tokens, loading, creating, revoking, error, createError, fetchTokens, createToken, revokeToken }
}
