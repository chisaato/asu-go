// 动态配置注册表的前端类型与纯函数：脏值 diff、保存载荷、展示格式化与错误解析。

import { cloneTree, formatDurationLabel, hasPath, normalizeMirrors, parseDuration, sameValue } from '~/utils/settings'

export type RegistryKind =
  | 'string'
  | 'int'
  | 'float'
  | 'bool'
  | 'duration'
  | 'string_list'
  | 'mirror_list'

export type RegistryStage = 'immediate' | 'next_build' | 'restart'

export interface RegistryOption {
  value: string
  label: string
}

export interface RegistryField {
  key: string
  section: string
  group?: string
  label: string
  description: string
  kind: RegistryKind
  default: unknown
  options?: RegistryOption[]
  min?: number | null
  max?: number | null
  unit?: string
  stage: RegistryStage
  secret: boolean
}

export interface RegistrySection {
  id: string
  title: string
  fields: RegistryField[]
}

export interface RegistrySchema {
  sections: RegistrySection[]
}

// values 只含显式设置的非 secret 值；secret 只通过 secrets_set 暴露是否已设置。
export interface RegistryValuesState {
  revision: string
  values: Record<string, unknown>
  effective: Record<string, unknown>
  defaults: Record<string, unknown>
  secrets_set: Record<string, boolean>
  invalid?: Record<string, string>
}

export interface RegistrySavePayload {
  values: Record<string, unknown>
  reset: string[]
}

export interface RegistrySecretEdit {
  value: string
  clear: boolean
}

export type RegistrySecretEdits = Record<string, RegistrySecretEdit | undefined>

export interface StartupEntry {
  label: string
  value: string
  secret: boolean
}

export interface StartupState {
  entries: StartupEntry[]
  note: string
}

// registryDirtyKeys 比较服务器值与草稿，外加 secret 的待写入/待清除编辑。
export function registryDirtyKeys(
  stored: Record<string, unknown>,
  draft: Record<string, unknown>,
  secrets: RegistrySecretEdits = {}
): string[] {
  const keys = new Set([...Object.keys(stored), ...Object.keys(draft)])
  const dirty: string[] = []
  for (const key of keys) {
    const inStored = hasPath(stored, key)
    const inDraft = hasPath(draft, key)
    if (inStored !== inDraft || !sameValue(stored[key], draft[key])) dirty.push(key)
  }
  for (const [key, edit] of Object.entries(secrets)) {
    if (edit && (edit.clear || edit.value.trim() !== '')) dirty.push(key)
  }
  return [...new Set(dirty)].sort()
}

// buildRegistryPayload 把草稿拆成后端需要的 values（写入）与 reset（删除、回退默认）。
export function buildRegistryPayload(
  stored: Record<string, unknown>,
  draft: Record<string, unknown>,
  secrets: RegistrySecretEdits = {}
): RegistrySavePayload {
  const values: Record<string, unknown> = {}
  const reset: string[] = []
  const keys = new Set([...Object.keys(stored), ...Object.keys(draft)])
  for (const key of keys) {
    const inStored = hasPath(stored, key)
    const inDraft = hasPath(draft, key)
    if (inDraft && (!inStored || !sameValue(stored[key], draft[key]))) {
      values[key] = cloneTree(draft[key])
    } else if (inStored && !inDraft) {
      reset.push(key)
    }
  }
  for (const [key, edit] of Object.entries(secrets)) {
    if (!edit) continue
    if (edit.clear) reset.push(key)
    else if (edit.value.trim() !== '') values[key] = edit.value
  }
  return { values, reset: [...new Set(reset)].sort() }
}

// formatRegistryValue 把值渲染成一句可读提示；secret 永远只显示是否已设置。
export function formatRegistryValue(field: RegistryField, value: unknown): string {
  if (field.secret) return value ? '已设置' : '未设置'
  if (field.kind === 'bool') return value === undefined || value === null ? '未设置' : value ? '开启' : '关闭'
  if (value === undefined || value === null || value === '') return '未设置'
  switch (field.kind) {
    case 'duration': {
      const text = String(value)
      const ms = parseDuration(text)
      return ms === null ? text : `${text}（${formatDurationLabel(ms)}）`
    }
    case 'string_list':
      return Array.isArray(value) && value.length ? value.map(String).join('，') : '空列表'
    case 'mirror_list': {
      const rows = normalizeMirrors(value)
      return rows.length ? rows.map(row => `${row.from} → ${row.to}`).join('，') : '空列表'
    }
    case 'string': {
      const match = field.options?.find(option => option.value === String(value))
      return match?.label ?? String(value)
    }
    default:
      return String(value)
  }
}

