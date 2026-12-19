import { describe, expect, it } from 'vitest'
import { plainNumberFormat } from '../app/utils/format'

describe('数值输入格式', () => {
  it('不使用千分位分组', () => {
    const formatter = new Intl.NumberFormat('zh-CN', plainNumberFormat)
    expect(formatter.format(1234567)).toBe('1234567')
    expect(formatter.format(1234.5)).toBe('1234.5')
  })
})
