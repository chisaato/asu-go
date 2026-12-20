// 设置页的纯函数工具：时长解析/格式化、点路径读写、脏值 diff 与错误提取。

export type OverlayFieldType =
  | 'string'
  | 'text'
  | 'int'
  | 'float'
  | 'bool'
  | 'duration'
  | 'select'
  | 'string_list'
  | 'mirror_list'
  | 'path'
  | 'secret'

export interface OverlayOption {
  value: string
  label: string
}

export interface OverlayField {
  path: string
  label: string
  description: string
  type: OverlayFieldType
  group?: string
  options?: OverlayOption[]
  min?: number
  max?: number
  unit?: string
  managed_by?: string
  secret?: boolean
}

export interface OverlaySection {
  id: string
  label: string
  description: string
  icon: string
  fields: OverlayField[]
}

export interface OverlaySchema {
  sections: OverlaySection[]
}

export interface OverlayPayload {
  configured: boolean
  values: Record<string, unknown>
  effective: Record<string, unknown>
  secrets_set: string[]
  schema: OverlaySchema
}

export interface MirrorEntry {
  from: string
  to: string
}

export type DurationUnit = 's' | 'm' | 'h' | 'd'

export const DURATION_UNITS: ReadonlyArray<{ value: DurationUnit, label: string }> = [
  { value: 's', label: '秒' },
  { value: 'm', label: '分钟' },
  { value: 'h', label: '小时' },
  { value: 'd', label: '天' }
]

const UNIT_MS: Record<DurationUnit, number> = {
  s: 1000,
  m: 60_000,
  h: 3_600_000,
  d: 86_400_000
}

// Go duration 支持 ns/us/µs/ms/s/m/h，这里额外兼容 d（天），方便表单输入。
const DURATION_TOKEN = /(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h|d)/g
const TOKEN_MS: Record<string, number> = {
  ns: 1e-6,
  us: 1e-3,
  'µs': 1e-3,
  ms: 1,
  s: 1000,
  m: 60_000,
  h: 3_600_000,
  d: 86_400_000
}

// parseDuration 把 Go duration 字符串解析为毫秒；无单位、负数或夹杂非法字符时返回 null。
export function parseDuration(input: string | null | undefined): number | null {
  const text = (input ?? '').trim()
  if (!text) return null
  let total = 0
  let consumed = 0
  for (const match of text.matchAll(DURATION_TOKEN)) {
    if (match.index !== consumed) return null
    total += Number(match[1]) * TOKEN_MS[match[2]]
    consumed = match.index + match[0].length
  }
  if (consumed !== text.length) return null
  return Math.round(total)
}

// formatDuration 选择能被整除的最大单位，便于阅读（如 168h → 7 天，1h30m → 90 分钟）。
export function formatDuration(ms: number): { amount: number, unit: DurationUnit } {
  if (!Number.isFinite(ms) || ms <= 0) return { amount: 0, unit: 's' }
  if (ms % UNIT_MS.d === 0) return { amount: ms / UNIT_MS.d, unit: 'd' }
  if (ms % UNIT_MS.h === 0) return { amount: ms / UNIT_MS.h, unit: 'h' }
  if (ms % UNIT_MS.m === 0) return { amount: ms / UNIT_MS.m, unit: 'm' }
  return { amount: Math.round(ms) / 1000, unit: 's' }
}

export function formatDurationLabel(ms: number): string {
  const { amount, unit } = formatDuration(ms)
  const label = DURATION_UNITS.find(item => item.value === unit)?.label ?? '秒'
  return `${amount} ${label}`
}

// msToGoDuration 输出合法的 Go duration（天会展开成小时，如 7d → 168h）。
export function msToGoDuration(ms: number): string {
  const total = Math.round(ms)
  if (!Number.isFinite(total) || total <= 0) return '0s'
  const parts: string[] = []
  let rest = total
  for (const [unit, size] of [['h', UNIT_MS.h], ['m', UNIT_MS.m], ['s', 1000], ['ms', 1]] as const) {
    const count = Math.floor(rest / size)
    if (count > 0) {
      parts.push(`${count}${unit}`)
      rest -= count * size
    }
  }
  return parts.join('')
}

export function toGoDuration(amount: number, unit: DurationUnit): string {
  if (!Number.isFinite(amount) || amount <= 0) return '0s'
  return msToGoDuration(amount * UNIT_MS[unit])
}

export interface BuildDefaultsData {
  job_timeout: string
  default_rootfs_size_mb: number
  default_kernel_size_mb: number
}

export interface BuildDefaultsErrors {
  job_timeout?: string
  default_rootfs_size_mb?: string
  default_kernel_size_mb?: string
}

