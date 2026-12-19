package metadata

import (
	"context"
	"time"

	logging "github.com/chisaato/asu-go/internal/logcontext"
	"go.uber.org/zap"
)

// SettingsValues 是元数据缓存与同步需要的动态配置。
type SettingsValues struct {
	RefreshInterval time.Duration
	CacheTTL        time.Duration
}

// SettingsProvider 在运行时提供元数据配置。
//
// settings 包依赖 config，config 依赖 queue，queue 依赖本包，因此这里不引用
// settings.* 类型；组装层负责把 *settings.Provider 适配为本接口。
type SettingsProvider interface {
	MetadataSettings(ctx context.Context) (SettingsValues, error)
}

// loadSettings 读取一次动态配置；未配置或失败时沿用静态值。
func loadSettings(ctx context.Context, provider SettingsProvider, fallback SettingsValues, logger *zap.Logger) SettingsValues {
	if provider == nil {
		return fallback
	}
	loaded, err := provider.MetadataSettings(ctx)
	if err != nil {
		logging.OrNop(logger).Warn("读取元数据运行时配置失败，回退到启动配置", zap.String("component", "metadata"), zap.Error(err))
		return fallback
	}
	// CacheTTL 为 0 是合法值（每次重新验证）；刷新间隔必须为正。
	fallback.CacheTTL = loaded.CacheTTL
	if loaded.RefreshInterval > 0 {
		fallback.RefreshInterval = loaded.RefreshInterval
	}
	return fallback
}
