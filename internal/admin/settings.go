package admin

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

type SettingsResponse struct {
	Server  ServerSummary  `json:"server"`
	Storage StorageSummary `json:"storage"`
	Runner  RunnerSummary  `json:"runner"`
	Build   BuildSummary   `json:"build"`
	Version VersionSummary `json:"version"`
	Engine  *EngineInfo    `json:"engine,omitempty"`
}

type ServerSummary struct {
	Listen      string   `json:"listen"`
	CorsOrigins []string `json:"cors_origins"`
	LogLevel    string   `json:"log_level"`
	LogFormat   string   `json:"log_format"`
}

type StorageSummary struct {
	DataDir string            `json:"data_dir"`
	TTL     map[string]string `json:"ttl"`
	Driver  string            `json:"driver"`
}

type RunnerSummary struct {
	Concurrency  int    `json:"concurrency"`
	EngineType   string `json:"engine_type"`
	EngineSocket string `json:"engine_socket"`
	Network      string `json:"network"`
}

type BuildSummary struct {
	DefaultDistro string `json:"default_distro"`
}

type VersionSummary struct {
	Version   string `json:"version"`
	BuildTime string `json:"build_time"`
	GoVersion string `json:"go_version"`
}

// RegisterSettings 挂载只读配置摘要与引擎状态探测。
func RegisterSettings(group *gin.RouterGroup, cfg *config.Config, rt runtime.Runtime) {
	group.GET("/settings", func(c *gin.Context) {
		ctx := c.Request.Context()
		eng := probeEngineInfo(ctx, rt, cfg)

		goVer := "unknown"
		if bi, ok := debug.ReadBuildInfo(); ok {
			goVer = bi.GoVersion
		}

		res := SettingsResponse{
			Server: ServerSummary{
				Listen:      cfg.Server.Listen,
				CorsOrigins: cfg.Server.CORS.AdminOrigins,
				LogLevel:    cfg.Log.Level,
				LogFormat:   cfg.Log.Format,
			},
			Storage: StorageSummary{
				DataDir: cfg.DataDir,
				TTL: map[string]string{
					"defaults":    cfg.Queue.BuildDefaultsTTL.String(),
					"versioned":   cfg.Queue.BuildTTL.String(),
					"unversioned": cfg.Queue.BuildUnversionedTTL.String(),
					"failed":      cfg.Queue.BuildFailureTTL.String(),
					"purge_at":    cfg.Diagnostics.Retention.String(),
				},
				Driver: "sqlite",
			},
			Runner: RunnerSummary{
				Concurrency:  cfg.Queue.MaxConcurrentBuilds,
				EngineType:   cfg.Runtime.Driver,
				EngineSocket: cfg.Runtime.Socket,
				Network:      "bridge",
			},
			Build: BuildSummary{
				DefaultDistro: cfg.Server.DefaultDistro,
			},
			Version: VersionSummary{
				Version:   "v1.0.0",
				BuildTime: "2026-10-28",
				GoVersion: goVer,
			},
			Engine: &eng,
		}

		c.JSON(http.StatusOK, res)
	})

	group.POST("/engine/probe", func(c *gin.Context) {
		eng := probeEngineInfo(c.Request.Context(), rt, cfg)
		c.JSON(http.StatusOK, eng)
	})
}

// OverlayResponse 是结构化配置覆盖的状态，GET 与 PUT 共用。
type OverlayResponse struct {
	Configured bool            `json:"configured"`
	Values     map[string]any  `json:"values"`
	Effective  map[string]any  `json:"effective"`
	SecretsSet []string        `json:"secrets_set"`
	Schema     settings.Schema `json:"schema"`
}

