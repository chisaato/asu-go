package settings

import (
	"context"
	"encoding/json"
	"fmt"
)

// 构建参数存放在 kv 表中；YAML 配置只在首次启动时播种，运行时以数据库为准。
const (
	DefaultRootfsSizeMBKey = "settings.default_rootfs_size_mb"
	DefaultKernelSizeMBKey = "settings.default_kernel_size_mb"
)

// BuildDefaults 一次读取默认 rootfs 与 Boot 分区大小，未设置的键返回 0。
func (s *Store) BuildDefaults(ctx context.Context) (rootfsMB, kernelMB int, err error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key,value FROM kv WHERE key IN (?,?)`, DefaultRootfsSizeMBKey, DefaultKernelSizeMBKey)
	if err != nil {
		return 0, 0, fmt.Errorf("读取构建参数: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return 0, 0, fmt.Errorf("读取构建参数: %w", err)
		}
		var value int
		if err := json.Unmarshal(raw, &value); err != nil {
			return 0, 0, fmt.Errorf("解析 %s: %w", key, err)
		}
		switch key {
		case DefaultRootfsSizeMBKey:
			rootfsMB = value
		case DefaultKernelSizeMBKey:
			kernelMB = value
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("读取构建参数: %w", err)
	}
	return rootfsMB, kernelMB, nil
}

// SetDefaultRootfsSizeMB 持久化默认 rootfs 分区大小，0 表示不覆盖请求。
func (s *Store) SetDefaultRootfsSizeMB(ctx context.Context, mb int) error {
	if mb < 0 {
		return fmt.Errorf("default_rootfs_size_mb 不得小于 0")
	}
	return s.setInt(ctx, DefaultRootfsSizeMBKey, mb)
}

// SetDefaultKernelSizeMB 持久化默认 Boot 分区大小，0 表示沿用 ImageBuilder 默认。
func (s *Store) SetDefaultKernelSizeMB(ctx context.Context, mb int) error {
	if mb < 0 {
		return fmt.Errorf("default_kernel_size_mb 不得小于 0")
	}
	return s.setInt(ctx, DefaultKernelSizeMBKey, mb)
}

func (s *Store) setInt(ctx context.Context, key string, value int) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("编码 %s: %w", key, err)
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		key, raw); err != nil {
		return fmt.Errorf("保存 %s: %w", key, err)
	}
	return nil
}

// EnsureBuildDefaults 在键不存在时用 YAML 配置播种，已有值保持不变。
// 非正值不播种：0 与“未设置”语义相同，播种后反而会让以后修改 YAML 永远不生效。
func (s *Store) EnsureBuildDefaults(ctx context.Context, rootfsMB, kernelMB int) error {
	for _, item := range []struct {
		key   string
		value int
	}{
		{DefaultRootfsSizeMBKey, rootfsMB},
		{DefaultKernelSizeMBKey, kernelMB},
	} {
		if item.value <= 0 {
			continue
		}
		raw, err := json.Marshal(item.value)
		if err != nil {
			return fmt.Errorf("编码 %s: %w", item.key, err)
		}
		if _, err := s.DB.ExecContext(ctx,
			`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING`,
			item.key, raw); err != nil {
			return fmt.Errorf("播种 %s: %w", item.key, err)
		}
	}
	return nil
}
