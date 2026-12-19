package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/buildreq"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/runner"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/sources"
	"github.com/chisaato/asu-go/internal/stream"
)

func intPtr(v int) *int { return &v }

// fakeBuildDefaults 模拟运行时可调的构建参数。
type fakeBuildDefaults struct {
	rootfs, kernel int
	err            error
}

func (f fakeBuildDefaults) BuildDefaults(context.Context) (int, int, error) {
	return f.rootfs, f.kernel, f.err
}

func TestWithDefaultRootfsSize(t *testing.T) {
	explicit := 256
	for _, tc := range []struct {
		name      string
		request   buildreq.Request
		defaultMB int
		want      *int
	}{
		{"未指定时注入", buildreq.Request{}, 512, intPtr(512)},
		{"显式请求优先", buildreq.Request{RootfsSizeMB: &explicit}, 512, &explicit},
		{"默认值为 0 不注入", buildreq.Request{}, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := withDefaultRootfsSize(tc.request, tc.defaultMB).RootfsSizeMB
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Fatalf("rootfs_size_mb = %v, 期望 %v", got, tc.want)
			}
		})
	}
}

func TestJobCarriesDefaultKernelSize(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	catalog := sources.NewStore(database)
	source := sources.NewSource()
	source.Distribution = "openwrt"
	source.Version = "24.10.0"
	source.Branch = "24.10"
	source.Image = "docker.io/library/alpine"
	source.UpstreamURL = "https://example.com"
	source.TagTemplate = "latest"
	source.Targets = map[string]any{"x86/64": "x86_64"}
	created, err := catalog.Create(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	request := buildreq.NewRequest()
	request.Version = "24.10.0"
	request.Target = "x86/64"
	request.Profile = "generic"
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx,
		`INSERT INTO jobs(request_hash,source_id,version,target,profile,status,enqueued_at,request) VALUES(?,?,?,?,?,?,?,?)`,
		"hash", created.ID, "24.10.0", "x86/64", "generic", "queued", time.Now().UTC(), string(raw)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		options Options
		want    int
	}{
		{"未配置 provider 使用静态值", Options{DefaultKernelSizeMB: 128}, 128},
		{"provider 优先", Options{DefaultKernelSizeMB: 128, BuildDefaults: fakeBuildDefaults{kernel: 64}}, 64},
		{"provider 报错回退静态值", Options{DefaultKernelSizeMB: 128, BuildDefaults: fakeBuildDefaults{err: errors.New("boom")}}, 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.options.DataDir = t.TempDir()
			q := &SQLite{
				SQLiteJobStore: &runner.SQLiteJobStore{DB: database.DB},
				Sources:        catalog,
				Options:        tc.options,
			}
			job, err := q.job(ctx, "hash")
			if err != nil {
				t.Fatal(err)
			}
			if job.KernelSizeMB != tc.want {
				t.Fatalf("KernelSizeMB = %d, 期望 %d", job.KernelSizeMB, tc.want)
			}
		})
	}
}

// testMetadata 是 Submit 校验所需的最小元数据。
type testMetadata struct{}

func (testMetadata) Profile(_ context.Context, _, _, _, profile string) (map[string]any, error) {
	return map[string]any{"id": profile, "default_packages": []any{"base"}, "device_packages": []any{}}, nil
}
func (testMetadata) Targets(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"x86/64": "x86_64"}, nil
}
func (testMetadata) Packages(context.Context, string, string, string) (map[string]string, error) {
	return map[string]string{}, nil
}

// fakeQueueSettings 允许运行中修改返回值，证明每次调用都重新读取。
type fakeQueueSettings struct {
	mu    sync.Mutex
	value SettingsSnapshot
	err   error
	calls int
}

func (f *fakeQueueSettings) Settings(context.Context) (SettingsSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.value, f.err
}
func (f *fakeQueueSettings) set(value SettingsSnapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.value = value
}
func (f *fakeQueueSettings) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func createTestSource(t *testing.T, catalog *sources.Store) sources.Source {
	t.Helper()
	source := sources.NewSource()
	source.Distribution = "openwrt"
	source.Version = "24.10.0"
	source.Branch = "24.10"
	source.Image = "docker.io/library/alpine"
	source.UpstreamURL = "https://example.com"
	source.TagTemplate = "latest"
	source.Targets = map[string]any{"x86/64": "x86_64"}
	created, err := catalog.Create(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func newSettingsQueue(t *testing.T, provider SettingsProvider, options Options) *SQLite {
	t.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	catalog := sources.NewStore(database)
	createTestSource(t, catalog)
	options.DataDir = t.TempDir()
	hub, err := stream.NewHub(options.DataDir, 16)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hub.Close() })
	options.Settings = provider
	return NewSQLite(database.DB, catalog, testMetadata{}, &runner.Runner{Runtime: runtime.NewFake(), Hub: hub}, options)
}

