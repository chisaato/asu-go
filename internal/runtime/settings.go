package runtime

import (
	"context"

	logging "github.com/chisaato/asu-go/internal/logcontext"
	"go.uber.org/zap"
)

// RuntimeValues 是创建容器与拉取镜像时需要的动态配置。
type RuntimeValues struct {
	MemoryLimit int64
	CPUs        float64
	PullPolicy  string
}

// SettingsProvider 在运行时提供资源限制与拉取策略。
//
// settings 包依赖 config，而 config 依赖本包，因此这里不引用 settings.* 类型；
// 组装层负责把 *settings.Provider 适配为本接口。
type SettingsProvider interface {
	RuntimeSettings(ctx context.Context) (RuntimeValues, error)
}

// runtimeValues 读取一次动态配置；未配置或失败时沿用 Options 静态值。
func (e *engine) runtimeValues(ctx context.Context) RuntimeValues {
	values := RuntimeValues{MemoryLimit: e.opts.MemoryLimit, CPUs: e.opts.CPUs, PullPolicy: e.opts.PullPolicy}
	if e.opts.Settings == nil {
		return values
	}
	loaded, err := e.opts.Settings.RuntimeSettings(ctx)
	if err != nil {
		logging.OrNop(e.opts.Logger).Warn("读取运行时配置失败，回退到启动配置", zap.String("component", "runtime"), zap.Error(err))
		return values
	}
	if loaded.MemoryLimit > 0 {
		values.MemoryLimit = loaded.MemoryLimit
	}
	if loaded.CPUs > 0 {
		values.CPUs = loaded.CPUs
	}
	if loaded.PullPolicy != "" {
		values.PullPolicy = loaded.PullPolicy
	}
	return values
}
