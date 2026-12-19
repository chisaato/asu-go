// API Token 的前端类型与纯函数：状态判定、时间展示与本地时间转换。

export interface ApiToken {
  id: string
  name: string
  prefix: string
  created_at: string
  last_used_at?: string | null
  expires_at?: string | null
  revoked_at?: string | null
}

export interface CreatedApiToken extends ApiToken {
  token: string
}

export type TokenState = 'active' | 'expired' | 'revoked'

export function tokenState(token: Pick<ApiToken, 'revoked_at' | 'expires_at'>, now = Date.now()): TokenState {
  if (token.revoked_at) return 'revoked'
  if (token.expires_at) {
    const expires = Date.parse(token.expires_at)
    if (Number.isFinite(expires) && expires <= now) return 'expired'
  }
  return 'active'
}

const pad = (value: number) => String(value).padStart(2, '0')

// formatTokenTime 把后端 RFC3339 时间渲染成本地时区的「年-月-日 时:分」。
export function formatTokenTime(value?: string | null): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// localToRFC3339 把 datetime-local 的本地时间转换为后端要求的 RFC3339（UTC）。
export function localToRFC3339(value: string): string | null {
  if (!value) return null
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return null
  return date.toISOString()
}

// defaultExpiryInput 生成 datetime-local 可用的默认过期时间（本地时区）。
export function defaultExpiryInput(days: number, now = Date.now()): string {
  const date = new Date(now + days * 86_400_000)
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}