func TestSubmitReadsDynamicSettings(t *testing.T) {
	ctx := context.Background()
	provider := &fakeQueueSettings{value: SettingsSnapshot{
		MaxConcurrentBuilds: 1,
		MaxPendingJobs:      5,
		BuildTTL:            time.Hour,
		BuildUnversionedTTL: 2 * time.Hour,
		BuildDefaultsTTL:    30 * time.Minute,
		BuildFailureTTL:     time.Hour,
		Limits:              buildreq.Limits{MaxDefaultsLength: 2048, MaxCustomRootfsSizeMB: 1024},
		DefaultRootfsSizeMB: 512,
		DefaultKernelSizeMB: 64,
		Retention:           24 * time.Hour,
	}}
	q := newSettingsQueue(t, provider, Options{MaxPendingJobs: 10, MaxConcurrentBuilds: 1, BuildTTL: time.Minute, BuildUnversionedTTL: time.Minute, BuildDefaultsTTL: time.Minute, BuildFailureTTL: time.Minute, Retention: time.Minute})

	request := buildreq.NewRequest()
	request.Version = "24.10.0"
	request.Target = "x86/64"
	request.Profile = "generic"
	resp, err := q.Submit(ctx, request, "")
	if err != nil || resp.Status != 202 {
		t.Fatalf("提交失败: %+v %v", resp, err)
	}
	hash := resp.Body["request_hash"].(string)
	stored, enqueued, expires := readJob(t, q, hash)
	if stored.RootfsSizeMB == nil || *stored.RootfsSizeMB != 512 {
		t.Fatalf("应注入 rootfs 默认值: %v", stored.RootfsSizeMB)
	}
	if ttl := expires.Sub(enqueued); ttl < 2*time.Hour-time.Minute || ttl > 2*time.Hour+time.Minute {
		t.Fatalf("TTL 应来自运行时配置 2h（无版本产物）: %v", ttl)
	}
	if job, err := q.job(ctx, hash); err != nil || job.KernelSizeMB != 64 {
		t.Fatalf("KernelSizeMB 应来自运行时配置: %d %v", job.KernelSizeMB, err)
	}

	// 同一对象在两次调用之间改配置，第二次立即生效。
	provider.set(SettingsSnapshot{
		MaxConcurrentBuilds: 1, MaxPendingJobs: 5,
		BuildTTL: 3 * time.Hour, BuildUnversionedTTL: 3 * time.Hour, BuildDefaultsTTL: 3 * time.Hour, BuildFailureTTL: 3 * time.Hour,
		Limits:              buildreq.Limits{MaxDefaultsLength: 2048, MaxCustomRootfsSizeMB: 100},
		DefaultRootfsSizeMB: 0,
		DefaultKernelSizeMB: 128,
		Retention:           24 * time.Hour,
	})
	request.VersionCode = "r2"
	resp, err = q.Submit(ctx, request, "")
	if err != nil || resp.Status != 202 {
		t.Fatalf("提交失败: %+v %v", resp, err)
	}
	hash = resp.Body["request_hash"].(string)
	stored, enqueued, expires = readJob(t, q, hash)
	if stored.RootfsSizeMB != nil {
		t.Fatalf("默认值为 0 时不应注入: %v", stored.RootfsSizeMB)
	}
	if ttl := expires.Sub(enqueued); ttl < 3*time.Hour-time.Minute || ttl > 3*time.Hour+time.Minute {
		t.Fatalf("TTL 应更新为 3h: %v", ttl)
	}
	if job, err := q.job(ctx, hash); err != nil || job.KernelSizeMB != 128 {
		t.Fatalf("KernelSizeMB 应更新: %d %v", job.KernelSizeMB, err)
	}

	// 限额也来自同一份运行时配置。
	request.VersionCode = "r3"
	tooLarge := 200
	request.RootfsSizeMB = &tooLarge
	resp, err = q.Submit(ctx, request, "")
	if err != nil || resp.Status != 422 {
		t.Fatalf("超过运行时上限应 422: %+v %v", resp, err)
	}

	// 排队上限。
	provider.set(SettingsSnapshot{MaxPendingJobs: 1, MaxConcurrentBuilds: 1, BuildTTL: time.Hour, BuildUnversionedTTL: time.Hour, BuildDefaultsTTL: time.Hour, BuildFailureTTL: time.Hour})
	request.VersionCode = "r4"
	request.RootfsSizeMB = nil
	resp, err = q.Submit(ctx, request, "")
	if err != nil || resp.Status != 529 {
		t.Fatalf("达到排队上限应 529: %+v %v", resp, err)
	}
	if provider.callCount() < 4 {
		t.Fatalf("每次提交都应读取配置: %d", provider.callCount())
	}
}

