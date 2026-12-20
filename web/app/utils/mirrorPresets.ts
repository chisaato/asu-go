// 镜像站模板：只负责给「仓库镜像」表单填值，保存的仍是具体的 from/to 前缀替换规则。

import type { MirrorEntry } from '~/utils/settings'

export type MirrorDistro = 'openwrt' | 'immortalwrt'

export interface MirrorPreset {
  id: string
  site: string
  distro: MirrorDistro
  from: string
  to: string
}

// 上游下载源固定，只有镜像前缀随站点与发行版变化。
const OPENWRT_FROM = 'https://downloads.openwrt.org/'
const IMMORTALWRT_FROM = 'https://downloads.immortalwrt.org/'

export const MIRROR_PRESETS: MirrorPreset[] = [
  { id: 'ustc-openwrt', site: '中科大', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.ustc.edu.cn/openwrt/' },
  { id: 'ustc-immortalwrt', site: '中科大', distro: 'immortalwrt', from: IMMORTALWRT_FROM, to: 'https://mirrors.ustc.edu.cn/immortalwrt/' },
  { id: 'tuna-openwrt', site: '清华 TUNA', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.tuna.tsinghua.edu.cn/openwrt/' },
  { id: 'sjtu-openwrt', site: '上海交大', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirror.sjtu.edu.cn/openwrt/' },
  { id: 'sjtu-immortalwrt', site: '上海交大', distro: 'immortalwrt', from: IMMORTALWRT_FROM, to: 'https://mirror.sjtu.edu.cn/immortalwrt/' },
  { id: 'bfsu-openwrt', site: '北外', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.bfsu.edu.cn/openwrt/' },
  { id: 'nju-openwrt', site: '南大', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.nju.edu.cn/openwrt/' },
  { id: 'tencent-openwrt', site: '腾讯云', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.cloud.tencent.com/openwrt/' },
  { id: 'huawei-openwrt', site: '华为云', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.huaweicloud.com/openwrt/' },
  { id: 'cernet-openwrt', site: 'CERNET', distro: 'openwrt', from: OPENWRT_FROM, to: 'https://mirrors.cernet.edu.cn/openwrt/' }
]

export function mirrorDistroLabel(distro: MirrorDistro): string {
  return distro === 'openwrt' ? 'OpenWrt' : 'ImmortalWrt'
}

export function findMirrorPreset(id: string): MirrorPreset | undefined {
  return MIRROR_PRESETS.find(preset => preset.id === id)
}

export interface MirrorPresetGroup {
  site: string
  presets: MirrorPreset[]
}

// 按站点聚合，保持模板列表里的原始顺序，供下拉分组展示。
export function groupMirrorPresets(presets: MirrorPreset[] = MIRROR_PRESETS): MirrorPresetGroup[] {
  const groups: MirrorPresetGroup[] = []
  for (const preset of presets) {
    const group = groups.find(item => item.site === preset.site)
    if (group) group.presets.push(preset)
    else groups.push({ site: preset.site, presets: [preset] })
  }
  return groups
}

// 已存在完全相同的前缀替换规则（忽略首尾空格）时视为重复。
export function hasMirrorRule(rows: MirrorEntry[], preset: MirrorPreset): boolean {
  return rows.some(row => row.from.trim() === preset.from && row.to.trim() === preset.to)
}

export interface AddMirrorPresetResult {
  rows: MirrorEntry[]
  added: boolean
}

export function addMirrorPreset(rows: MirrorEntry[], preset: MirrorPreset): AddMirrorPresetResult {
  if (hasMirrorRule(rows, preset)) return { rows, added: false }
  return { rows: [...rows, { from: preset.from, to: preset.to }], added: true }
}
