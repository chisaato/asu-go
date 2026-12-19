package queue

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/buildreq"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/runner"
	"github.com/chisaato/asu-go/internal/sources"
)

func intPtr(v int) *int { return &v }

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
	if _, err := database.DB.ExecContext(ctx,
		`INSERT INTO jobs(request_hash,source_id,version,target,profile,status,enqueued_at,request) VALUES(?,?,?,?,?,?,?,?)`,
		"hash", created.ID, "24.10.0", "x86/64", "generic", "queued", time.Now().UTC(), string(raw)); err != nil {
		t.Fatal(err)
	}
	q := &SQLite{
		SQLiteJobStore: &runner.SQLiteJobStore{DB: database.DB},
		Sources:        catalog,
		Options:        Options{DataDir: t.TempDir(), DefaultKernelSizeMB: 128},
	}
	job, err := q.job(ctx, "hash")
	if err != nil {
		t.Fatal(err)
	}
	if job.KernelSizeMB != 128 {
		t.Fatalf("KernelSizeMB = %d, 期望 128", job.KernelSizeMB)
	}
}
