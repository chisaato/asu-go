// Package mods 定义构建期的可插拔修改（Mod）与匹配策略。
//
// Mod 是由运维策略选择的、编译进二进制的固定修改集合；请求方只能按 ID 退出，
// 不能提交可执行内容。每个 Mod 声明匹配信号与产生的效果，效果由 runner 落到构建脚本。
package mods

import "strings"

// Mirror 是一条仓库前缀替换规则。
type Mirror struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Input 是评估 Mod 时可用的构建输入与运行环境事实。
type Input struct {
	Distribution string
	Version      string
	Target       string
	Profile      string
	Packages     []string
	Filesystem   string
	KernelSizeMB int

	// Mirrors 是后台配置的仓库镜像规则。
	Mirrors []Mirror
	// MirrorCacheEnabled / MirrorCacheURL 是内嵌镜像缓存的开关与已解析地址。
	MirrorCacheEnabled bool
	MirrorCacheURL     string
}

// Match 声明 Mod 的适用条件。同一字段内任一值命中即可，不同字段之间取交集；
// 空字段表示不限制。
type Match struct {
	Distros     []string
	Targets     []string
	Profiles    []string
	Packages    []string
	Filesystems []string
}

// Matches 返回是否命中以及一个可读原因。
func (m Match) Matches(in Input) (bool, string) {
	checks := []struct {
		name   string
		want   []string
		actual string
	}{
		{"发行版", m.Distros, in.Distribution},
		{"目标", m.Targets, in.Target},
		{"profile", m.Profiles, in.Profile},
		{"文件系统", m.Filesystems, in.Filesystem},
	}
	for _, check := range checks {
		if len(check.want) == 0 {
			continue
		}
		if !contains(check.want, check.actual) {
			return false, check.name + "不匹配: " + check.actual
		}
	}
	if len(m.Packages) > 0 && !anyPackage(in.Packages, m.Packages) {
		return false, "请求包中不包含所需软件包"
	}
	return true, "条件命中"
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func anyPackage(requested, wanted []string) bool {
	for _, pkg := range requested {
		name := strings.TrimPrefix(strings.TrimPrefix(pkg, "+"), "-")
		if contains(wanted, name) {
			return true
		}
	}
	return false
}

// ConfigEdit 是对 ImageBuilder .config 的一处键值修改。
type ConfigEdit struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Effects 是 Mod 产生的全部修改。
type Effects struct {
	Mirrors []Mirror
	Config  []ConfigEdit
	Script  []string
}

// Mod 是一个内置修改。
type Mod struct {
	ID          string
	Name        string
	Description string
	// Changes 是该 Mod 所做具体更改的简短说明，用于后台展示。
	Changes []string
	When    Match
	Effects func(Input) Effects
}

// Options 控制本次评估启用哪些 Mod。
type Options struct {
	// Enabled 是后台开关；缺失的 ID 视为启用。
	Enabled map[string]bool
	// Disabled 是请求方的退出列表。
	Disabled []string
}

// Applied 是一个命中并产生效果的 Mod。
type Applied struct {
	ID      string
	Name    string
	Effects Effects
}

// Skipped 是一个未应用的 Mod 及原因。
type Skipped struct {
	ID     string
	Name   string
	Reason string
}

// Result 是一次评估的完整结果。
type Result struct {
	Applied []Applied
	Skipped []Skipped
}

// Mirrors 按 Mod 顺序汇总镜像规则。
func (p Result) Mirrors() []Mirror {
	var out []Mirror
	for _, applied := range p.Applied {
		out = append(out, applied.Effects.Mirrors...)
	}
	return out
}

// ConfigEdits 按 Mod 顺序汇总 .config 修改。
func (p Result) ConfigEdits() []ConfigEdit {
	var out []ConfigEdit
	for _, applied := range p.Applied {
		out = append(out, applied.Effects.Config...)
	}
	return out
}

// ScriptLines 按 Mod 顺序汇总脚本片段。
func (p Result) ScriptLines() []string {
	var out []string
	for _, applied := range p.Applied {
		out = append(out, applied.Effects.Script...)
	}
	return out
}

// IDs 返回已应用 Mod 的 ID，用于构建日志与记录。
func (p Result) IDs() []string {
	out := make([]string, 0, len(p.Applied))
	for _, applied := range p.Applied {
		out = append(out, applied.ID)
	}
	return out
}
