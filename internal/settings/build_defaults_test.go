package settings

import (
	"context"
	"testing"
)

func TestBuildDefaultsSetGet(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	rootfs, kernel, err := store.BuildDefaults(ctx)
	if err != nil || rootfs != 0 || kernel != 0 {
		t.Fatalf("未设置时应为 0: %d %d %v", rootfs, kernel, err)
	}
	if err := store.SetDefaultRootfsSizeMB(ctx, 1024); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaultKernelSizeMB(ctx, 128); err != nil {
		t.Fatal(err)
	}
	rootfs, kernel, err = store.BuildDefaults(ctx)
	if err != nil || rootfs != 1024 || kernel != 128 {
		t.Fatalf("期望 1024/128: %d %d %v", rootfs, kernel, err)
	}
}

func TestEnsureBuildDefaultsKeepsExisting(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	if err := store.EnsureBuildDefaults(ctx, 512, 64); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureBuildDefaults(ctx, 1024, 128); err != nil {
		t.Fatal(err)
	}
	rootfs, kernel, err := store.BuildDefaults(ctx)
	if err != nil || rootfs != 512 || kernel != 64 {
		t.Fatalf("播种不应覆盖已有值: %d %d %v", rootfs, kernel, err)
	}
}

func TestSetBuildDefaultsRejectsNegative(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	if err := store.SetDefaultRootfsSizeMB(ctx, -1); err == nil {
		t.Fatal("负的 rootfs 大小应被拒绝")
	}
	if err := store.SetDefaultKernelSizeMB(ctx, -1); err == nil {
		t.Fatal("负的 Boot 大小应被拒绝")
	}
}
