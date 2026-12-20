import { describe, expect, it } from 'vitest'
import {
  deletePath,
  diffPaths,
  extractFieldErrors,
  formatDuration,
  formatSettingValue,
  getPath,
  hasPath,
  normalizeMirrors,
  parseDuration,
  setPath,
  toGoDuration,
  validateBuildDefaults
} from '../app/utils/settings'
import type { OverlayField } from '../app/utils/settings'

describe('时长解析与格式化', () => {
  it.each([
    ['10m', 600_000],
    ['1h30m', 5_400_000],
    ['168h', 604_800_000],
    ['30s', 30_000],
    ['500ms', 500],
    ['7d', 604_800_000],
    ['1.5h', 5_400_000]
  ])('解析 %s', (input, ms) => {
    expect(parseDuration(input)).toBe(ms)
  })

  it.each(['', 'abc', '10', '1h junk', '-5m'])('拒绝非法时长 %s', (input) => {
    expect(parseDuration(input)).toBeNull()
  })

  it.each([
    [600_000, 10, 'm'],
    [5_400_000, 90, 'm'],
    [604_800_000, 7, 'd'],
    [30_000, 30, 's'],
    [500, 0.5, 's'],
    [3_600_000, 1, 'h']
  ])('把 %s ms 格式化为最合适的单位', (ms, amount, unit) => {
    expect(formatDuration(ms)).toEqual({ amount, unit })
  })

  it.each([
    [7, 'd', '168h'],
    [90, 'm', '1h30m'],
    [0.5, 's', '500ms'],
    [10, 'm', '10m'],
    [30, 's', '30s']
  ] as const)('把 %s %s 序列化为 Go duration', (amount, unit, expected) => {
    expect(toGoDuration(amount, unit)).toBe(expected)
  })

  it('解析与序列化可往返', () => {
    for (const input of ['10m', '1h30m', '168h', '30s', '500ms']) {
      const ms = parseDuration(input)!
      const { amount, unit } = formatDuration(ms)
      expect(parseDuration(toGoDuration(amount, unit))).toBe(ms)
    }
  })
})

describe('扁平点路径读写', () => {
  it('设置、读取与删除互不影响其他键', () => {
    const tree: Record<string, unknown> = {}
    setPath(tree, 'queue.job_timeout', '10m')
    setPath(tree, 'runner.mirrors', [{ from: 'a', to: 'b' }])
    expect(hasPath(tree, 'queue.job_timeout')).toBe(true)
    expect(getPath(tree, 'queue.job_timeout')).toBe('10m')
    expect(getPath(tree, 'queue.missing')).toBeUndefined()
    deletePath(tree, 'queue.job_timeout')
    expect(hasPath(tree, 'queue.job_timeout')).toBe(false)
    expect(hasPath(tree, 'runner.mirrors')).toBe(true)
  })
})

describe('稀疏覆盖 diff', () => {
  it('识别新增、改值与删除', () => {
    const saved = { 'queue.max_concurrent_builds': 2, 'cleaner.interval': '10m0s' }
    const draft = { 'queue.max_concurrent_builds': 4, 'runner.verbose': false }
    expect(diffPaths(saved, draft)).toEqual(['cleaner.interval', 'queue.max_concurrent_builds', 'runner.verbose'])
  })

  it('数组按内容比较', () => {
    expect(diffPaths({ 'runner.mirrors': [{ from: 'a', to: 'b' }] }, { 'runner.mirrors': [{ from: 'a', to: 'b' }] })).toEqual([])
    expect(diffPaths({ 'runner.mirrors': [{ from: 'a', to: 'b' }] }, { 'runner.mirrors': [{ from: 'a', to: 'c' }] })).toEqual(['runner.mirrors'])
  })
})

describe('错误提取', () => {
  it('读取字段级错误并保留整体错误', () => {
    const error = { data: { detail: '校验失败', errors: [{ path: 'queue.job_timeout', message: '必须大于 0' }] } }
    expect(extractFieldErrors(error)).toEqual({
      fields: { 'queue.job_timeout': '必须大于 0' },
      general: '校验失败'
    })
  })

  it('兼容对象形态的 errors', () => {
    const error = { data: { errors: { 'runtime.cpus': '不能为负' } }, message: '422' }
    expect(extractFieldErrors(error)).toEqual({ fields: { 'runtime.cpus': '不能为负' }, general: null })
  })

  it('没有结构化信息时回退到 detail 或 message', () => {
    expect(extractFieldErrors({ data: { detail: '保存失败' } })).toEqual({ fields: {}, general: '保存失败' })
    expect(extractFieldErrors({ message: '网络错误' })).toEqual({ fields: {}, general: '网络错误' })
    expect(extractFieldErrors('boom')).toEqual({ fields: {}, general: null })
  })
})

describe('镜像列表归一化', () => {
  it('兼容对象行与箭头字符串', () => {
    expect(normalizeMirrors([{ from: 'https://a/', to: 'https://b/' }, 'https://c/ -> https://d/'])).toEqual([
      { from: 'https://a/', to: 'https://b/' },
      { from: 'https://c/', to: 'https://d/' }
    ])
    expect(normalizeMirrors(null)).toEqual([])
  })

  it('兼容 Go 端 JSON 化后的 From/To 大写字段', () => {
    expect(normalizeMirrors([{ From: 'https://a/', To: 'https://b/' }])).toEqual([
      { from: 'https://a/', to: 'https://b/' }
    ])
  })
})

describe('构建参数校验', () => {
  const valid = { job_timeout: '30m', default_rootfs_size_mb: 1024, default_kernel_size_mb: 128 }

  it('合法输入没有错误', () => {
    expect(validateBuildDefaults(valid)).toEqual({})
    expect(validateBuildDefaults({ ...valid, default_rootfs_size_mb: 0, default_kernel_size_mb: 0 })).toEqual({})
  })

  it('拒绝非正时长与非整数/负数分区', () => {
    expect(validateBuildDefaults({ ...valid, job_timeout: '' }).job_timeout).toBeDefined()
    expect(validateBuildDefaults({ ...valid, job_timeout: '0s' }).job_timeout).toBeDefined()
    expect(validateBuildDefaults({ ...valid, default_rootfs_size_mb: -1 }).default_rootfs_size_mb).toBeDefined()
    expect(validateBuildDefaults({ ...valid, default_kernel_size_mb: 1.5 }).default_kernel_size_mb).toBeDefined()
  })

  it('rootfs 超过上限时报错', () => {
    expect(validateBuildDefaults(valid, 512).default_rootfs_size_mb).toBe('不得超过 512 MB')
    expect(validateBuildDefaults({ ...valid, default_rootfs_size_mb: 0 }, 512).default_rootfs_size_mb).toBeUndefined()
  })
})

describe('生效值展示', () => {
  const field = (patch: Partial<OverlayField>): OverlayField => ({
    path: 'x',
    label: 'X',
    description: '',
    type: 'string',
    ...patch
  })

  it('格式化布尔、时长、列表与下拉', () => {
    expect(formatSettingValue(field({ type: 'bool' }), true)).toBe('开启')
    expect(formatSettingValue(field({ type: 'duration' }), '1h30m')).toBe('1h30m（90 分钟）')
    expect(formatSettingValue(field({ type: 'string_list' }), ['a', 'b'])).toBe('a，b')
    expect(formatSettingValue(field({ type: 'select', options: [{ value: 'a', label: '甲' }] }), 'a')).toBe('甲')
    expect(formatSettingValue(field({}), '')).toBe('未设置')
  })
})
