package cli

import (
	"context"

	"github.com/chisaato/asu-go/internal/buildreq"
	"github.com/chisaato/asu-go/internal/metadata"
	"github.com/chisaato/asu-go/internal/mirrorcache"
	"github.com/chisaato/asu-go/internal/queue"
	"github.com/chisaato/asu-go/internal/runner"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/settings"
	"go.uber.org/zap"
)

// 以下适配器把 settings.Provider 的域方法映射为各包的窄接口。
// 各包不能直接 import settings（会与 config 形成导入环），所以由组装层转换。

type queueSettings struct{ provider *settings.Provider }

func (a queueSettings) Settings(ctx context.Context) (queue.SettingsSnapshot, error) {
	q, err := a.provider.Queue(ctx)
	if err != nil {
		return queue.SettingsSnapshot{}, err
	}
	b, err := a.provider.Build(ctx)
	if err != nil {
		return queue.SettingsSnapshot{}, err
	}
	c, err := a.provider.Cleaner(ctx)
	if err != nil {
		return queue.SettingsSnapshot{}, err
	}
	d, err := a.provider.Diagnostics(ctx)
	if err != nil {
		return queue.SettingsSnapshot{}, err
	}
	r, err := a.provider.Runner(ctx)
	if err != nil {
		return queue.SettingsSnapshot{}, err
	}
	return queue.SettingsSnapshot{
		MaxConcurrentBuilds: q.MaxConcurrentBuilds,
		MaxPendingJobs:      q.MaxPendingJobs,
		BuildTTL:            q.BuildTTL,
		BuildUnversionedTTL: q.BuildUnversionedTTL,
		BuildDefaultsTTL:    q.BuildDefaultsTTL,
		BuildFailureTTL:     q.BuildFailureTTL,
		Limits: buildreq.Limits{
			AllowDefaults:         b.AllowDefaults,
			MaxDefaultsLength:     b.MaxDefaultsLength,
			MaxCustomRootfsSizeMB: b.MaxCustomRootfsSizeMB,
			RepositoryAllowList:   b.RepositoryAllowList,
		},
		DefaultRootfsSizeMB: b.DefaultRootfsSizeMB,
		DefaultKernelSizeMB: b.DefaultKernelSizeMB,
		Retention:           d.Retention,
		CleanerInterval:     c.Interval,
		CleanerOrphanGrace:  c.OrphanGrace,
		CacheMaxSizeGB:      r.Cache.MaxSizeGB,
	}, nil
}

type runnerSettings struct {
	provider *settings.Provider
	listen   string
	logger   *zap.Logger
}

func (a runnerSettings) Settings(ctx context.Context) (runner.SettingsSnapshot, error) {
	r, err := a.provider.Runner(ctx)
	if err != nil {
		return runner.SettingsSnapshot{}, err
	}
	rt, err := a.provider.Runtime(ctx)
	if err != nil {
		return runner.SettingsSnapshot{}, err
	}
	d, err := a.provider.Diagnostics(ctx)
	if err != nil {
		return runner.SettingsSnapshot{}, err
	}
	q, err := a.provider.Queue(ctx)
	if err != nil {
		return runner.SettingsSnapshot{}, err
	}
	mirrors := make([]runner.Mirror, 0, len(r.Mirrors))
	for _, mirror := range r.Mirrors {
		mirrors = append(mirrors, runner.Mirror{From: mirror.From, To: mirror.To})
	}
	mirrors = append(mirrorCacheRules(ctx, a.provider, a.listen, a.logger), mirrors...)
	return runner.SettingsSnapshot{
		Verbose:           r.Verbose,
		Mirrors:           mirrors,
		CacheEnabled:      r.Cache.Enabled,
		JobTimeout:        q.JobTimeout,
		RollingRecheck:    rt.RollingRecheck,
		ScavengerInterval: rt.ScavengerInterval,
		KeepContainerTTL:  d.KeepContainerTTL,
		MaxKept:           d.MaxKept,
	}, nil
}

type runtimeSettings struct{ provider *settings.Provider }

func (a runtimeSettings) RuntimeSettings(ctx context.Context) (runtime.RuntimeValues, error) {
	rt, err := a.provider.Runtime(ctx)
	if err != nil {
		return runtime.RuntimeValues{}, err
	}
	return runtime.RuntimeValues{MemoryLimit: rt.MemoryLimit, CPUs: rt.CPUs, PullPolicy: rt.PullPolicy}, nil
}

type metadataSettings struct{ provider *settings.Provider }

func (a metadataSettings) MetadataSettings(ctx context.Context) (metadata.SettingsValues, error) {
	m, err := a.provider.Metadata(ctx)
	if err != nil {
		return metadata.SettingsValues{}, err
	}
	return metadata.SettingsValues{RefreshInterval: m.RefreshInterval, CacheTTL: m.CacheTTL}, nil
}

// mirrorCacheHosts 是内嵌缓存自动接管的上游主机；仓库索引与包都从这里下载。
var mirrorCacheHosts = []string{"downloads.openwrt.org", "downloads.immortalwrt.org"}

type mirrorCacheSettings struct{ provider *settings.Provider }

func (a mirrorCacheSettings) MirrorCacheSettings(ctx context.Context) (mirrorcache.SettingsValues, error) {
	cache, err := a.provider.MirrorCache(ctx)
	if err != nil {
		return mirrorcache.SettingsValues{}, err
	}
	return mirrorcache.SettingsValues{
		IndexTTL: cache.IndexTTL,
		FileTTL:  cache.FileTTL,
		MaxBytes: cache.MaxSizeGB << 30,
	}, nil
}

// mirrorCacheRules 在启用内嵌缓存时，把已知上游前缀重写到本服务。
// 规则放在最前：启用缓存后同一主机的仓库镜像规则不再生效，缓存统一回源。
func mirrorCacheRules(ctx context.Context, provider *settings.Provider, listen string, logger *zap.Logger) []runner.Mirror {
	cache, err := provider.MirrorCache(ctx)
	if err != nil {
		logger.Warn("读取镜像缓存设置失败，跳过内嵌缓存", zap.String("component", "mirror-cache"), zap.Error(err))
		return nil
	}
	if !cache.Enabled {
		return nil
	}
	base, ok := resolveMirrorCacheURL(cache.URL, listen, logger)
	if !ok {
		return nil
	}
	return mirrorCacheRuleList(base)
}

// mirrorCacheRuleList 生成已知上游主机的缓存重写规则。
func mirrorCacheRuleList(base string) []runner.Mirror {
	var rules []runner.Mirror
	for _, host := range mirrorCacheHosts {
		for _, scheme := range []string{"https", "http"} {
			rules = append(rules, runner.Mirror{
				From: scheme + "://" + host + "/",
				To:   base + "/mirror/" + host + "/",
			})
		}
	}
	return rules
}
