package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
)

// 注册表设置 API：读取/修改运行期动态配置（kv 表），并提供启动期只读信息。
// 这些路由与旧的结构化覆盖接口并存，前端新设置页只用这一套。

var registrySectionTitles = map[string]string{
	"server":       "服务与跨域",
	"admin":        "管理认证",
	"queue":        "任务队列",
	"build":        "构建校验",
	"cleaner":      "清理",
	"runtime":      "运行时",
	"runner":       "构建执行",
	"mirror_cache": "镜像缓存",
	"mods":         "构建修改",
	"metadata":     "元数据",
	"diagnostics":  "诊断保留",
}

type registryField struct {
	Key         string            `json:"key"`
	Section     string            `json:"section"`
	Group       string            `json:"group,omitempty"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Kind        settings.Kind     `json:"kind"`
	Default     any               `json:"default"`
	Options     []settings.Option `json:"options,omitempty"`
	Min         *float64          `json:"min,omitempty"`
	Max         *float64          `json:"max,omitempty"`
	Unit        string            `json:"unit,omitempty"`
	Stage       settings.Stage    `json:"stage"`
	Secret      bool              `json:"secret"`
}

type registrySection struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Fields []registryField `json:"fields"`
}

type registrySchemaResponse struct {
	Sections []registrySection `json:"sections"`
}

type registryValuesResponse struct {
	Revision   string            `json:"revision"`
	Values     map[string]any    `json:"values"`
	Effective  map[string]any    `json:"effective"`
	Defaults   map[string]any    `json:"defaults"`
	SecretsSet map[string]bool   `json:"secrets_set"`
	Invalid    map[string]string `json:"invalid,omitempty"`
}

type registryWriteRequest struct {
	Values   map[string]any `json:"values"`
	Reset    []string       `json:"reset"`
	Revision string         `json:"revision"`
}

type startupEntry struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

func RegisterRegistrySettings(group *gin.RouterGroup, cfg *config.Config, provider *settings.Provider) {
	group.GET("/settings/registry/schema", func(c *gin.Context) {
		c.JSON(http.StatusOK, buildRegistrySchema())
	})
	group.GET("/settings/registry/values", func(c *gin.Context) {
		state, err := registryValues(c.Request.Context(), provider)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, state)
	})
	group.PUT("/settings/registry/values", func(c *gin.Context) {
		var request registryWriteRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的请求体"})
			return
		}
		current, err := registryValues(c.Request.Context(), provider)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if request.Revision != "" && request.Revision != current.Revision {
			c.JSON(http.StatusConflict, gin.H{"error": "配置已被其他会话修改，请刷新后重试", "state": current})
			return
		}
		if err := writeRegistryValues(c.Request.Context(), provider, request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		state, err := registryValues(c.Request.Context(), provider)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, state)
	})
	group.GET("/settings/registry/startup", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"entries": startupEntries(cfg),
			"note":    "以下配置在启动时读取，修改需编辑 YAML 配置文件并重启服务。",
		})
	})
}

func buildRegistrySchema() registrySchemaResponse {
	bySection := map[string][]registryField{}
	for _, def := range settings.Registry() {
		bySection[def.Section] = append(bySection[def.Section], registryField{
			Key: def.Key, Section: def.Section, Group: def.Group, Label: def.Label,
			Description: def.Description, Kind: def.Kind, Default: apiValue(def, def.Default),
			Options: def.Options, Min: def.Min, Max: def.Max, Unit: def.Unit,
			Stage: def.Stage, Secret: def.Secret,
		})
	}
	sections := make([]registrySection, 0, len(registrySectionTitles))
	seen := map[string]bool{}
	for _, def := range settings.Registry() {
		if seen[def.Section] {
			continue
		}
		seen[def.Section] = true
		title := registrySectionTitles[def.Section]
		if title == "" {
			title = def.Section
		}
		sections = append(sections, registrySection{ID: def.Section, Title: title, Fields: bySection[def.Section]})
	}
	return registrySchemaResponse{Sections: sections}
}

func registryValues(ctx context.Context, provider *settings.Provider) (registryValuesResponse, error) {
	stored, err := storedRegistryValues(ctx, provider)
	if err != nil {
		return registryValuesResponse{}, err
	}
	state := registryValuesResponse{
		Values:     map[string]any{},
		Effective:  map[string]any{},
		Defaults:   map[string]any{},
		SecretsSet: map[string]bool{},
		Invalid:    map[string]string{},
	}
	for _, def := range settings.Registry() {
		state.Defaults[def.Key] = apiValue(def, def.Default)
		raw, ok := stored[def.Key]
		if !ok {
			if !def.Secret {
				state.Effective[def.Key] = apiValue(def, def.Default)
			}
			continue
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			state.Invalid[def.Key] = "存储值无法解析"
			continue
		}
		value, err := settings.Coerce(def.Kind, decoded)
		if err != nil {
			state.Invalid[def.Key] = err.Error()
			continue
		}
		if err := settings.ValidateValue(def, value); err != nil {
			state.Invalid[def.Key] = err.Error()
			continue
		}
		if def.Secret {
			state.SecretsSet[def.Key] = value != ""
		} else {
			state.Values[def.Key] = apiValue(def, value)
			state.Effective[def.Key] = apiValue(def, value)
		}
	}
	state.Revision = registryRevision(stored)
	return state, nil
}

// storedRegistryValues 读取注册表键的原始存储值（JSON 字节）。
func storedRegistryValues(ctx context.Context, provider *settings.Provider) (map[string][]byte, error) {
	defs := settings.Registry()
	marks := make([]string, len(defs))
	args := make([]any, len(defs))
	for i, def := range defs {
		marks[i] = "?"
		args[i] = def.Key
	}
	rows, err := provider.DB.QueryContext(ctx, `SELECT key,value FROM kv WHERE key IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("读取动态设置: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := map[string][]byte{}
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("读取动态设置: %w", err)
		}
		stored[key] = raw
	}
	return stored, rows.Err()
}

