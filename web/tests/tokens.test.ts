import { describe, expect, it } from 'vitest'
import { defaultExpiryInput, formatTokenTime, localToRFC3339, tokenState } from '../app/utils/tokens'

const base = { revoked_at: null, expires_at: null }

describe('API Token 状态', () => {
  const now = Date.parse('2026-01-01T00:00:00Z')

  it('区分有效、过期与已撤销', () => {
    expect(tokenState(base, now)).toBe('active')
    expect(tokenState({ ...base, expires_at: '2025-12-31T23:00:00Z' }, now)).toBe('expired')
    expect(tokenState({ ...base, expires_at: '2026-06-01T00:00:00Z' }, now)).toBe('active')
    expect(tokenState({ ...base, revoked_at: '2025-12-01T00:00:00Z' }, now)).toBe('revoked')
  })

  it('已撤销优先于过期', () => {
    expect(tokenState({
      revoked_at: '2025-12-01T00:00:00Z',
      expires_at: '2025-11-01T00:00:00Z'
    }, now)).toBe('revoked')
  })

  it('空时间显示占位', () => {
    expect(formatTokenTime(null)).toBe('—')
    expect(formatTokenTime(undefined)).toBe('—')
  })

  it('本地时间转换为 RFC3339', () => {
    expect(localToRFC3339('')).toBeNull()
    expect(localToRFC3339('not-a-date')).toBeNull()
    const rfc = localToRFC3339('2026-12-31T23:59')
    expect(rfc).toBe(new Date('2026-12-31T23:59').toISOString())
    expect(rfc?.endsWith('Z')).toBe(true)
  })

  it('默认过期输入是 datetime-local 格式', () => {
    expect(defaultExpiryInput(7, Date.parse('2026-01-01T00:00:00Z'))).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/)
  })
})
