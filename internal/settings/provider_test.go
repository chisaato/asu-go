package settings

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/config"
)

func TestProviderDefaults(t *testing.T) {
	p := NewProvider(testStore(t).DB)
	ctx := context.Background()

	server, err := p.Server(ctx)
	if err != nil || server.DefaultDistro != "openwrt" || !reflect.DeepEqual(server.PublicOrigins, []string{"*"}) || len(server.AdminOrigins) != 0 {
		t.Fatalf("server 默认值不符: %+v %v", server, err)
	}
	admin, err := p.Admin(ctx)
	if err != nil || admin.SessionTTL != 24*time.Hour || admin.OIDC.ButtonText != "使用 SSO 登录" || !reflect.DeepEqual(admin.OIDC.Scopes, []string{"openid", "profile", "email"}) {
		t.Fatalf("admin 默认值不符: %+v %v", admin, err)
	}
	queue, err := p.Queue(ctx)
	if err != nil || queue.MaxConcurrentBuilds != 2 || queue.MaxPendingJobs != 200 || queue.JobTimeout != 10*time.Minute {
		t.Fatalf("queue 默认值不符: %+v %v", queue, err)
	}
	build, err := p.Build(ctx)
	if err != nil || build.MaxCustomRootfsSizeMB != 1024 || build.DefaultRootfsSizeMB != 0 || build.DefaultKernelSizeMB != 0 {
		t.Fatalf("build 默认值不符: %+v %v", build, err)
	}
	cleaner, err := p.Cleaner(ctx)
	if err != nil || cleaner.Interval != 10*time.Minute || cleaner.OrphanGrace != time.Hour {
		t.Fatalf("cleaner 默认值不符: %+v %v", cleaner, err)
	}
	rt, err := p.Runtime(ctx)
	if err != nil || rt.PullPolicy != "missing" || rt.CPUs != 0 || rt.MemoryLimit != 0 {
		t.Fatalf("runtime 默认值不符: %+v %v", rt, err)
	}
	runner, err := p.Runner(ctx)
	if err != nil || !runner.Verbose || !runner.Cache.Enabled || runner.Cache.MaxSizeGB != 20 || len(runner.Mirrors) != 0 {
		t.Fatalf("runner 默认值不符: %+v %v", runner, err)
	}
	metadata, err := p.Metadata(ctx)
	if err != nil || metadata.RefreshInterval != time.Hour || metadata.CacheTTL != time.Hour {
		t.Fatalf("metadata 默认值不符: %+v %v", metadata, err)
	}
	diagnostics, err := p.Diagnostics(ctx)
	if err != nil || diagnostics.Retention != 7*24*time.Hour || diagnostics.MaxKept != 3 {
		t.Fatalf("diagnostics 默认值不符: %+v %v", diagnostics, err)
	}
}

func TestProviderReadsStoredValues(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	for key, raw := range map[string]string{
		"queue.max_concurrent_builds": `7`,
		"cleaner.interval":            `"5m"`,
		"runtime.cpus":                `1.5`,
		"runner.mirrors":              `[{"from":"https://a/","to":"https://b/"}]`,
		"admin.oidc.client_secret":    `"shh"`,
		"metadata.cache_ttl":          `"30m"`,
	} {
		if _, err := store.DB.ExecContext(ctx, `INSERT INTO kv(key,value) VALUES(?,?)`, key, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	p := NewProvider(store.DB)

	queue, err := p.Queue(ctx)
	if err != nil || queue.MaxConcurrentBuilds != 7 || queue.MaxPendingJobs != 200 {
		t.Fatalf("queue 覆盖值不符: %+v %v", queue, err)
	}
	cleaner, err := p.Cleaner(ctx)
	if err != nil || cleaner.Interval != 5*time.Minute || cleaner.OrphanGrace != time.Hour {
		t.Fatalf("cleaner 覆盖值不符: %+v %v", cleaner, err)
	}
	rt, err := p.Runtime(ctx)
	if err != nil || rt.CPUs != 1.5 {
		t.Fatalf("runtime 覆盖值不符: %+v %v", rt, err)
	}
	runner, err := p.Runner(ctx)
	if err != nil || !reflect.DeepEqual(runner.Mirrors, []config.Mirror{{From: "https://a/", To: "https://b/"}}) {
		t.Fatalf("runner 覆盖值不符: %+v %v", runner, err)
	}
	admin, err := p.Admin(ctx)
	if err != nil || admin.OIDC.ClientSecret != "shh" {
		t.Fatalf("admin 覆盖值不符: %+v %v", admin, err)
	}
	metadata, err := p.Metadata(ctx)
	if err != nil || metadata.CacheTTL != 30*time.Minute || metadata.RefreshInterval != time.Hour {
		t.Fatalf("metadata 覆盖值不符: %+v %v", metadata, err)
	}
}

func TestProviderRejectsInvalidStoredValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
		raw  string
		read func(*Provider) error
	}{
		{"时长解析失败", "queue.job_timeout", `"abc"`, func(p *Provider) error { _, err := p.Queue(context.Background()); return err }},
		{"数值越界", "diagnostics.max_kept", `-1`, func(p *Provider) error { _, err := p.Diagnostics(context.Background()); return err }},
		{"枚举非法", "runtime.pull_policy", `"bogus"`, func(p *Provider) error { _, err := p.Runtime(context.Background()); return err }},
		{"类型不符", "runner.mirrors", `"nope"`, func(p *Provider) error { _, err := p.Runner(context.Background()); return err }},
		{"JSON 损坏", "build.allow_defaults", `{`, func(p *Provider) error { _, err := p.Build(context.Background()); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := testStore(t)
			if _, err := store.DB.Exec(`INSERT INTO kv(key,value) VALUES(?,?)`, tc.key, []byte(tc.raw)); err != nil {
				t.Fatal(err)
			}
			err := tc.read(NewProvider(store.DB))
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("错误应带键名 %s: %v", tc.key, err)
			}
		})
	}
}
