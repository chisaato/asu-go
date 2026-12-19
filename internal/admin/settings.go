package admin

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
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

// RegisterConfigSettings 挂载 SQLite 配置覆盖片段的读写。
// 写入前用现有的配置解码器验证，避免把无效配置持久化后导致下次启动失败。
func RegisterConfigSettings(group *gin.RouterGroup, store *settings.Store, cfg *config.Config) {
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
		probe := *cfg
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
