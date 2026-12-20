package runner

import (
	"context"
	"time"

	logging "github.com/chisaato/asu-go/internal/logcontext"
	"go.uber.org/zap"
)

// SettingsSnapshot 是 Runner 与 Scavenger 在运行期需要的动态配置。
//
// settings 包依赖 config，而 config 依赖本包所在的依赖链，因此这里不能直接
// 引用 settings.* 的类型；组装层负责把 *settings.Provider 适配为本接口。
type SettingsSnapshot struct {
	Verbose            bool
	Mirrors            []Mirror
	MirrorCacheEnabled bool
	MirrorCacheURL     string
	ModsEnabled        map[string]bool
	CacheEnabled       bool
	JobTimeout         time.Duration
	RollingRecheck     time.Duration
	ScavengerInterval  time.Duration
	KeepContainerTTL   time.Duration
	MaxKept            int
}

// SettingsProvider 在运行期提供配置；每次调用都应读取最新值。
type SettingsProvider interface {
	Settings(ctx context.Context) (SettingsSnapshot, error)
}

// loadSettings 读取一次动态配置；provider 未配置或失败时沿用静态值。
func loadSettings(ctx context.Context, provider SettingsProvider, fallback SettingsSnapshot, logger *zap.Logger) SettingsSnapshot {
	if provider == nil {
		return fallback
	}
	value, err := provider.Settings(ctx)
	if err != nil {
		logging.OrNop(logger).Warn("读取运行时配置失败，回退到启动配置", zap.String("component", "runner"), zap.Error(err))
		return fallback
	}
	// 布尔值与列表信任 provider（false/空列表是合法值）；时长只在正值时覆盖。
	fallback.Verbose = value.Verbose
	fallback.Mirrors = value.Mirrors
	fallback.MirrorCacheEnabled = value.MirrorCacheEnabled
	fallback.MirrorCacheURL = value.MirrorCacheURL
	fallback.ModsEnabled = value.ModsEnabled
	fallback.CacheEnabled = value.CacheEnabled
	fallback.MaxKept = value.MaxKept
	if value.JobTimeout > 0 {
		fallback.JobTimeout = value.JobTimeout
	}
	if value.RollingRecheck > 0 {
		fallback.RollingRecheck = value.RollingRecheck
	}
	if value.ScavengerInterval > 0 {
		fallback.ScavengerInterval = value.ScavengerInterval
	}
	if value.KeepContainerTTL > 0 {
		fallback.KeepContainerTTL = value.KeepContainerTTL
	}
	return fallback
}
