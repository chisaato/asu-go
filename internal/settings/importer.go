package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

// ImportedAtKey 标记配置已导入过，存在时 Import 默认跳过（幂等）。
const ImportedAtKey = "settings.imported_at"

// ImportOptions 控制导入行为。
type ImportOptions struct {
	// Force 覆盖数据库中已有的键。
	Force bool
	// DryRun 只计算差异，不写库。
	DryRun bool
}

// ImportAction 是单个键的导入结果。
type ImportAction struct {
	Key    string `json:"key"`
	Action string `json:"action"` // imported / skipped / invalid
	Old    any    `json:"old,omitempty"`
	New    any    `json:"new,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// ImportReport 汇总一次导入；secret 字段只记录是否已设置，不携带原值。
type ImportReport struct {
	Imported []string       `json:"imported"`
	Skipped  []string       `json:"skipped"`
	Invalid  []ImportAction `json:"invalid"`
	Actions  []ImportAction `json:"actions"`
}

func (r *ImportReport) invalid(key, reason string) {
	action := ImportAction{Key: key, Action: "invalid", Reason: reason}
	r.Invalid = append(r.Invalid, action)
	r.Actions = append(r.Actions, action)
}

// Import 把扁平点路径的值写入 kv。values 由调用方按优先级合并。
func Import(ctx context.Context, database *sql.DB, values map[string]any, opts ImportOptions) (ImportReport, error) {
	report := ImportReport{Imported: []string{}, Skipped: []string{}, Invalid: []ImportAction{}, Actions: []ImportAction{}}
	defs := RegistryByKey()
	keys := orderedImportKeys(values)

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return report, fmt.Errorf("开始导入事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	markerAt, markerExists, err := importMarker(ctx, tx)
	if err != nil {
		return report, err
	}
	if markerExists && !opts.Force {
		for _, key := range keys {
			report.Skipped = append(report.Skipped, key)
			report.Actions = append(report.Actions, ImportAction{Key: key, Action: "skipped", Reason: "已导入过 settings.imported_at=" + markerAt + "，使用 --force 覆盖"})
		}
		return report, nil
	}

	for _, key := range keys {
		def, ok := defs[key]
		if !ok {
			report.invalid(key, "未注册的键")
			continue
		}
		value, err := Coerce(def.Kind, values[key])
		if err != nil {
			report.invalid(key, err.Error())
			continue
		}
		if err := ValidateValue(def, value); err != nil {
			report.invalid(key, err.Error())
			continue
		}
		old, exists, err := storedValue(ctx, tx, key)
		if err != nil {
			return report, err
		}
		if exists && !opts.Force {
			report.Skipped = append(report.Skipped, key)
			report.Actions = append(report.Actions, ImportAction{Key: key, Action: "skipped", Old: displayValue(def, old), Reason: "数据库中已有值，使用 --force 覆盖"})
			continue
		}
		if !opts.DryRun {
			raw, err := json.Marshal(storageValue(def, value))
			if err != nil {
				return report, fmt.Errorf("%s: 编码: %w", key, err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
				key, raw); err != nil {
				return report, fmt.Errorf("%s: 写入: %w", key, err)
			}
		}
		report.Imported = append(report.Imported, key)
		report.Actions = append(report.Actions, ImportAction{Key: key, Action: "imported", Old: displayValue(def, old), New: displayValue(def, value)})
	}

	if opts.DryRun {
		return report, nil
	}
	if !markerExists {
		raw, err := json.Marshal(time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return report, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING`,
			ImportedAtKey, raw); err != nil {
			return report, fmt.Errorf("写入导入标记: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return report, fmt.Errorf("提交导入: %w", err)
	}
	return report, nil
}

// orderedImportKeys 按注册表顺序返回待处理键，未注册的键排在最后。
func orderedImportKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, def := range Registry() {
		if _, ok := values[def.Key]; ok {
			keys = append(keys, def.Key)
			seen[def.Key] = true
		}
	}
	extra := make([]string, 0)
	for key := range values {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	return append(keys, extra...)
}

func importMarker(ctx context.Context, tx *sql.Tx) (string, bool, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT value FROM kv WHERE key=?`, ImportedAtKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("读取导入标记: %w", err)
	}
	var at string
	if err := json.Unmarshal(raw, &at); err != nil {
		at = string(raw)
	}
	return at, true, nil
}

func storedValue(ctx context.Context, tx *sql.Tx, key string) (any, bool, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT value FROM kv WHERE key=?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s: 读取旧值: %w", key, err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw), true, nil
	}
	return value, true, nil
}

// storageValue 保证 duration 以 Go duration 字符串入库，与其他读取方一致。
func storageValue(def Definition, value any) any {
	if def.Kind == KindDuration {
		return value.(time.Duration).String()
	}
	return value
}

// displayValue 对 secret 只暴露是否已设置。
func displayValue(def Definition, value any) any {
	if !def.Secret {
		return value
	}
	if value == nil || value == "" {
		return "<未设置>"
	}
	return "<已设置>"
}