// RegisterConfigSettings 挂载 SQLite 配置覆盖片段的读写。
// 写入前用现有的配置解码器验证，避免把无效配置持久化后导致下次启动失败。
func RegisterConfigSettings(group *gin.RouterGroup, store *settings.Store, cfg *config.Config) {
	schema := settings.DefaultSchema()

	group.GET("/settings/config", func(c *gin.Context) {
		raw, ok, err := store.Config(c.Request.Context())
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "读取配置覆盖失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"config": string(raw), "configured": ok})
	})

	group.PUT("/settings/config", func(c *gin.Context) {
		var req struct {
			Config string `json:"config" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "config 必须是配置片段文本"})
			return
		}
		probe, err := cloneConfig(cfg)
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "复制配置失败: " + err.Error()})
			return
		}
		if err := config.OverlayChecked(&probe, []byte(req.Config)); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
			return
		}
		if err := store.SetConfig(c.Request.Context(), []byte(req.Config)); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "保存配置覆盖失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"config": req.Config, "configured": true})
	})

	group.GET("/settings/overlay", func(c *gin.Context) {
		res, err := overlayState(c.Request.Context(), store, cfg, schema)
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "读取配置覆盖失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})

	group.PUT("/settings/overlay", func(c *gin.Context) {
		var req struct {
			Values map[string]any `json:"values"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.Values == nil {
			if err != nil {
				_ = c.Error(err)
			}
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "values 必须是字段路径到值的对象"})
			return
		}
		ctx := c.Request.Context()
		for path := range req.Values {
			field, ok := schemaField(schema, path)
			if !ok {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "未知配置字段 " + path})
				return
			}
			if field.ManagedBy != "" {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": fmt.Sprintf("%s 由 %s 管理，请使用 /admin/api/settings/job-timeout", path, field.ManagedBy)})
				return
			}
		}
		stored, err := storedOverlay(ctx, store)
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "读取配置覆盖失败: " + err.Error()})
			return
		}
		values := make(map[string]any, len(req.Values))
		for path, value := range req.Values {
			values[path] = value
		}
		// Secret 字段留空时保留旧覆盖中的值，避免每次保存都清掉密钥。
		for _, section := range schema.Sections {
			for _, field := range section.Fields {
				if !field.Secret {
					continue
				}
				if value, ok := values[field.Path]; ok && !emptyValue(value) {
					continue
				}
				if old, ok := settings.LookupPath(stored, field.Path); ok && !emptyValue(old) {
					values[field.Path] = old
				} else {
					delete(values, field.Path)
				}
			}
		}
		// null 等价于未设置，整体替换时直接移除。
		for path, value := range values {
			if value == nil {
				delete(values, path)
			}
		}
		data, err := settings.EncodeOverlay(nestValues(values))
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "编码配置覆盖失败: " + err.Error()})
			return
		}
		if len(bytes.TrimSpace(data)) > 0 {
			probe, err := cloneConfig(cfg)
			if err != nil {
				_ = c.Error(err)
				c.JSON(http.StatusInternalServerError, gin.H{"detail": "复制配置失败: " + err.Error()})
				return
			}
			if err := config.OverlayChecked(&probe, data); err != nil {
				_ = c.Error(err)
				c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
				return
			}
		}
		if err := store.SetConfig(ctx, data); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "保存配置覆盖失败: " + err.Error()})
			return
		}
		res, err := overlayState(ctx, store, cfg, schema)
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "读取配置覆盖失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})

	group.DELETE("/settings/overlay", func(c *gin.Context) {
		if err := store.DeleteConfig(c.Request.Context()); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "删除配置覆盖失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"configured": false})
	})
}

// cloneConfig 深拷贝配置用于叠加校验：yaml 解码会复用切片底层数组，
// 直接在浅拷贝上叠加可能改写运行中的配置。
func cloneConfig(cfg *config.Config) (config.Config, error) {
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return config.Config{}, fmt.Errorf("序列化配置: %w", err)
	}
	return config.Decode(bytes.NewReader(raw))
}