func writeRegistryValues(ctx context.Context, provider *settings.Provider, request registryWriteRequest) error {
	byKey := map[string]settings.Definition{}
	for _, def := range settings.Registry() {
		byKey[def.Key] = def
	}
	if len(request.Values) == 0 && len(request.Reset) == 0 {
		return fmt.Errorf("没有需要保存的改动")
	}
	keys := make([]string, 0, len(request.Values))
	for key := range request.Values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	encoded := make(map[string][]byte, len(keys))
	for _, key := range keys {
		def, ok := byKey[key]
		if !ok {
			return fmt.Errorf("%s: 不是可动态调整的配置项", key)
		}
		value, err := settings.Coerce(def.Kind, request.Values[key])
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if err := settings.ValidateValue(def, value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		raw, err := json.Marshal(storageValue(def, value))
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		encoded[key] = raw
	}
	for _, key := range request.Reset {
		if _, ok := byKey[key]; !ok {
			return fmt.Errorf("%s: 不是可动态调整的配置项", key)
		}
	}
	tx, err := provider.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, key := range keys {
		if _, err := tx.ExecContext(ctx, `INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, encoded[key]); err != nil {
			return fmt.Errorf("%s: 写入失败: %w", key, err)
		}
	}
	for _, key := range request.Reset {
		if _, err := tx.ExecContext(ctx, `DELETE FROM kv WHERE key=?`, key); err != nil {
			return fmt.Errorf("%s: 重置失败: %w", key, err)
		}
	}
	return tx.Commit()
}

func registryRevision(stored map[string][]byte) string {
	keys := make([]string, 0, len(stored))
	for key := range stored {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hash := sha256.New()
	for _, key := range keys {
		_, _ = hash.Write([]byte(key))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write(stored[key])
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

func startupEntries(cfg *config.Config) []startupEntry {
	secret := "未设置"
	if cfg.Admin.SessionSecret != "" {
		secret = "已设置"
	}
	return []startupEntry{
		{Label: "监听地址", Value: cfg.Server.Listen},
		{Label: "数据目录", Value: cfg.DataDir},
		{Label: "运行时驱动", Value: cfg.Runtime.Driver},
		{Label: "运行时 Socket", Value: cfg.Runtime.Socket},
		{Label: "存储驱动", Value: cfg.Store.Driver},
		{Label: "统计驱动", Value: cfg.Stats.Driver},
		{Label: "日志级别", Value: cfg.Log.Level},
		{Label: "日志格式", Value: cfg.Log.Format},
		{Label: "会话签名密钥", Value: secret, Secret: true},
	}
}

// apiValue 把注册表值转换为前端可读的 JSON：时长用 Go duration 字符串。
func apiValue(def settings.Definition, value any) any {
	if value == nil {
		return nil
	}
	if def.Kind == settings.KindDuration {
		if duration, ok := value.(time.Duration); ok {
			return duration.String()
		}
	}
	return value
}

func storageValue(def settings.Definition, value any) any {
	if def.Kind == settings.KindDuration {
		return value.(time.Duration).String()
	}
	return value
}
