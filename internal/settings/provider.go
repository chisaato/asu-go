package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/mods"
)

// Provider 从 kv 表读取动态配置；每次调用都查询数据库，不做进程内缓存。
type Provider struct {
	DB *sql.DB
}

func NewProvider(db *sql.DB) *Provider {
	return &Provider{DB: db}
}

type ServerSettings struct {
	DefaultDistro string
	PublicOrigins []string
	AdminOrigins  []string
}

type OIDCSettings struct {
	Enabled      bool
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
	ButtonText   string
}

type AdminSettings struct {
	SessionTTL         time.Duration
	AccessTokenTTL     time.Duration
	RefreshTokenTTL    time.Duration
	RefreshAbsoluteTTL time.Duration
	OIDC               OIDCSettings
}

type QueueSettings struct {
	MaxConcurrentBuilds int
	MaxPendingJobs      int
	JobTimeout          time.Duration
	BuildTTL            time.Duration
	BuildUnversionedTTL time.Duration
	BuildDefaultsTTL    time.Duration
	BuildFailureTTL     time.Duration
}

type BuildSettings struct {
	AllowDefaults         bool
	MaxDefaultsLength     int
	MaxCustomRootfsSizeMB int
	RepositoryAllowList   []string
	DefaultRootfsSizeMB   int
	DefaultKernelSizeMB   int
}

type CleanerSettings struct {
	Interval    time.Duration
	OrphanGrace time.Duration
}

type RuntimeSettings struct {
	RollingRecheck    time.Duration
	ScavengerInterval time.Duration
	PullPolicy        string
	MemoryLimit       int64
	CPUs              float64
}

type CacheSettings struct {
	Enabled   bool
	Dir       string
	MaxSizeGB int64
}

type RunnerSettings struct {
	Verbose bool
	Cache   CacheSettings
	Mirrors []config.Mirror
}

type MirrorCacheSettings struct {
	Enabled   bool
	URL       string
	IndexTTL  time.Duration
	FileTTL   time.Duration
	MaxSizeGB int64
}

type ModsSettings struct {
	// Enabled 按 Mod ID 保存后台开关；缺失视为启用。
	Enabled map[string]bool
}

type MetadataSettings struct {
	RefreshInterval time.Duration
	CacheTTL        time.Duration
}

type DiagnosticsSettings struct {
	Retention        time.Duration
	KeepContainerTTL time.Duration
	MaxKept          int
}

func (p *Provider) Server(ctx context.Context) (ServerSettings, error) {
	v, err := p.read(ctx, "server")
	if err != nil {
		return ServerSettings{}, err
	}
	return ServerSettings{
		DefaultDistro: v.String("server.default_distro"),
		PublicOrigins: v.Strings("server.cors.public_origins"),
		AdminOrigins:  v.Strings("server.cors.admin_origins"),
	}, nil
}

func (p *Provider) Admin(ctx context.Context) (AdminSettings, error) {
	v, err := p.read(ctx, "admin")
	if err != nil {
		return AdminSettings{}, err
	}
	return AdminSettings{
		SessionTTL:         v.Duration("admin.session_ttl"),
		AccessTokenTTL:     v.Duration("admin.access_token_ttl"),
		RefreshTokenTTL:    v.Duration("admin.refresh_token_ttl"),
		RefreshAbsoluteTTL: v.Duration("admin.refresh_absolute_ttl"),
		OIDC: OIDCSettings{
			Enabled:      v.Bool("admin.oidc.enabled"),
			Issuer:       v.String("admin.oidc.issuer"),
			ClientID:     v.String("admin.oidc.client_id"),
			ClientSecret: v.String("admin.oidc.client_secret"),
			RedirectURL:  v.String("admin.oidc.redirect_url"),
			Scopes:       v.Strings("admin.oidc.scopes"),
			ButtonText:   v.String("admin.oidc.button_text"),
		},
	}, nil
}

