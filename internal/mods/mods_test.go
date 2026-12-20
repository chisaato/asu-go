package mods

import "testing"

func ids(plan Result) []string { return plan.IDs() }

func TestPlanMirrorOrder(t *testing.T) {
	plan := Plan(Input{
		Mirrors:            []Mirror{{From: "https://downloads.openwrt.org/", To: "https://mirror.example/openwrt/"}},
		MirrorCacheEnabled: true,
		MirrorCacheURL:     "http://asu-go:8965",
	}, Options{})
	mirrors := plan.Mirrors()
	if len(mirrors) != 5 {
		t.Fatalf("mirrors = %d, want 5", len(mirrors))
	}
	// 缓存规则必须排在中科大之类的用户镜像规则之前。
	if mirrors[0].To != "http://asu-go:8965/mirror/downloads.openwrt.org/" {
		t.Fatalf("first mirror = %+v, want cache rule", mirrors[0])
	}
	if mirrors[len(mirrors)-1].To != "https://mirror.example/openwrt/" {
		t.Fatalf("last mirror = %+v, want configured mirror", mirrors[len(mirrors)-1])
	}
}

func TestPlanMirrorCacheOff(t *testing.T) {
	plan := Plan(Input{Mirrors: []Mirror{{From: "https://a/", To: "https://b/"}}}, Options{})
	if got := len(plan.Mirrors()); got != 1 {
		t.Fatalf("mirrors = %d, want 1", got)
	}
	for _, applied := range plan.Applied {
		if applied.ID == "mirror_cache" && len(applied.Effects.Mirrors) != 0 {
			t.Fatal("缓存未启用却生成了规则")
		}
	}
}

func TestPlanConfigEdits(t *testing.T) {
	plan := Plan(Input{KernelSizeMB: 128}, Options{})
	edits := map[string]string{}
	for _, edit := range plan.ConfigEdits() {
		edits[edit.Key] = edit.Value
	}
	if edits["CONFIG_TARGET_KERNEL_PARTSIZE"] != "128" {
		t.Fatalf("kernel partsize = %q", edits["CONFIG_TARGET_KERNEL_PARTSIZE"])
	}
	for _, key := range imageFormatKeys {
		if edits[key] != "n" {
			t.Fatalf("%s = %q, want n", key, edits[key])
		}
	}
}

func TestPlanKernelSizeZero(t *testing.T) {
	plan := Plan(Input{}, Options{})
	for _, edit := range plan.ConfigEdits() {
		if edit.Key == "CONFIG_TARGET_KERNEL_PARTSIZE" {
			t.Fatal("未请求内核大小时不应改写配置")
		}
	}
}

func TestPlanEnableDisableAndOptOut(t *testing.T) {
	all := Plan(Input{Filesystem: "squashfs"}, Options{})
	if len(all.Skipped) != 0 {
		t.Fatalf("skipped = %+v", all.Skipped)
	}
	disabled := Plan(Input{Filesystem: "squashfs"}, Options{Enabled: map[string]bool{"image_formats": false}})
	if contains(ids(disabled), "image_formats") {
		t.Fatal("后台禁用后仍然应用")
	}
	optOut := Plan(Input{Filesystem: "squashfs"}, Options{Disabled: []string{"repository_mirrors"}})
	if contains(ids(optOut), "repository_mirrors") {
		t.Fatal("请求方退出后仍然应用")
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		name  string
		match Match
		in    Input
		want  bool
	}{
		{"空条件总是命中", Match{}, Input{}, true},
		{"目标命中", Match{Targets: []string{"x86/64"}}, Input{Target: "x86/64"}, true},
		{"目标不命中", Match{Targets: []string{"mediatek/filogic"}}, Input{Target: "x86/64"}, false},
		{"多目标任一命中", Match{Targets: []string{"a/b", "x86/64"}}, Input{Target: "x86/64"}, true},
		{"包命中", Match{Packages: []string{"luci"}}, Input{Packages: []string{"luci", "base-files"}}, true},
		{"包不命中", Match{Packages: []string{"luci"}}, Input{Packages: []string{"base-files"}}, false},
		{"带加号的包", Match{Packages: []string{"luci"}}, Input{Packages: []string{"+luci"}}, true},
		{"文件系统", Match{Filesystems: []string{"ext4"}}, Input{Filesystem: "squashfs"}, false},
		{"不同字段取交集", Match{Targets: []string{"x86/64"}, Packages: []string{"luci"}}, Input{Target: "x86/64"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := tc.match.Matches(tc.in)
			if got != tc.want {
				t.Fatalf("Matches = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMirrorCacheRuleList(t *testing.T) {
	rules := mirrorCacheRules("http://asu-go:8965")
	want := []Mirror{
		{"https://downloads.openwrt.org/", "http://asu-go:8965/mirror/downloads.openwrt.org/"},
		{"http://downloads.openwrt.org/", "http://asu-go:8965/mirror/downloads.openwrt.org/"},
		{"https://downloads.immortalwrt.org/", "http://asu-go:8965/mirror/downloads.immortalwrt.org/"},
		{"http://downloads.immortalwrt.org/", "http://asu-go:8965/mirror/downloads.immortalwrt.org/"},
	}
	if len(rules) != len(want) {
		t.Fatalf("rules = %d, want %d", len(rules), len(want))
	}
	for i := range want {
		if rules[i] != want[i] {
			t.Errorf("rule %d = %+v, want %+v", i, rules[i], want[i])
		}
	}
}

func TestRootfsFilesystemSelection(t *testing.T) {
	edits := func(fs string) map[string]string {
		out := map[string]string{}
		for _, edit := range Plan(Input{Filesystem: fs}, Options{}).ConfigEdits() {
			out[edit.Key] = edit.Value
		}
		return out
	}
	if got := edits("squashfs"); got["CONFIG_TARGET_ROOTFS_EXT4FS"] != "n" {
		t.Fatalf("squashfs 请求应关闭 ext4: %v", got)
	}
	if got := edits("ext4"); got["CONFIG_TARGET_ROOTFS_SQUASHFS"] != "n" {
		t.Fatalf("ext4 请求应关闭 squashfs: %v", got)
	}
	if got := edits(""); got["CONFIG_TARGET_ROOTFS_EXT4FS"] != "" || got["CONFIG_TARGET_ROOTFS_SQUASHFS"] != "" {
		t.Fatalf("未指定文件系统时不应关闭任何类型: %v", got)
	}
}

func TestParallelImagesMod(t *testing.T) {
	plan := Plan(Input{}, Options{})
	lines := plan.ScriptLines()
	if len(lines) != 1 {
		t.Fatalf("script lines = %v", lines)
	}
	serial := Plan(Input{}, Options{Enabled: map[string]bool{"parallel_images": false}})
	if len(serial.ScriptLines()) != 0 {
		t.Fatal("禁用后不应设置 image_jobs")
	}
}