export function secretSummary(isSet: boolean, edited = false): string {
  if (edited) return '待更新'
  return isSet ? '已设置' : '未设置'
}

export function secretPlaceholder(isSet: boolean): string {
  return isSet ? '已设置，留空保持不变' : '未设置'
}

export interface StageMeta {
  label: string
  color: 'success' | 'info' | 'warning'
  icon: string
}

const STAGE_META: Record<RegistryStage, StageMeta> = {
  immediate: { label: '立即生效', color: 'success', icon: 'i-lucide-zap' },
  next_build: { label: '下次构建生效', color: 'info', icon: 'i-lucide-hammer' },
  restart: { label: '重启后生效', color: 'warning', icon: 'i-lucide-power' }
}

export function stageMeta(stage: RegistryStage): StageMeta {
  return STAGE_META[stage] ?? STAGE_META.immediate
}

const SECTION_ICONS: Record<string, string> = {
  server: 'i-lucide-globe',
  admin: 'i-lucide-shield-check',
  queue: 'i-lucide-list-checks',
  build: 'i-lucide-hammer',
  cleaner: 'i-lucide-brush',
  runtime: 'i-lucide-container',
  runner: 'i-lucide-cpu',
  mirror_cache: 'i-lucide-archive',
  mods: 'i-lucide-puzzle',
  metadata: 'i-lucide-database',
  diagnostics: 'i-lucide-stethoscope'
}

export function registrySectionIcon(id: string): string {
  return SECTION_ICONS[id] ?? 'i-lucide-sliders-horizontal'
}

const SECTION_HINTS: Record<string, string> = {
  server: '请求入口、默认发行版与跨域来源。',
  admin: '管理后台会话、令牌与 OIDC 单点登录。',
  queue: '并发上限、排队上限与产物保留期。',
  build: '请求校验与分区大小默认值。',
  cleaner: '后台清理任务的运行节奏。',
  runtime: '容器运行时与镜像拉取策略。',
  runner: '构建进程、包缓存与仓库镜像。',
  mirror_cache: '内嵌的仓库镜像缓存，减少对上游镜像站的重复请求。',
  mods: '构建期注入的修改策略，可按请求方退出。',
  metadata: '上游元数据同步与缓存。',
  diagnostics: '诊断记录与容器的保留策略。'
}

export function registrySectionHint(id: string): string | undefined {
  return SECTION_HINTS[id]
}

export function isRegistryValuesState(value: unknown): value is RegistryValuesState {
  if (typeof value !== 'object' || value === null) return false
  const state = value as Partial<RegistryValuesState>
  return typeof state.revision === 'string' && typeof state.values === 'object' && state.values !== null
}

export type RegistryErrorKind = 'conflict' | 'validation' | 'unknown'

export interface ParsedRegistryError {
  kind: RegistryErrorKind
  message: string
  state?: RegistryValuesState
}

// parseRegistryError 统一解析注册表接口的错误：409 带最新 state，400/422 是校验错误。
export function parseRegistryError(error: unknown): ParsedRegistryError {
  const err = (typeof error === 'object' && error !== null ? error : {}) as {
    status?: number
    statusCode?: number
    message?: string
    data?: unknown
  }
  const status = err.status ?? err.statusCode
  const data = (typeof err.data === 'object' && err.data !== null ? err.data : {}) as {
    error?: unknown
    detail?: unknown
    state?: unknown
  }
  const message = typeof data.error === 'string' && data.error
    ? data.error
    : typeof data.detail === 'string' && data.detail
      ? data.detail
      : err.message || '保存失败'
  if (status === 409) {
    return { kind: 'conflict', message, state: isRegistryValuesState(data.state) ? data.state : undefined }
  }
  if (status === 400 || status === 422) return { kind: 'validation', message }
  return { kind: 'unknown', message }
}