func TestSubmitFallsBackOnSettingsError(t *testing.T) {
	ctx := context.Background()
	provider := &fakeQueueSettings{err: errors.New("boom")}
	q := newSettingsQueue(t, provider, Options{
		MaxPendingJobs: 5, MaxConcurrentBuilds: 1,
		BuildTTL: time.Minute, BuildUnversionedTTL: time.Minute, BuildDefaultsTTL: time.Minute, BuildFailureTTL: time.Minute,
		Retention: time.Minute, DefaultRootfsSizeMB: 256,
	})
	request := buildreq.NewRequest()
	request.Version = "24.10.0"
	request.Target = "x86/64"
	request.Profile = "generic"
	resp, err := q.Submit(ctx, request, "")
	if err != nil || resp.Status != 202 {
		t.Fatalf("配置读取失败不应中断提交: %+v %v", resp, err)
	}
	stored, _, _ := readJob(t, q, resp.Body["request_hash"].(string))
	if stored.RootfsSizeMB == nil || *stored.RootfsSizeMB != 256 {
		t.Fatalf("应回退静态值: %v", stored.RootfsSizeMB)
	}
}

func readJob(t *testing.T, q *SQLite, hash string) (buildreq.Request, time.Time, time.Time) {
	t.Helper()
	var raw string
	var enqueued, expires time.Time
	if err := q.DB.QueryRow(`SELECT request, enqueued_at, expires_at FROM jobs WHERE request_hash=?`, hash).Scan(&raw, &enqueued, &expires); err != nil {
		t.Fatal(err)
	}
	var request buildreq.Request
	if err := json.Unmarshal([]byte(raw), &request); err != nil {
		t.Fatal(err)
	}
	return request, enqueued, expires
}

func TestRunConcurrencyReadsSettings(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider := &fakeQueueSettings{value: SettingsSnapshot{
		MaxConcurrentBuilds: 1, MaxPendingJobs: 10,
		BuildTTL: time.Hour, BuildUnversionedTTL: time.Hour, BuildDefaultsTTL: time.Hour, BuildFailureTTL: time.Hour,
		Retention: time.Hour,
	}}
	q := newSettingsQueue(t, provider, Options{MaxConcurrentBuilds: 1, MaxPendingJobs: 10, BuildTTL: time.Hour, BuildUnversionedTTL: time.Hour, BuildDefaultsTTL: time.Hour, BuildFailureTTL: time.Hour, Retention: time.Hour})
	q.settingsRecheck = 10 * time.Millisecond
	q.Runner.Runtime.(*runtime.Fake).Next = runtime.FakePlan{Delay: 2 * time.Second}

	for i := range 2 {
		request := buildreq.NewRequest()
		request.Version = "24.10.0"
		request.Target = "x86/64"
		request.Profile = "generic"
		request.VersionCode = fmt.Sprintf("r%d", i)
		if resp, err := q.Submit(ctx, request, ""); err != nil || resp.Status != 202 {
			t.Fatalf("提交失败: %+v %v", resp, err)
		}
	}

	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()
	waitRunning := func(want int) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			var running int
			if err := q.DB.QueryRow(`SELECT count(*) FROM jobs WHERE status='running'`).Scan(&running); err != nil {
				t.Fatal(err)
			}
			if running == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("等待 %d 个运行任务超时", want)
	}
	waitRunning(1)

	// 不重启，运行中的队列在下一轮读取到新的并发上限。
	provider.set(SettingsSnapshot{
		MaxConcurrentBuilds: 2, MaxPendingJobs: 10,
		BuildTTL: time.Hour, BuildUnversionedTTL: time.Hour, BuildDefaultsTTL: time.Hour, BuildFailureTTL: time.Hour,
		Retention: time.Hour,
	})
	waitRunning(2)

	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
