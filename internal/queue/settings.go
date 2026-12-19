package queue

import (
	"context"
	"time"

	"github.com/chisaato/asu-go/internal/buildreq"
	logging "github.com/chisaato/asu-go/internal/logcontext"
	"go.uber.org/zap"
)

// SettingsSnapshot 是 queue 与 cleaner 在运行期需要的动态配置。
//
// settings 包依赖 config，而 config 依赖本包（驱动注册表），因此这里不能直接
// 引用 settings.* 的类型；组装层负责把 *settings.Provider 适配为本接口。
type SettingsSnapshot struct {
	MaxConcurrentBuilds int
	MaxPendingJobs      int
	BuildTTL            time.Duration
	BuildUnversionedTTL time.Duration
	BuildDefaultsTTL    time.Duration
	BuildFailureTTL     time.Duration
	Limits              buildreq.Limits
	DefaultRootfsSizeMB int
	DefaultKernelSizeMB int
	Retention           time.Duration
	CleanerInterval     time.Duration
	CleanerOrphanGrace  time.Duration
	CacheMaxSizeGB      int64
}

// SettingsProvider 在运行期提供配置；每次调用都应读取最新值。
type SettingsProvider interface {
	Settings(ctx context.Context) (SettingsSnapshot, error)
}

// settings 读取一次动态配置。provider 未配置或失败时沿用构造时的静态值，
// 绝不让请求或构建因配置读取失败而中断。
func (q *SQLite) settings(ctx context.Context) SettingsSnapshot {
	snapshot := SettingsSnapshot{
		MaxConcurrentBuilds: q.Options.MaxConcurrentBuilds,
		MaxPendingJobs:      q.Options.MaxPendingJobs,
		BuildTTL:            q.Options.BuildTTL,
		BuildUnversionedTTL: q.Options.BuildUnversionedTTL,
		BuildDefaultsTTL:    q.Options.BuildDefaultsTTL,
		BuildFailureTTL:     q.Options.BuildFailureTTL,
		Limits:              q.Options.Limits,
		DefaultRootfsSizeMB: q.Options.DefaultRootfsSizeMB,
		DefaultKernelSizeMB: q.Options.DefaultKernelSizeMB,
		Retention:           q.Options.Retention,
	}
	if q.Options.Settings == nil {
		return snapshot
	}
	value, err := q.Options.Settings.Settings(ctx)
	if err != nil {
		logging.OrNop(q.Options.Logger).Warn("读取运行时配置失败，回退到启动配置", zap.String("component", "queue"), zap.Error(err))
		return snapshot
	}
	// 只有正值覆盖静态值：时长与并发数不允许为 0，0 表示适配器未提供。
	if value.MaxConcurrentBuilds > 0 {
		snapshot.MaxConcurrentBuilds = value.MaxConcurrentBuilds
	}
	if value.MaxPendingJobs > 0 {
		snapshot.MaxPendingJobs = value.MaxPendingJobs
	}
	if value.BuildTTL > 0 {
		snapshot.BuildTTL = value.BuildTTL
	}
	if value.BuildUnversionedTTL > 0 {
		snapshot.BuildUnversionedTTL = value.BuildUnversionedTTL
	}
	if value.BuildDefaultsTTL > 0 {
		snapshot.BuildDefaultsTTL = value.BuildDefaultsTTL
	}
	if value.BuildFailureTTL > 0 {
		snapshot.BuildFailureTTL = value.BuildFailureTTL
	}
	snapshot.Limits = value.Limits
	snapshot.DefaultRootfsSizeMB = value.DefaultRootfsSizeMB
	snapshot.DefaultKernelSizeMB = value.DefaultKernelSizeMB
	if value.Retention > 0 {
		snapshot.Retention = value.Retention
	}
	if value.CleanerInterval > 0 {
		snapshot.CleanerInterval = value.CleanerInterval
	}
	if value.CleanerOrphanGrace > 0 {
		snapshot.CleanerOrphanGrace = value.CleanerOrphanGrace
	}
	snapshot.CacheMaxSizeGB = value.CacheMaxSizeGB
	return snapshot
}