func (p *Provider) Queue(ctx context.Context) (QueueSettings, error) {
	v, err := p.read(ctx, "queue")
	if err != nil {
		return QueueSettings{}, err
	}
	return QueueSettings{
		MaxConcurrentBuilds: v.Int("queue.max_concurrent_builds"),
		MaxPendingJobs:      v.Int("queue.max_pending_jobs"),
		JobTimeout:          v.Duration("queue.job_timeout"),
		BuildTTL:            v.Duration("queue.build_ttl"),
		BuildUnversionedTTL: v.Duration("queue.build_unversioned_ttl"),
		BuildDefaultsTTL:    v.Duration("queue.build_defaults_ttl"),
		BuildFailureTTL:     v.Duration("queue.build_failure_ttl"),
	}, nil
}

func (p *Provider) Build(ctx context.Context) (BuildSettings, error) {
	v, err := p.read(ctx, "build")
	if err != nil {
		return BuildSettings{}, err
	}
	return BuildSettings{
		AllowDefaults:         v.Bool("build.allow_defaults"),
		MaxDefaultsLength:     v.Int("build.max_defaults_length"),
		MaxCustomRootfsSizeMB: v.Int("build.max_custom_rootfs_size_mb"),
		RepositoryAllowList:   v.Strings("build.repository_allow_list"),
		DefaultRootfsSizeMB:   v.Int("build.default_rootfs_size_mb"),
		DefaultKernelSizeMB:   v.Int("build.default_kernel_size_mb"),
	}, nil
}

func (p *Provider) Cleaner(ctx context.Context) (CleanerSettings, error) {
	v, err := p.read(ctx, "cleaner")
	if err != nil {
		return CleanerSettings{}, err
	}
	return CleanerSettings{
		Interval:    v.Duration("cleaner.interval"),
		OrphanGrace: v.Duration("cleaner.orphan_grace"),
	}, nil
}

func (p *Provider) Runtime(ctx context.Context) (RuntimeSettings, error) {
	v, err := p.read(ctx, "runtime")
	if err != nil {
		return RuntimeSettings{}, err
	}
	return RuntimeSettings{
		RollingRecheck:    v.Duration("runtime.rolling_recheck"),
		ScavengerInterval: v.Duration("runtime.scavenger_interval"),
		PullPolicy:        v.String("runtime.pull_policy"),
		MemoryLimit:       v.Int64("runtime.memory_limit"),
		CPUs:              v.Float("runtime.cpus"),
	}, nil
}

func (p *Provider) Runner(ctx context.Context) (RunnerSettings, error) {
	v, err := p.read(ctx, "runner")
	if err != nil {
		return RunnerSettings{}, err
	}
	return RunnerSettings{
		Verbose: v.Bool("runner.verbose"),
		Cache: CacheSettings{
			Enabled:   v.Bool("runner.cache.enabled"),
			Dir:       v.String("runner.cache.dir"),
			MaxSizeGB: v.Int64("runner.cache.max_size_gb"),
		},
		Mirrors: v.Mirrors("runner.mirrors"),
	}, nil
}

func (p *Provider) MirrorCache(ctx context.Context) (MirrorCacheSettings, error) {
	v, err := p.read(ctx, "mirror_cache")
	if err != nil {
		return MirrorCacheSettings{}, err
	}
	return MirrorCacheSettings{
		Enabled:   v.Bool("mirror_cache.enabled"),
		URL:       v.String("mirror_cache.url"),
		IndexTTL:  v.Duration("mirror_cache.index_ttl"),
		FileTTL:   v.Duration("mirror_cache.file_ttl"),
		MaxSizeGB: v.Int64("mirror_cache.max_size_gb"),
	}, nil
}

