import { describe, expect, it } from 'vitest'
import { nextStickyHidden } from '../app/utils/scroll'

describe('吸顶选择器显隐', () => {
  it('接近顶部时始终显示', () => {
    expect(nextStickyHidden(true, 120, 40)).toBe(false)
    expect(nextStickyHidden(true, 40, 0)).toBe(false)
  })

  it('向下滚动隐藏、向上滚动显示', () => {
    expect(nextStickyHidden(false, 100, 140)).toBe(true)
    expect(nextStickyHidden(true, 140, 100)).toBe(false)
  })

  it('小幅抖动保持当前状态', () => {
    expect(nextStickyHidden(false, 100, 104)).toBe(false)
    expect(nextStickyHidden(true, 100, 96)).toBe(true)
  })

  it('顶部附近向下滚动不隐藏', () => {
    expect(nextStickyHidden(false, 0, 50)).toBe(false)
  })
})