// overlayState 汇总已保存的稀疏覆盖、当前生效值与 schema。
func overlayState(ctx context.Context, store *settings.Store, cfg *config.Config, schema settings.Schema) (OverlayResponse, error) {
	raw, configured, err := store.Config(ctx)
	if err != nil {
		return OverlayResponse{}, err
	}
	stored := map[string]any{}
	if configured {
		if stored, err = settings.DecodeOverlay(raw); err != nil {
			return OverlayResponse{}, err
		}
	}
	res := OverlayResponse{
		Configured: configured,
		Values:     map[string]any{},
		SecretsSet: []string{},
		Schema:     schema,
	}
	for _, section := range schema.Sections {
		for _, field := range section.Fields {
			value, ok := settings.LookupPath(stored, field.Path)
			if !ok {
				continue
			}
			if field.Secret {
				if !emptyValue(value) {
					res.SecretsSet = append(res.SecretsSet, field.Path)
				}
				continue
			}
			res.Values[field.Path] = value
		}
	}
	if res.Effective, err = settings.EffectiveValues(*cfg, schema); err != nil {
		return OverlayResponse{}, err
	}
	return res, nil
}

// storedOverlay 读取已保存的覆盖，未设置或为空时返回空 map。
func storedOverlay(ctx context.Context, store *settings.Store) (map[string]any, error) {
	raw, ok, err := store.Config(ctx)
	if err != nil || !ok {
		return map[string]any{}, err
	}
	return settings.DecodeOverlay(raw)
}

// schemaField 按点路径查找 schema 字段。
func schemaField(schema settings.Schema, path string) (settings.Field, bool) {
	for _, section := range schema.Sections {
		for _, field := range section.Fields {
			if field.Path == path {
				return field, true
			}
		}
	}
	return settings.Field{}, false
}

// nestValues 把点路径到值的扁平 map 还原为嵌套 map，供 YAML 编码。
func nestValues(values map[string]any) map[string]any {
	root := map[string]any{}
	for path, value := range values {
		parts := strings.Split(path, ".")
		current := root
		for _, part := range parts[:len(parts)-1] {
			next, ok := current[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				current[part] = next
			}
			current = next
		}
		current[parts[len(parts)-1]] = value
	}
	return root
}

// emptyValue 判断 secret 字段是否视为未填写。
func emptyValue(value any) bool {
	if value == nil {
		return true
	}
	if text, ok := value.(string); ok {
		return text == ""
	}
	return false
}

// JobTimeoutResponse 描述当前生效的构建超时。
type JobTimeoutResponse struct {
	JobTimeout string `json:"job_timeout"`
	// Configured 为 false 表示数据库未设置，构建回退到 YAML 配置值。
	Configured bool `json:"configured"`
}

type jobTimeoutRequest struct {
	JobTimeout string `json:"job_timeout" binding:"required"`
}

// RegisterSettingsWrite 挂载运行时可调、持久化到 SQLite 的设置。
// 端点位于鉴权后的 adminGroup 下，仅管理员可读写。
func RegisterSettingsWrite(group *gin.RouterGroup, store *settings.Store, fallback time.Duration) {
	group.GET("/settings/job-timeout", func(c *gin.Context) {
		timeout, err := store.JobTimeout(c.Request.Context())
		if err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "读取构建超时失败: " + err.Error()})
			return
		}
		configured := timeout > 0
		if !configured {
			timeout = fallback
		}
		c.JSON(http.StatusOK, JobTimeoutResponse{JobTimeout: timeout.String(), Configured: configured})
	})

	group.PUT("/settings/job-timeout", func(c *gin.Context) {
		var req jobTimeoutRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "job_timeout 必须是 Go duration 字符串，如 15m"})
			return
		}
		timeout, err := time.ParseDuration(req.JobTimeout)
		if err != nil || timeout <= 0 {
			_ = c.Error(fmt.Errorf("invalid job_timeout %q: %w", req.JobTimeout, err))
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "job_timeout 必须是正数 Go duration，如 15m"})
			return
		}
		if err := store.SetJobTimeout(c.Request.Context(), timeout); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "保存构建超时失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, JobTimeoutResponse{JobTimeout: timeout.String(), Configured: true})
	})
}
