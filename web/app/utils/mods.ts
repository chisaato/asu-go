// 构建修改 (Mods) 的前端类型与纯函数：列表归一化、适用条件描述、请求归一化、响应归一化与结果分组。

export interface ModMatch {
  distros: string[]
  targets: string[]
  profiles: string[]
  packages: string[]
  filesystems: string[]
}

export interface ModItem {
  id: string
  name: string
  description: string
  enabled: boolean
  when: ModMatch
  changes: string[]
}

export interface ModMatchDimension {
  key: keyof ModMatch
  label: string
  values: string[]
}

export interface ModMatchSummary {
  always: boolean
  dimensions: ModMatchDimension[]
  text: string
}

export interface ModMirror {
  from: string
  to: string
}

export interface ModConfigEdit {
  key: string
  value: string
}

export interface ModEffects {
  mirrors: ModMirror[]
  config: ModConfigEdit[]
  script: string[]
}

export interface ModApplied {
  id: string
  name: string
  effects: ModEffects
}

export interface ModSkipped {
  id: string
  name: string
  reason: string
}

export interface ModPreviewRequest {
  distro: string
  version: string
  target: string
  profile: string
  packages: string[]
  filesystem: string
  kernel_size_mb: number
  mods_disabled: string[]
}

export interface ModPreviewResponse {
  applied: ModApplied[]
  skipped: ModSkipped[]
  mirrors: ModMirror[]
  config: ModConfigEdit[]
}

export interface ModPreviewFormState {
  distro: string
  version: string
  target: string
  profile: string
  packages: string[]
  filesystem: string
  kernel_size_mb?: number | null
  mods_disabled: string[]
}

export interface ModEffectCounts {
  mirrors: number
  config: number
  script: number
  total: number
}

export interface ModReasonMeta {
  label: string
  color: 'warning' | 'neutral' | 'info'
}

export interface ModAppliedGroupItem extends ModApplied {
  counts: ModEffectCounts
  hasEffects: boolean
}

export interface ModSkippedGroupItem extends ModSkipped {
  reasonMeta: ModReasonMeta
}

export interface GroupedModPreview {
  applied: ModAppliedGroupItem[]
  skipped: ModSkippedGroupItem[]
  mirrors: ModMirror[]
  config: ModConfigEdit[]
  appliedCount: number
  skippedCount: number
  mirrorCount: number
  configCount: number
}

export const MOD_DISTRO_OPTIONS: ReadonlyArray<{ label: string, value: string }> = [
  { label: 'ImmortalWrt', value: 'immortalwrt' },
  { label: 'OpenWrt 官方', value: 'openwrt' }
]

export const MOD_FILESYSTEM_OPTIONS: ReadonlyArray<string> = [
  'squashfs',
  'ext4',
  'initramfs'
]

const MATCH_DIMENSIONS: ReadonlyArray<{ key: keyof ModMatch, label: string }> = [
  { key: 'distros', label: '发行版' },
  { key: 'targets', label: '目标' },
  { key: 'profiles', label: 'Profile' },
  { key: 'packages', label: '包' },
  { key: 'filesystems', label: '文件系统' }
]

function normalizeTextList(raw: unknown): string[] {
  if (!Array.isArray(raw)) return []
  return raw
    .filter(item => item !== null && item !== undefined)
    .map(item => String(item).trim())
    .filter(Boolean)
}

export function normalizeModMatch(raw: unknown): ModMatch {
  const obj = (typeof raw === 'object' && raw !== null ? raw : {}) as Partial<Record<keyof ModMatch, unknown>>
  return {
    distros: normalizeTextList(obj.distros),
    targets: normalizeTextList(obj.targets),
    profiles: normalizeTextList(obj.profiles),
    packages: normalizeTextList(obj.packages),
    filesystems: normalizeTextList(obj.filesystems)
  }
}

export function normalizeModItem(raw: unknown): ModItem {
  const obj = (typeof raw === 'object' && raw !== null ? raw : {}) as {
    id?: unknown
    name?: unknown
    description?: unknown
    enabled?: unknown
    when?: unknown
    changes?: unknown
  }
  const id = String(obj.id ?? '')
  return {
    id,
    name: String(obj.name ?? id),
    description: String(obj.description ?? ''),
    enabled: Boolean(obj.enabled),
    when: normalizeModMatch(obj.when),
    changes: normalizeTextList(obj.changes)
  }
}

export function summarizeMatch(match?: Partial<ModMatch> | null): ModMatchSummary {
  const normalized = normalizeModMatch(match)
  const dimensions: ModMatchDimension[] = []
  for (const dim of MATCH_DIMENSIONS) {
    const values = normalized[dim.key]
    if (values.length > 0) {
      dimensions.push({ key: dim.key, label: dim.label, values })
    }
  }
  if (dimensions.length === 0) {
    return { always: true, dimensions: [], text: '总是应用' }
  }
  const text = dimensions.map(dim => `${dim.label}：${dim.values.join('、')}`).join('；')
  return { always: false, dimensions, text }
}

// describeMatch 把 when 匹配条件格式化为可读中文文案，空条件统一返回「总是应用」。
export function describeMatch(match?: Partial<ModMatch> | null): string {
  return summarizeMatch(match).text
}

export function createDefaultModPreviewForm(): ModPreviewFormState {
  return {
    distro: 'immortalwrt',
    version: '24.10.6',
    target: 'x86/64',
    profile: 'generic',
    packages: ['base-files'],
    filesystem: 'squashfs',
    kernel_size_mb: 128,
    mods_disabled: []
  }
}