// validateBuildDefaults 在提交前做本地校验；maxRootfsSizeMb 取自生效配置，可省略。
export function validateBuildDefaults(input: BuildDefaultsData, maxRootfsSizeMb?: number): BuildDefaultsErrors {
  const errors: BuildDefaultsErrors = {}
  const timeout = parseDuration(input.job_timeout)
  if (timeout === null || timeout <= 0) errors.job_timeout = '构建超时必须为正的时长，例如 30m'
  if (!Number.isInteger(input.default_rootfs_size_mb) || input.default_rootfs_size_mb < 0) {
    errors.default_rootfs_size_mb = '必须为 0 或正整数'
  } else if (maxRootfsSizeMb !== undefined && maxRootfsSizeMb > 0 && input.default_rootfs_size_mb > maxRootfsSizeMb) {
    errors.default_rootfs_size_mb = `不得超过 ${maxRootfsSizeMb} MB`
  }
  if (!Number.isInteger(input.default_kernel_size_mb) || input.default_kernel_size_mb < 0) {
    errors.default_kernel_size_mb = '必须为 0 或正整数'
  }
  return errors
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

// 覆盖树是扁平的「点路径 → 值」映射，路径本身就是完整键名。
export function getPath(tree: Record<string, unknown>, path: string): unknown {
  return Object.prototype.hasOwnProperty.call(tree, path) ? tree[path] : undefined
}

export function hasPath(tree: Record<string, unknown>, path: string): boolean {
  return Object.prototype.hasOwnProperty.call(tree, path)
}

export function setPath(tree: Record<string, unknown>, path: string, value: unknown): void {
  tree[path] = value
}

export function deletePath(tree: Record<string, unknown>, path: string): void {
  Reflect.deleteProperty(tree, path)
}

export function omitPath(tree: Record<string, unknown>, path: string): Record<string, unknown> {
  const next = { ...tree }
  Reflect.deleteProperty(next, path)
  return next
}

// cloneTree 只处理 JSON 形态的数据（设置覆盖树），避免 structuredClone 遇到响应式代理。
export function cloneTree<T>(value: T): T {
  return JSON.parse(JSON.stringify(value ?? null)) as T
}

export function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  return JSON.stringify(a) === JSON.stringify(b)
}

// diffPaths 比较两份稀疏覆盖，返回新增、删除或改值的点路径。
export function diffPaths(base: Record<string, unknown>, draft: Record<string, unknown>): string[] {
  const keys = new Set([...Object.keys(base), ...Object.keys(draft)])
  const changed: string[] = []
  for (const key of keys) {
    const inBase = hasPath(base, key)
    const inDraft = hasPath(draft, key)
    if (inBase !== inDraft || !sameValue(base[key], draft[key])) changed.push(key)
  }
  return changed.sort()
}

// managedPaths 收集 schema 中由其他卡片管理的字段路径（managed_by 非空）。
export function managedPaths(schema: OverlaySchema): Set<string> {
  const paths = new Set<string>()
  for (const section of schema.sections) {
    for (const field of section.fields) {
      if (field.managed_by) paths.add(field.path)
    }
  }
  return paths
}

// omitManagedValues 从稀疏覆盖里剔除受管字段路径：
// 旧覆盖可能残留受管值（如 queue.job_timeout），整体回传会被后端 422 拒绝。
export function omitManagedValues(values: Record<string, unknown>, managed: Set<string>): Record<string, unknown> {
  const next: Record<string, unknown> = {}
  for (const [path, value] of Object.entries(values)) {
    if (!managed.has(path)) next[path] = value
  }
  return next
}

export function isEmptyValue(value: unknown): boolean {
  return value === '' || value === null || value === undefined || (Array.isArray(value) && value.length === 0)
}

// normalizeMirrors 兼容对象行与 "from->to" 字符串，统一成可编辑的行。
export function normalizeMirrors(value: unknown): MirrorEntry[] {
  if (!Array.isArray(value)) return []
  const rows: MirrorEntry[] = []
  for (const entry of value) {
    if (isPlainObject(entry)) {
      // Go 端的 config.Mirror 只有 yaml 标签，JSON 序列化后是 From/To；
      // 前端保存时用 from/to，两种大小写都要兼容。
      rows.push({ from: String(entry.from ?? entry.From ?? ''), to: String(entry.to ?? entry.To ?? '') })
      continue
    }
    if (typeof entry === 'string') {
      const [from = '', to = ''] = entry.split(/\s*(?:->|=>)\s*/)
      rows.push({ from, to })
    }
  }
  return rows
}

export interface ParsedApiErrors {
  fields: Record<string, string>
  general: string | null
}

// extractFieldErrors 从 422 响应里取出字段级错误，其余归为整体错误。
export function extractFieldErrors(error: unknown): ParsedApiErrors {
  const fields: Record<string, string> = {}
  let general: string | null = null
  const data = isPlainObject(error) ? error.data : undefined
  if (isPlainObject(data)) {
    const raw = data.errors
    if (Array.isArray(raw)) {
      for (const item of raw) {
        if (!isPlainObject(item)) continue
        const path = typeof item.path === 'string' ? item.path : typeof item.field === 'string' ? item.field : ''
        const message = typeof item.message === 'string' ? item.message : ''
        if (path && message) fields[path] = message
        else if (message && !general) general = message
      }
    } else if (isPlainObject(raw)) {
      for (const [path, message] of Object.entries(raw)) {
        if (typeof message === 'string') fields[path] = message
      }
    }
    if (!general && typeof data.detail === 'string') general = data.detail
  }
  if (!general && Object.keys(fields).length === 0 && isPlainObject(error) && typeof error.message === 'string') {
    general = error.message
  }
  return { fields, general }
}

// formatSettingValue 把生效值渲染成一句可读的提示。
export function formatSettingValue(field: OverlayField, value: unknown): string {
  if (value === undefined || value === null || value === '') return '未设置'
  if (field.type === 'bool') return value ? '开启' : '关闭'
  if (field.type === 'secret') return '已设置'
  if (field.type === 'duration' && typeof value === 'string') {
    const ms = parseDuration(value)
    return ms === null ? value : `${value}（${formatDurationLabel(ms)}）`
  }
  if (Array.isArray(value)) {
    if (field.type === 'mirror_list') {
      const rows = normalizeMirrors(value)
      return rows.length ? rows.map(row => `${row.from} → ${row.to}`).join('，') : '未设置'
    }
    return value.length ? value.join('，') : '未设置'
  }
  if (isPlainObject(value)) return JSON.stringify(value)
  if (field.type === 'select') {
    const match = field.options?.find(option => option.value === String(value))
    return match?.label ?? String(value)
  }
  return String(value)
}
