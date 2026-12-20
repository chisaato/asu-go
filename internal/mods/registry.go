package mods

import (
	"strconv"

	"github.com/chisaato/asu-go/internal/mirrorcache"
)

// mirrorCacheRules 生成已知上游主机的缓存重写规则。
func mirrorCacheRules(base string) []Mirror {
	hosts := mirrorcache.UpstreamHosts()
	rules := make([]Mirror, 0, 2*len(hosts))
	for _, host := range hosts {
		for _, scheme := range []string{"https", "http"} {
			rules = append(rules, Mirror{
				From: scheme + "://" + host + "/",
				To:   base + "/mirror/" + host + "/",
			})
		}
	}
	return rules
}

// imageFormatKeys 是 ASU 不交付的镜像格式；image 子 make 会 unset MAKEFLAGS，
// 命令行变量传不进去，只能改 .config。
var imageFormatKeys = []string{"CONFIG_QCOW2_IMAGES", "CONFIG_VDI_IMAGES", "CONFIG_VMDK_IMAGES", "CONFIG_VHDX_IMAGES", "CONFIG_ISO_IMAGES"}

// Registry 返回内置 Mod，顺序即效果顺序。
func Registry() []Mod {
	return []Mod{
		{
			ID:          "mirror_cache",
			Name:        "内嵌镜像缓存",
			Description: "启用后把官方仓库前缀重写到本服务的镜像缓存，优先于仓库镜像规则。",
			Changes: []string{
				"把 downloads.openwrt.org / downloads.immortalwrt.org 的 https 与 http 前缀重写到内嵌缓存",
				"缓存地址取 mirror_cache.url，留空时自动推断",
			},
			Effects: func(in Input) Effects {
				if !in.MirrorCacheEnabled || in.MirrorCacheURL == "" {
					return Effects{}
				}
				return Effects{Mirrors: mirrorCacheRules(in.MirrorCacheURL)}
			},
		},
		{
			ID:          "repository_mirrors",
			Name:        "仓库镜像替换",
			Description: "按后台配置的仓库镜像规则替换上游仓库地址。",
			Changes:     []string{"在 repositories / repositories.conf 中按顺序替换后台“仓库镜像”规则"},
			Effects: func(in Input) Effects {
				return Effects{Mirrors: in.Mirrors}
			},
		},
		{
			ID:          "image_formats",
			Name:        "只构建 sysupgrade 镜像",
			Description: "关闭虚拟机与 ISO 镜像格式，只保留 sysupgrade 使用的 .img(.gz)。",
			Changes:     []string{"在 .config 中关闭 CONFIG_QCOW2_IMAGES、CONFIG_VDI_IMAGES、CONFIG_VMDK_IMAGES、CONFIG_VHDX_IMAGES、CONFIG_ISO_IMAGES"},
			Effects: func(Input) Effects {
				edits := make([]ConfigEdit, 0, len(imageFormatKeys))
				for _, key := range imageFormatKeys {
					edits = append(edits, ConfigEdit{Key: key, Value: "n"})
				}
				return Effects{Config: edits}
			},
		},
		{
			ID:          "parallel_images",
			Name:        "并行构建镜像",
			Description: "以 make -j 并行组装与压缩各个镜像目标，上限 8 控制内存峰值。",
			Changes:     []string{"make image 使用 -j（取 nproc 与 8 的较小值）"},
			Effects: func(Input) Effects {
				return Effects{Script: []string{`image_jobs=$(nproc); [ "$image_jobs" -le 8 ] || image_jobs=8`}}
			},
		},
		{
			ID:          "rootfs_filesystem",
			Name:        "只构建请求的文件系统",
			Description: "按请求的 filesystem 关闭另一种 rootfs 类型，减少镜像组装与压缩时间。",
			Changes:     []string{"请求 squashfs 时关闭 CONFIG_TARGET_ROOTFS_EXT4FS，请求 ext4 时关闭 CONFIG_TARGET_ROOTFS_SQUASHFS"},
			When:        Match{Filesystems: []string{"squashfs", "ext4"}},
			Effects: func(in Input) Effects {
				switch in.Filesystem {
				case "squashfs":
					return Effects{Config: []ConfigEdit{{Key: "CONFIG_TARGET_ROOTFS_EXT4FS", Value: "n"}}}
				case "ext4":
					return Effects{Config: []ConfigEdit{{Key: "CONFIG_TARGET_ROOTFS_SQUASHFS", Value: "n"}}}
				}
				return Effects{}
			},
		},
		{
			ID:          "kernel_partsize",
			Name:        "内核分区大小",
			Description: "请求指定内核分区大小时改写 ImageBuilder 配置。",
			Changes:     []string{"在 .config 中把 CONFIG_TARGET_KERNEL_PARTSIZE 设为请求的内核分区大小（MB）"},
			Effects: func(in Input) Effects {
				if in.KernelSizeMB <= 0 {
					return Effects{}
				}
				return Effects{Config: []ConfigEdit{{Key: "CONFIG_TARGET_KERNEL_PARTSIZE", Value: strconv.Itoa(in.KernelSizeMB)}}}
			},
		},
	}
}

// Plan 按注册表顺序评估全部 Mod。
func Plan(in Input, opts Options) Result {
	disabled := map[string]bool{}
	for _, id := range opts.Disabled {
		disabled[id] = true
	}
	plan := Result{
		Applied: []Applied{},
		Skipped: []Skipped{},
	}
	for _, mod := range Registry() {
		if disabled[mod.ID] {
			plan.Skipped = append(plan.Skipped, Skipped{ID: mod.ID, Name: mod.Name, Reason: "请求方已退出"})
			continue
		}
		if enabled, ok := opts.Enabled[mod.ID]; ok && !enabled {
			plan.Skipped = append(plan.Skipped, Skipped{ID: mod.ID, Name: mod.Name, Reason: "后台已禁用"})
			continue
		}
		matched, reason := mod.When.Matches(in)
		if !matched {
			plan.Skipped = append(plan.Skipped, Skipped{ID: mod.ID, Name: mod.Name, Reason: reason})
			continue
		}
		plan.Applied = append(plan.Applied, Applied{ID: mod.ID, Name: mod.Name, Effects: mod.Effects(in)})
	}
	return plan
}
