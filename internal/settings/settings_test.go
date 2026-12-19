package settings

import (
	"context"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/db"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	database, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return &Store{DB: database.DB}
}

func TestJobTimeoutSetGet(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	got, err := store.JobTimeout(ctx)
	if err != nil || got != 0 {
		t.Fatalf("未设置时应返回 0: %v %v", got, err)
	}

	if err := store.SetJobTimeout(ctx, 15*time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err = store.JobTimeout(ctx)
	if err != nil || got != 15*time.Minute {
		t.Fatalf("期望 15m: %v %v", got, err)
	}
}

func TestEnsureJobTimeout(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	if err := store.EnsureJobTimeout(ctx, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureJobTimeout(ctx, 30*time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := store.JobTimeout(ctx)
	if err != nil || got != 10*time.Minute {
		t.Fatalf("播种不应覆盖已有值，期望 10m: %v %v", got, err)
	}
}

func TestSetJobTimeoutRejectsNonPositive(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	if err := store.SetJobTimeout(ctx, 0); err == nil {
		t.Fatal("0 应被拒绝")
	}
	if err := store.SetJobTimeout(ctx, -time.Second); err == nil {
		t.Fatal("负数应被拒绝")
	}
}
