import { describe, expect, it } from 'vitest'
import {
  buildRegistryPayload,
  formatRegistryValue,
  isRegistryValuesState,
  parseRegistryError,
  registryDirtyKeys,
  secretPlaceholder,
  secretSummary,
  stageMeta
} from '../app/utils/registry'
import type { RegistryField, RegistryValuesState } from '../app/utils/registry'

const field = (patch: Partial<RegistryField> = {}): RegistryField => ({
  key: 'x',
  section: 's',
  label: 'X',
  description: '',
  kind: 'string',
  default: '',
  stage: 'immediate',
  secret: false,
  ...patch
})

const state = (revision: string, values: Record<string, unknown> = {}): RegistryValuesState => ({
  revision,
  values,
  effective: {},
  defaults: {},
  secrets_set: {}
})

describe('注册表脏值 diff', () => {
  it('识别新增、改值，未变化的不计', () => {
    expect(registryDirtyKeys({ a: 1, b: 'x' }, { a: 2, b: 'x', c: true })).toEqual(['a', 'c'])
  })

  it('删除已有键也算脏（保存时走 reset）', () => {
    expect(registryDirtyKeys({ a: 1, b: 2 }, { a: 1 })).toEqual(['b'])
  })

  it('数组与镜像列表按内容比较', () => {
    expect(registryDirtyKeys(
      { 'runner.mirrors': [{ from: 'a', to: 'b' }] },
      { 'runner.mirrors': [{ from: 'a', to: 'b' }] }
    )).toEqual([])
    expect(registryDirtyKeys(
      { 'runner.mirrors': [{ from: 'a', to: 'b' }] },
      { 'runner.mirrors': [{ from: 'a', to: 'c' }] }
    )).toEqual(['runner.mirrors'])
  })

  it('secret 只有待写入或待清除才算脏', () => {
    expect(registryDirtyKeys({}, {}, { s: { value: '', clear: false } })).toEqual([])
    expect(registryDirtyKeys({}, {}, { s: { value: 'new-value', clear: false } })).toEqual(['s'])
    expect(registryDirtyKeys({}, {}, { s: { value: '', clear: true } })).toEqual(['s'])
  })
})

describe('注册表保存载荷', () => {
  it('拆分为写入 values 与重置 reset', () => {
    expect(buildRegistryPayload({ a: 1, b: 2 }, { a: 3, c: 'x' })).toEqual({
      values: { a: 3, c: 'x' },
      reset: ['b']
    })
  })

  it('无改动时两个集合都为空', () => {
    expect(buildRegistryPayload({ a: 1 }, { a: 1 })).toEqual({ values: {}, reset: [] })
  })

  it('secret 新值写入 values，清除进入 reset', () => {
    expect(buildRegistryPayload({}, {}, {
      s: { value: 'plain-text', clear: false },
      t: { value: '', clear: true }
    })).toEqual({ values: { s: 'plain-text' }, reset: ['t'] })
  })
})

describe('注册表值格式化', () => {
  it('时长同时展示原值与可读单位', () => {
    expect(formatRegistryValue(field({ kind: 'duration' }), '1h30m0s')).toBe('1h30m0s（90 分钟）')
    expect(formatRegistryValue(field({ kind: 'duration' }), '24h0m0s')).toBe('24h0m0s（1 天）')
    expect(formatRegistryValue(field({ kind: 'duration' }), '7m30s')).toBe('7m30s（450 秒）')
  })

  it('布尔、列表、下拉与镜像列表', () => {
    expect(formatRegistryValue(field({ kind: 'bool' }), false)).toBe('关闭')
    expect(formatRegistryValue(field({ kind: 'bool' }), true)).toBe('开启')
    expect(formatRegistryValue(field({ kind: 'string_list' }), ['a', 'b'])).toBe('a，b')
    expect(formatRegistryValue(field({ kind: 'string_list' }), [])).toBe('空列表')
    expect(formatRegistryValue(field({
      kind: 'string',
      options: [{ value: 'missing', label: '缺失时拉取' }]
    }), 'missing')).toBe('缺失时拉取')
    expect(formatRegistryValue(field({ kind: 'mirror_list' }), [{ from: 'https://a/', to: 'https://b/' }]))
      .toBe('https://a/ → https://b/')
  })

  it('空值统一显示未设置', () => {
    expect(formatRegistryValue(field(), '')).toBe('未设置')
    expect(formatRegistryValue(field(), null)).toBe('未设置')
  })
})

describe('revision 冲突处理', () => {
  it('409 解析为冲突并携带后端最新 state', () => {
    const latest = state('new-revision', { a: 9 })
    const parsed = parseRegistryError({
      status: 409,
      data: { error: '配置已被其他会话修改，请刷新后重试', state: latest }
    })
    expect(parsed.kind).toBe('conflict')
    expect(parsed.message).toBe('配置已被其他会话修改，请刷新后重试')
    expect(parsed.state?.revision).toBe('new-revision')
    expect(parsed.state?.values).toEqual({ a: 9 })
  })

  it('409 没有合法 state 时仍标记冲突', () => {
    const parsed = parseRegistryError({ status: 409, data: { error: '冲突' } })
    expect(parsed.kind).toBe('conflict')
    expect(parsed.state).toBeUndefined()
  })

  it('400 解析为校验错误并优先使用后端中文信息', () => {
    expect(parseRegistryError({ status: 400, data: { error: 'queue.job_timeout: 必须大于 0' } })).toEqual({
      kind: 'validation',
      message: 'queue.job_timeout: 必须大于 0'
    })
  })

  it('其他错误回退到 message', () => {
    expect(parseRegistryError(new Error('网络错误'))).toEqual({ kind: 'unknown', message: '网络错误' })
    expect(parseRegistryError({ statusCode: 500 })).toEqual({ kind: 'unknown', message: '保存失败' })
  })

  it('state 形状校验拒绝缺字段的响应', () => {
    expect(isRegistryValuesState(state('abc'))).toBe(true)
    expect(isRegistryValuesState({ revision: 'abc' })).toBe(false)
    expect(isRegistryValuesState(null)).toBe(false)
  })
})

describe('secret 掩码', () => {
  it('只暴露是否已设置，绝不回显明文', () => {
    const secret = field({ secret: true })
    expect(formatRegistryValue(secret, 'super-secret-value')).toBe('已设置')
    expect(formatRegistryValue(secret, 'super-secret-value')).not.toContain('super')
    expect(formatRegistryValue(secret, '')).toBe('未设置')
  })

  it('状态与占位文案', () => {
    expect(secretSummary(true)).toBe('已设置')
    expect(secretSummary(false)).toBe('未设置')
    expect(secretSummary(true, true)).toBe('待更新')
    expect(secretPlaceholder(true)).toBe('已设置，留空保持不变')
    expect(secretPlaceholder(false)).toBe('未设置')
  })
})

describe('生效阶段徽章', () => {
  it('三种阶段各有中文标签', () => {
    expect(stageMeta('immediate').label).toBe('立即生效')
    expect(stageMeta('next_build').label).toBe('下次构建生效')
    expect(stageMeta('restart').label).toBe('重启后生效')
  })
})