// parsePackagesInput 把数组或空白/逗号分隔的字符串解析为去重后的包名列表。
export function parsePackagesInput(input: unknown): string[] {
  const tokens: string[] = []
  if (Array.isArray(input)) {
    for (const item of input) {
      if (typeof item !== 'string' && typeof item !== 'number') continue
      for (const part of String(item).split(/[\s,]+/)) {
        const trimmed = part.trim()
        if (trimmed) tokens.push(trimmed)
      }
    }
  } else if (typeof input === 'string') {
    for (const part of input.split(/[\s,]+/)) {
      const trimmed = part.trim()
      if (trimmed) tokens.push(trimmed)
    }
  }
  return Array.from(new Set(tokens))
}

// normalizeKernelSizeMB 把输入转为非负整数，空值或非法值回退为 0。
export function normalizeKernelSizeMB(value: unknown): number {
  if (value === null || value === undefined || value === '') return 0
  const num = typeof value === 'number' ? value : Number(String(value).trim())
  if (!Number.isFinite(num) || num <= 0) return 0
  return Math.trunc(num)
}

export function buildModPreviewPayload(form: ModPreviewFormState): ModPreviewRequest {
  return {
    distro: form.distro.trim(),
    version: form.version.trim(),
    target: form.target.trim(),
    profile: form.profile.trim(),
    packages: parsePackagesInput(form.packages),
    filesystem: form.filesystem.trim(),
    kernel_size_mb: normalizeKernelSizeMB(form.kernel_size_mb),
    mods_disabled: parsePackagesInput(form.mods_disabled)
  }
}

function normalizeMirrorList(raw: unknown): ModMirror[] {
  if (!Array.isArray(raw)) return []
  const list: ModMirror[] = []
  for (const item of raw) {
    if (typeof item !== 'object' || item === null) continue
    const obj = item as { from?: unknown, to?: unknown, From?: unknown, To?: unknown }
    const from = String(obj.from ?? obj.From ?? '')
    const to = String(obj.to ?? obj.To ?? '')
    if (from || to) list.push({ from, to })
  }
  return list
}

function normalizeConfigList(raw: unknown): ModConfigEdit[] {
  if (!Array.isArray(raw)) return []
  const list: ModConfigEdit[] = []
  for (const item of raw) {
    if (typeof item !== 'object' || item === null) continue
    const obj = item as { key?: unknown, value?: unknown, Key?: unknown, Value?: unknown }
    const key = String(obj.key ?? obj.Key ?? '')
    const value = String(obj.value ?? obj.Value ?? '')
    if (key) list.push({ key, value })
  }
  return list
}

function normalizeScriptList(raw: unknown): string[] {
  if (!Array.isArray(raw)) return []
  return raw
    .filter(item => item !== null && item !== undefined)
    .map(item => String(item))
}

export function normalizeModEffects(raw: unknown): ModEffects {
  const obj = (typeof raw === 'object' && raw !== null ? raw : {}) as {
    mirrors?: unknown
    config?: unknown
    script?: unknown
  }
  return {
    mirrors: normalizeMirrorList(obj.mirrors),
    config: normalizeConfigList(obj.config),
    script: normalizeScriptList(obj.script)
  }
}

// normalizeModPreviewResponse 兼容 Go nil 切片序列化为 null 的情况，保证各列表字段始终是数组。
export function normalizeModPreviewResponse(raw: unknown): ModPreviewResponse {
  const obj = (typeof raw === 'object' && raw !== null ? raw : {}) as {
    applied?: unknown
    skipped?: unknown
    mirrors?: unknown
    config?: unknown
  }
  const applied: ModApplied[] = Array.isArray(obj.applied)
    ? obj.applied
        .filter((item): item is Record<string, unknown> => typeof item === 'object' && item !== null)
        .map(item => ({
          id: String(item.id ?? ''),
          name: String(item.name ?? item.id ?? ''),
          effects: normalizeModEffects(item.effects)
        }))
    : []
  const skipped: ModSkipped[] = Array.isArray(obj.skipped)
    ? obj.skipped
        .filter((item): item is Record<string, unknown> => typeof item === 'object' && item !== null)
        .map(item => ({
          id: String(item.id ?? ''),
          name: String(item.name ?? item.id ?? ''),
          reason: String(item.reason ?? '')
        }))
    : []
  return {
    applied,
    skipped,
    mirrors: normalizeMirrorList(obj.mirrors),
    config: normalizeConfigList(obj.config)
  }
}

export function countModEffects(effects: ModEffects): ModEffectCounts {
  const mirrors = effects.mirrors.length
  const config = effects.config.length
  const script = effects.script.length
  return {
    mirrors,
    config,
    script,
    total: mirrors + config + script
  }
}

export function classifySkippedReason(reason: string): ModReasonMeta {
  const trimmed = reason.trim()
  if (trimmed.includes('请求方已退出')) {
    return { label: '请求方退出', color: 'warning' }
  }
  if (trimmed.includes('后台已禁用')) {
    return { label: '后台禁用', color: 'neutral' }
  }
  return { label: '条件不匹配', color: 'info' }
}

export function groupPreviewResults(preview: ModPreviewResponse): GroupedModPreview {
  const applied: ModAppliedGroupItem[] = preview.applied.map((item) => {
    const counts = countModEffects(item.effects)
    return {
      ...item,
      counts,
      hasEffects: counts.total > 0
    }
  })
  const skipped: ModSkippedGroupItem[] = preview.skipped.map(item => ({
    ...item,
    reasonMeta: classifySkippedReason(item.reason)
  }))
  return {
    applied,
    skipped,
    mirrors: preview.mirrors,
    config: preview.config,
    appliedCount: applied.length,
    skippedCount: skipped.length,
    mirrorCount: preview.mirrors.length,
    configCount: preview.config.length
  }
}
