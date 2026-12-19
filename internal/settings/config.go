package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// ConfigKey 存放启动配置覆盖片段（部分 Config 的 YAML/JSON 文本）。
// 与 settings.job_timeout 不同，它只在服务启动时读取一次。
const ConfigKey = "config.overlay"

// Config 读取配置覆盖片段。ok=false 表示未设置。
func (s *Store) Config(ctx context.Context) (data []byte, ok bool, err error) {
	var raw []byte
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM kv WHERE key=?`, ConfigKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取 %s: %w", ConfigKey, err)
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, false, fmt.Errorf("解析 %s: %w", ConfigKey, err)
	}
	return []byte(text), true, nil
}

// DeleteConfig 删除配置覆盖片段；键不存在时不报错。
func (s *Store) DeleteConfig(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM kv WHERE key=?`, ConfigKey); err != nil {
		return fmt.Errorf("删除 %s: %w", ConfigKey, err)
	}
	return nil
}

// SetConfig 持久化配置覆盖片段，按 kv 表契约保存为 JSON 字符串。
func (s *Store) SetConfig(ctx context.Context, data []byte) error {
	value, err := json.Marshal(string(data))
	if err != nil {
		return fmt.Errorf("编码 %s: %w", ConfigKey, err)
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		ConfigKey, value); err != nil {
		return fmt.Errorf("保存 %s: %w", ConfigKey, err)
	}
	return nil
}
