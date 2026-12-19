package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"gopkg.in/yaml.v3"
)

func TestCollectExplicitPaths(t *testing.T) {
	raw := `
defaults: &defaults
  allow_defaults: true
  max_defaults_length: 100
server:
  cors: &cors
    public_origins: ["*"]
build:
  <<: *defaults
  max_custom_rootfs_size_mb: 512
mirror:
  sources: &sources
    - from: https://a/
      to: https://b/
  copy: *sources
`
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	collectExplicitPaths(doc.Content[0], nil, paths)
	for _, path := range []string{
		"defaults.allow_defaults",
		"defaults.max_defaults_length",
		"server.cors.public_origins",
		"build.allow_defaults",
		"build.max_defaults_length",
		"build.max_custom_rootfs_size_mb",
		"mirror.sources",
		"mirror.copy",
	} {
		if !paths[path] {
			t.Errorf("缺少显式路径 %s: %v", path, paths)
		}
	}
	if len(paths) != 8 {
		t.Errorf("路径数量不符: %v", paths)
	}
}

func TestConfigImportExport(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	withDB := func(fn func(*db.DB)) {
		t.Helper()
		database, err := db.Open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = database.Close() }()
		if err := database.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		fn(database)
	}

	// 旧数据源：overlay 与 job_timeout。
	withDB(func(database *db.DB) {
		store := &settings.Store{DB: database.DB}
		if err := store.SetConfig(ctx, []byte("queue:\n  max_pending_jobs: 77\n  max_concurrent_builds: 8\n")); err != nil {
			t.Fatal(err)
		}
		if err := store.SetJobTimeout(ctx, 25*time.Minute); err != nil {
			t.Fatal(err)
		}
	})

	yamlPath := filepath.Join(t.TempDir(), "asu.yaml")
	if err := os.WriteFile(yamlPath, []byte("server:\n  listen: \":9000\"\nqueue:\n  max_concurrent_builds: 4\nbuild:\n  allow_defaults: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := NewCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append(args, "--config", yamlPath, "--data-dir", dir))
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out.String())
		}
		return out.String()
	}

	// dry-run：overlay 与 job_timeout 的优先级都应体现，但不写库。
	dry := run("config", "import", "--dry-run")
	for _, want := range []string{"dry-run", "queue.max_concurrent_builds = （无） -> 8", "queue.job_timeout = （无） -> 25m0s"} {
		if !strings.Contains(dry, want) {
			t.Fatalf("dry-run 输出缺少 %q:\n%s", want, dry)
		}
	}
	withDB(func(database *db.DB) {
		if _, ok := readKV(t, database, settings.ImportedAtKey); ok {
			t.Fatal("dry-run 不应写导入标记")
		}
		if _, ok := readKV(t, database, "queue.max_pending_jobs"); ok {
			t.Fatal("dry-run 不应写值")
		}
	})

	if out := run("config", "import"); !strings.Contains(out, "汇总: 导入 4，跳过 0，非法 0") {
		t.Fatalf("导入汇总不符:\n%s", out)
	}
	withDB(func(database *db.DB) {
		for key, want := range map[string]string{
			"queue.max_concurrent_builds": `8`,
			"queue.max_pending_jobs":      `77`,
			"queue.job_timeout":           `"25m0s"`,
			"build.allow_defaults":        `true`,
		} {
			if raw, ok := readKV(t, database, key); !ok || raw != want {
				t.Errorf("%s = %q, 期望 %q", key, raw, want)
			}
		}
	})

	// 重复导入：marker 已存在，全部跳过且不改值。
	repeat := run("config", "import")
	if !strings.Contains(repeat, "跳过") || !strings.Contains(repeat, "汇总: 导入 0，跳过 4，非法 0") {
		t.Fatalf("重复导入应为 no-op:\n%s", repeat)
	}

	exported := run("config", "export")
	for _, want := range []string{"max_concurrent_builds: 8", "job_timeout: 25m0s", "client_secret: <未设置>"} {
		if !strings.Contains(exported, want) {
			t.Fatalf("导出缺少 %q:\n%s", want, exported)
		}
	}
}

func readKV(t *testing.T, database *db.DB, key string) (string, bool) {
	t.Helper()
	var raw []byte
	if err := database.QueryRow(`SELECT value FROM kv WHERE key=?`, key).Scan(&raw); err != nil {
		return "", false
	}
	return string(raw), true
}
