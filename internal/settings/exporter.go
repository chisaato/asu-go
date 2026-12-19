package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// Export 返回已设置的运行时值；secret 字段始终出现，只输出是否已设置。
func Export(ctx context.Context, database *sql.DB) (map[string]any, error) {
	rows, err := database.QueryContext(ctx, `SELECT key,value FROM kv`)
	if err != nil {
		return nil, fmt.Errorf("读取运行时配置: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := map[string][]byte{}
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("读取运行时配置: %w", err)
		}
		stored[key] = raw
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取运行时配置: %w", err)
	}

	values := map[string]any{}
	for _, def := range Registry() {
		raw, ok := stored[def.Key]
		if def.Secret {
			if ok {
				values[def.Key] = "<已设置>"
			} else {
				values[def.Key] = "<未设置>"
			}
			continue
		}
		if !ok {
			continue
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, fmt.Errorf("%s: 解析存储值: %w", def.Key, err)
		}
		value, err := Coerce(def.Kind, decoded)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", def.Key, err)
		}
		values[def.Key] = value
	}
	return values, nil
}
