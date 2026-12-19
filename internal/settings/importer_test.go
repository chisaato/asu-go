package settings

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func readKV(t *testing.T, store *Store, key string) (string, bool) {
	t.Helper()
	var raw []byte
	err := store.DB.QueryRow(`SELECT value FROM kv WHERE key=?`, key).Scan(&raw)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func TestImportWritesValuesAndMarker(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	values := map[string]any{
		"queue.max_concurrent_builds": 4,
		"cleaner.interval":            "15m",
		"admin.oidc.client_secret":    "s3cr3t",
	}
	report, err := Import(ctx, store.DB, values, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Imported) != 3 || len(report.Invalid) != 0 || len(report.Actions) != 3 {
		t.Fatalf("导入结果不符: %+v", report)
	}
	if raw, ok := readKV(t, store, "cleaner.interval"); !ok || raw != `"15m0s"` {
		t.Fatalf("duration 应以字符串入库: %q %v", raw, ok)
	}
	if raw, ok := readKV(t, store, "admin.oidc.client_secret"); !ok || raw != `"s3cr3t"` {
		t.Fatalf("secret 应入库: %q %v", raw, ok)
	}
	if _, ok := readKV(t, store, ImportedAtKey); !ok {
		t.Fatal("应写入导入标记")
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "s3cr3t") {
		t.Fatalf("报告不应包含 secret 原值: %s", encoded)
	}
}

func TestImportIsIdempotentUntilForced(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	if _, err := Import(ctx, store.DB, map[string]any{"queue.max_concurrent_builds": 4}, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	report, err := Import(ctx, store.DB, map[string]any{"queue.max_concurrent_builds": 9}, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Imported) != 0 || len(report.Skipped) != 1 {
		t.Fatalf("重复导入应为 no-op: %+v", report)
	}
	if raw, _ := readKV(t, store, "queue.max_concurrent_builds"); raw != `4` {
		t.Fatalf("重复导入不应改值: %q", raw)
	}

	forced, err := Import(ctx, store.DB, map[string]any{"queue.max_concurrent_builds": 9}, ImportOptions{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(forced.Imported) != 1 {
		t.Fatalf("--force 应覆盖: %+v", forced)
	}
	if raw, _ := readKV(t, store, "queue.max_concurrent_builds"); raw != `9` {
		t.Fatalf("--force 后应为 9: %q", raw)
	}
}

func TestImportSkipsExistingKeysWithoutForce(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	if _, err := store.DB.Exec(`INSERT INTO kv(key,value) VALUES(?,?)`, "queue.max_pending_jobs", []byte(`50`)); err != nil {
		t.Fatal(err)
	}
	report, err := Import(ctx, store.DB, map[string]any{"queue.max_pending_jobs": 80}, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Skipped) != 1 {
		t.Fatalf("已有值应跳过: %+v", report)
	}
	if raw, _ := readKV(t, store, "queue.max_pending_jobs"); raw != `50` {
		t.Fatalf("不应覆盖已有值: %q", raw)
	}
}

func TestImportDryRunWritesNothing(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	report, err := Import(ctx, store.DB, map[string]any{"queue.max_pending_jobs": 10}, ImportOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Imported) != 1 {
		t.Fatalf("dry-run 应给出差异: %+v", report)
	}
	if _, ok := readKV(t, store, "queue.max_pending_jobs"); ok {
		t.Fatal("dry-run 不应写值")
	}
	if _, ok := readKV(t, store, ImportedAtKey); ok {
		t.Fatal("dry-run 不应写标记")
	}
}

func TestImportReportsInvalidValues(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	values := map[string]any{
		"runtime.pull_policy":    "bogus",
		"diagnostics.max_kept":   -1,
		"queue.not_exist":        1,
		"queue.job_timeout":      "abc",
		"queue.max_pending_jobs": 10,
	}
	report, err := Import(ctx, store.DB, values, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Invalid) != 4 || len(report.Imported) != 1 {
		t.Fatalf("非法键应跳过: %+v", report)
	}
	for _, key := range []string{"runtime.pull_policy", "diagnostics.max_kept", "queue.not_exist", "queue.job_timeout"} {
		if _, ok := readKV(t, store, key); ok {
			t.Errorf("非法键不应写入: %s", key)
		}
	}
}