// Mods 读取各 Mod 的后台开关。Mod 列表来自代码注册表，因此不经过通用注册表的
// 静态键约束，直接读取 kv 中的 mods.<id>.enabled；缺失或非法值回退为启用。
func (p *Provider) Mods(ctx context.Context) (ModsSettings, error) {
	rows, err := p.DB.QueryContext(ctx, `SELECT key,value FROM kv WHERE key LIKE 'mods.%'`)
	if err != nil {
		return ModsSettings{}, fmt.Errorf("读取 mods 设置: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := map[string]bool{}
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return ModsSettings{}, fmt.Errorf("读取 mods 设置: %w", err)
		}
		var value bool
		if err := json.Unmarshal(raw, &value); err == nil {
			stored[key] = value
		}
	}
	if err := rows.Err(); err != nil {
		return ModsSettings{}, fmt.Errorf("读取 mods 设置: %w", err)
	}
	enabled := make(map[string]bool, len(mods.Registry()))
	for _, mod := range mods.Registry() {
		value, ok := stored["mods."+mod.ID+".enabled"]
		enabled[mod.ID] = !ok || value
	}
	return ModsSettings{Enabled: enabled}, nil
}

func (p *Provider) Metadata(ctx context.Context) (MetadataSettings, error) {
	v, err := p.read(ctx, "metadata")
	if err != nil {
		return MetadataSettings{}, err
	}
	return MetadataSettings{
		RefreshInterval: v.Duration("metadata.refresh_interval"),
		CacheTTL:        v.Duration("metadata.cache_ttl"),
	}, nil
}

func (p *Provider) Diagnostics(ctx context.Context) (DiagnosticsSettings, error) {
	v, err := p.read(ctx, "diagnostics")
	if err != nil {
		return DiagnosticsSettings{}, err
	}
	return DiagnosticsSettings{
		Retention:        v.Duration("diagnostics.retention"),
		KeepContainerTTL: v.Duration("diagnostics.keep_container_ttl"),
		MaxKept:          v.Int("diagnostics.max_kept"),
	}, nil
}

// SetModEnabled 写入单个 Mod 的后台开关。
func (p *Provider) SetModEnabled(ctx context.Context, id string, enabled bool) error {
	raw, err := json.Marshal(enabled)
	if err != nil {
		return err
	}
	_, err = p.DB.ExecContext(ctx, `INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, "mods."+id+".enabled", raw)
	return err
}

// read 一次查询读取某个域的全部键，缺失的键取注册表默认值。
// 存储值无法解析或校验失败时返回带键名的错误，由调用方决定是否回退。
func (p *Provider) read(ctx context.Context, section string) (domainValues, error) {
	defs := make([]Definition, 0)
	for _, def := range Registry() {
		if def.Section == section {
			defs = append(defs, def)
		}
	}
	marks := make([]string, len(defs))
	args := make([]any, len(defs))
	for i, def := range defs {
		marks[i] = "?"
		args[i] = def.Key
	}
	rows, err := p.DB.QueryContext(ctx, `SELECT key,value FROM kv WHERE key IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 设置: %w", section, err)
	}
	defer func() { _ = rows.Close() }()
	stored := map[string][]byte{}
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("读取 %s 设置: %w", section, err)
		}
		stored[key] = raw
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取 %s 设置: %w", section, err)
	}
	values := make(domainValues, len(defs))
	for _, def := range defs {
		raw, ok := stored[def.Key]
		if !ok {
			values[def.Key] = def.Default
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
		if err := ValidateValue(def, value); err != nil {
			return nil, fmt.Errorf("%s: %w", def.Key, err)
		}
		values[def.Key] = value
	}
	return values, nil
}

// domainValues 是已按 Kind 转换并校验过的键值集合。
type domainValues map[string]any

func (v domainValues) String(key string) string          { return v[key].(string) }
func (v domainValues) Bool(key string) bool              { return v[key].(bool) }
func (v domainValues) Int(key string) int                { return v[key].(int) }
func (v domainValues) Int64(key string) int64            { return int64(v[key].(int)) }
func (v domainValues) Float(key string) float64          { return v[key].(float64) }
func (v domainValues) Duration(key string) time.Duration { return v[key].(time.Duration) }
func (v domainValues) Strings(key string) []string       { return v[key].([]string) }
func (v domainValues) Mirrors(key string) []config.Mirror {
	return v[key].([]config.Mirror)
}
