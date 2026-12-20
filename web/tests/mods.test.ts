import { describe, expect, it } from 'vitest'
import {
  buildModPreviewPayload,
  classifySkippedReason,
  countModEffects,
  createDefaultModPreviewForm,
  groupPreviewResults,
  normalizeKernelSizeMB,
  normalizeModEffects,
  normalizeModPreviewResponse,
  parsePackagesInput
} from '../app/utils/mods'

describe('packages 与数值解析', () => {
  it('解析数组和空白/逗号分隔的字符串并去重保序', () => {
    expect(parsePackagesInput([' base-files ', 'curl, htop', 'base-files', ''])).toEqual([
      'base-files',
      'curl',
      'htop'
    ])
    expect(parsePackagesInput('luci-ssl, curl  htop\ncurl')).toEqual([
      'luci-ssl',
      'curl',
      'htop'
    ])
    expect(parsePackagesInput(null)).toEqual([])
  })

  it('kernel_size_mb 归一化为非负整数', () => {
    expect(normalizeKernelSizeMB(undefined)).toBe(0)
    expect(normalizeKernelSizeMB(null)).toBe(0)
    expect(normalizeKernelSizeMB('')).toBe(0)
    expect(normalizeKernelSizeMB(-32)).toBe(0)
    expect(normalizeKernelSizeMB(128.9)).toBe(128)
    expect(normalizeKernelSizeMB(' 64 ')).toBe(64)
  })

  it('构建 dry run 请求载荷时裁剪空白并规范化列表', () => {
    const form = createDefaultModPreviewForm()
    form.distro = ' openwrt '
    form.version = ' 24.10.6 '
    form.target = ' x86/64 '
    form.profile = ' generic '
    form.packages = [' base-files ', 'curl', 'base-files']
    form.kernel_size_mb = undefined
    form.mods_disabled = [' image_formats ', '']

    expect(buildModPreviewPayload(form)).toEqual({
      distro: 'openwrt',
      version: '24.10.6',
      target: 'x86/64',
      profile: 'generic',
      packages: ['base-files', 'curl'],
      filesystem: 'squashfs',
      kernel_size_mb: 0,
      mods_disabled: ['image_formats']
    })
  })
})

describe('dry run 响应归一化与结果分组', () => {
  it('兼容 Go nil 切片序列化为 null 的情况', () => {
    const normalized = normalizeModPreviewResponse({
      applied: [
        {
          id: 'mirror_cache',
          name: '内嵌镜像缓存',
          effects: {
            mirrors: [{ from: 'https://downloads.openwrt.org/', to: 'http://asu-go:8965/mirror/downloads.openwrt.org/' }],
            config: null,
            script: null
          }
        }
      ],
      skipped: null,
      mirrors: null,
      config: null
    })

    expect(normalized.skipped).toEqual([])
    expect(normalized.mirrors).toEqual([])
    expect(normalized.config).toEqual([])
    expect(normalized.applied[0]?.effects).toEqual({
      mirrors: [{ from: 'https://downloads.openwrt.org/', to: 'http://asu-go:8965/mirror/downloads.openwrt.org/' }],
      config: [],
      script: []
    })
  })

  it('统计单条 Mod 效果数量并生成分组视图', () => {
    const preview = normalizeModPreviewResponse({
      applied: [
        {
          id: 'mirror_cache',
          name: '内嵌镜像缓存',
          effects: {
            mirrors: [{ from: 'https://a/', to: 'http://local/a/' }],
            config: [],
            script: ['echo ok', 'exit 0']
          }
        },
        {
          id: 'kernel_partsize',
          name: '内核分区大小',
          effects: { mirrors: [], config: [], script: [] }
        }
      ],
      skipped: [
        { id: 'image_formats', name: '只构建 sysupgrade 镜像', reason: '后台已禁用' },
        { id: 'repository_mirrors', name: '仓库镜像替换', reason: '请求方已退出' },
        { id: 'custom_mod', name: '特定机型规则', reason: '目标不匹配: x86/64' }
      ],
      mirrors: [{ from: 'https://a/', to: 'http://local/a/' }],
      config: [{ key: 'CONFIG_QCOW2_IMAGES', value: 'n' }]
    })

    const grouped = groupPreviewResults(preview)
    expect(grouped.appliedCount).toBe(2)
    expect(grouped.skippedCount).toBe(3)
    expect(grouped.mirrorCount).toBe(1)
    expect(grouped.configCount).toBe(1)
    expect(grouped.applied[0]?.counts).toEqual({ mirrors: 1, config: 0, script: 2, total: 3 })
    expect(grouped.applied[0]?.hasEffects).toBe(true)
    expect(grouped.applied[1]?.hasEffects).toBe(false)
    expect(grouped.skipped.map(item => item.reasonMeta)).toEqual([
      { label: '后台禁用', color: 'neutral' },
      { label: '请求方退出', color: 'warning' },
      { label: '条件不匹配', color: 'info' }
    ])
  })

  it('正确分类跳过原因与效果计数', () => {
    expect(classifySkippedReason('后台已禁用')).toEqual({ label: '后台禁用', color: 'neutral' })
    expect(classifySkippedReason('请求方已退出')).toEqual({ label: '请求方退出', color: 'warning' })
    expect(classifySkippedReason('发行版不匹配: openwrt')).toEqual({ label: '条件不匹配', color: 'info' })
    expect(countModEffects(normalizeModEffects(null))).toEqual({ mirrors: 0, config: 0, script: 0, total: 0 })
  })
})
