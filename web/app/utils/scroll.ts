// 吸顶栏的滚动显隐判断：向下滚动收起，向上滚动或接近顶部时重新展开。

export interface StickyHideOptions {
  // 判定滚动方向所需的最小位移，过滤触控与惯性滚动的小幅抖动。
  threshold?: number
  // 距滚动容器顶部的安全距离，进入该范围始终显示。
  topOffset?: number
}

export function nextStickyHidden(
  current: boolean,
  previousY: number,
  y: number,
  options: StickyHideOptions = {}
): boolean {
  const threshold = options.threshold ?? 8
  const topOffset = options.topOffset ?? 64
  if (y <= topOffset) return false
  if (y > previousY + threshold) return true
  if (y < previousY - threshold) return false
  return current
}
