import { describe, expect, it } from 'vitest'
import {
  MIRROR_PRESETS,
  addMirrorPreset,
  findMirrorPreset,
  groupMirrorPresets,
  hasMirrorRule
} from '../app/utils/mirrorPresets'

describe('镜像站模板', () => {
  it('按 id 查找模板', () => {
    expect(findMirrorPreset('ustc-openwrt')).toMatchObject({
      site: '中科大',
      distro: 'openwrt',
      from: 'https://downloads.openwrt.org/',
      to: 'https://mirrors.ustc.edu.cn/openwrt/'
    })
    expect(findMirrorPreset('missing')).toBeUndefined()
  })

  it('包含 10 条具体规则且前后缀都以 / 结尾', () => {
    expect(MIRROR_PRESETS).toHaveLength(10)
    for (const preset of MIRROR_PRESETS) {
      expect(preset.from.endsWith('/')).toBe(true)
      expect(preset.to.endsWith('/')).toBe(true)
    }
  })

  it('按站点分组，中科大下有两个发行版', () => {
    const groups = groupMirrorPresets()
    const ustc = groups.find(group => group.site === '中科大')
    expect(ustc?.presets.map(preset => preset.distro)).toEqual(['openwrt', 'immortalwrt'])
    expect(groups.map(group => group.site)).toContain('清华 TUNA')
  })

  it('完全相同（忽略首尾空格）的规则不重复添加', () => {
    const existing = [{ from: ' https://downloads.openwrt.org/ ', to: 'https://mirrors.ustc.edu.cn/openwrt/' }]
    const preset = findMirrorPreset('ustc-openwrt')!
    expect(hasMirrorRule(existing, preset)).toBe(true)
    const result = addMirrorPreset(existing, preset)
    expect(result.added).toBe(false)
    expect(result.rows).toBe(existing)
  })

  it('不同模板追加为具体的 from/to 规则', () => {
    const preset = findMirrorPreset('tuna-openwrt')!
    const result = addMirrorPreset([], preset)
    expect(result.added).toBe(true)
    expect(result.rows).toEqual([{
      from: 'https://downloads.openwrt.org/',
      to: 'https://mirrors.tuna.tsinghua.edu.cn/openwrt/'
    }])
  })

  it('同站点不同发行版不算重复', () => {
    const openwrt = findMirrorPreset('ustc-openwrt')!
    const immortalwrt = findMirrorPreset('ustc-immortalwrt')!
    const first = addMirrorPreset([], openwrt)
    const second = addMirrorPreset(first.rows, immortalwrt)
    expect(second.added).toBe(true)
    expect(second.rows).toHaveLength(2)
  })
})
