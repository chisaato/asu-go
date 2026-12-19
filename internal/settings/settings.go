// Package settings 提供可在运行时调整的持久化设置。
//
// 设置存放在 SQLite 的 kv 表中（见 docs/data-model.md），由作为唯一数据库
// 所有者的 asu serve 进程读写。每次构建开始时都会重新读取，因此调整无需重启。
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// JobTimeoutKey 是构建超时在 kv 表中的键。
const JobTimeoutKey = "settings.job_timeout"

// Store 通过 kv 表读写运行时设置。
type Store struct {
	DB *sql.DB
}

// JobTimeout 返回持久化的构建超时。键不存在时返回 0，调用方回退到配置默认值。
func (s *Store) JobTimeout(ctx context.Context) (time.Duration, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM kv WHERE key=?`, JobTimeoutKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取 %s: %w", JobTimeoutKey, err)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("解析 %s: %w", JobTimeoutKey, err)
	}
	timeout, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("解析 %s: %w", JobTimeoutKey, err)
	}
	return timeout, nil
}

// SetJobTimeout 持久化构建超时。非正数直接拒绝，避免把构建永久挂起。
func (s *Store) SetJobTimeout(ctx context.Context, timeout time.Duration) error {
	if timeout <= 0 {
		return fmt.Errorf("job_timeout 必须为正数")
	}
	value, err := json.Marshal(timeout.String())
	if err != nil {
		return fmt.Errorf("编码 %s: %w", JobTimeoutKey, err)
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		JobTimeoutKey, value); err != nil {
		return fmt.Errorf("保存 %s: %w", JobTimeoutKey, err)
	}
	return nil
}

// EnsureJobTimeout 在键不存在时用给定默认值播种，已有值保持不变。
// 这样既保留 YAML 配置作为初始默认值，又让数据库中的值成为运行时的唯一来源。
func (s *Store) EnsureJobTimeout(ctx context.Context, fallback time.Duration) error {
	if fallback <= 0 {
		return nil
	}
	value, err := json.Marshal(fallback.String())
	if err != nil {
		return fmt.Errorf("编码 %s: %w", JobTimeoutKey, err)
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING`,
		JobTimeoutKey, value); err != nil {
		return fmt.Errorf("播种 %s: %w", JobTimeoutKey, err)
	}
	return nil
}
