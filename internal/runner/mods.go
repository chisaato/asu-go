package runner

import "github.com/chisaato/asu-go/internal/mods"

// ModsInput 汇总评估 Mod 所需的输入。
func ModsInput(j Job) mods.Input {
	return mods.Input{
		Distribution:       j.Distribution,
		Version:            j.Version,
		Target:             j.Target,
		Profile:            j.Profile,
		Packages:           j.Packages,
		Filesystem:         j.Filesystem,
		KernelSizeMB:       j.KernelSizeMB,
		Mirrors:            j.Mirrors,
		MirrorCacheEnabled: j.MirrorCacheEnabled,
		MirrorCacheURL:     j.MirrorCacheURL,
	}
}

// ModsPlan 按当前任务与后台开关评估内置 Mod。
func (j Job) ModsPlan() mods.Result {
	return mods.Plan(ModsInput(j), mods.Options{Enabled: j.ModsEnabled, Disabled: j.ModsDisabled})
}
