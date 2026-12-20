package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/queue"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/sources"
	"github.com/chisaato/asu-go/internal/stats"
	"github.com/chisaato/asu-go/internal/store"
	"go.uber.org/zap/zapcore"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      Server      `yaml:"server"`
	Log         Log         `yaml:"log"`
	DataDir     string      `yaml:"data_dir"`
	Admin       Admin       `yaml:"admin"`
	Queue       Queue       `yaml:"queue"`
	Build       Build       `yaml:"build"`
	Store       Store       `yaml:"store"`
	Cleaner     Cleaner     `yaml:"cleaner"`
	Stats       Stats       `yaml:"stats"`
	Runtime     Runtime     `yaml:"runtime"`
	Runner      Runner      `yaml:"runner"`
	MirrorCache MirrorCache `yaml:"mirror_cache"`
	Metadata    Metadata    `yaml:"metadata"`
	Diagnostics Diagnostics `yaml:"diagnostics"`
}

type Server struct {
	DefaultDistro string `yaml:"default_distro"`
	Listen        string `yaml:"listen"`
	CORS          CORS   `yaml:"cors"`
}

type CORS struct {
	PublicOrigins []string `yaml:"public_origins"`
	AdminOrigins  []string `yaml:"admin_origins"`
}

type Log struct {
	Format string `yaml:"format"`
	Level  string `yaml:"level"`
	File   string `yaml:"file"`
}

type Admin struct {
	APIToken           string        `yaml:"api_token"`
	Users              []AdminUser   `yaml:"users"`
	SessionSecret      string        `yaml:"session_secret"`
	SessionTTL         time.Duration `yaml:"session_ttl"`
	AccessTokenTTL     time.Duration `yaml:"access_token_ttl"`
	RefreshTokenTTL    time.Duration `yaml:"refresh_token_ttl"`
	RefreshAbsoluteTTL time.Duration `yaml:"refresh_absolute_ttl"`
	OIDC               OIDC          `yaml:"oidc"`
}

type OIDC struct {
	Enabled      bool     `yaml:"enabled"`
	Issuer       string   `yaml:"issuer"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectURL  string   `yaml:"redirect_url"`
	Scopes       []string `yaml:"scopes"`
	ButtonText   string   `yaml:"button_text"`
}

type AdminUser struct {
	Name         string `yaml:"name"`
	PasswordHash string `yaml:"password_hash"`
}

type Queue struct {
	Driver              string        `yaml:"driver"`
	MaxConcurrentBuilds int           `yaml:"max_concurrent_builds"`
	MaxPendingJobs      int           `yaml:"max_pending_jobs"`
	BuildTTL            time.Duration `yaml:"build_ttl"`
	BuildUnversionedTTL time.Duration `yaml:"build_unversioned_ttl"`
	BuildDefaultsTTL    time.Duration `yaml:"build_defaults_ttl"`
	BuildFailureTTL     time.Duration `yaml:"build_failure_ttl"`
	JobTimeout          time.Duration `yaml:"job_timeout"`
}

type Build struct {
	AllowDefaults         bool     `yaml:"allow_defaults"`
	MaxDefaultsLength     int      `yaml:"max_defaults_length"`
	MaxCustomRootfsSizeMB int      `yaml:"max_custom_rootfs_size_mb"`
	DefaultRootfsSizeMB   int      `yaml:"default_rootfs_size_mb"`
	DefaultKernelSizeMB   int      `yaml:"default_kernel_size_mb"`
	RepositoryAllowList   []string `yaml:"repository_allow_list"`
}

type Store struct {
	Driver string `yaml:"driver"`
	Dir    string `yaml:"dir"`
}

type Cleaner struct {
	Interval    time.Duration `yaml:"interval"`
	OrphanGrace time.Duration `yaml:"orphan_grace"`
}

// StoreDir 延迟解析默认值，确保 data_dir 的环境变量/flag 覆盖生效。
func (c Config) StoreDir() string {
	if c.Store.Dir != "" {
		return c.Store.Dir
	}
	return filepath.Join(c.DataDir, "store")
}

type Stats struct {
	Driver string `yaml:"driver"`
}

type Runtime struct {
	RollingRecheck    time.Duration `yaml:"rolling_recheck"`
	ScavengerInterval time.Duration `yaml:"scavenger_interval"`
	Driver            string        `yaml:"driver"`
	Socket            string        `yaml:"socket"`
	MemoryLimit       int64         `yaml:"memory_limit"`
	CPUs              float64       `yaml:"cpus"`
	PullPolicy        string        `yaml:"pull_policy"`
}

type Runner struct {
	Verbose bool         `yaml:"verbose"`
	Cache   PackageCache `yaml:"cache"`
	Mirrors []Mirror     `yaml:"mirrors"`
}

type MirrorCache struct {
	Enabled   bool          `yaml:"enabled"`
	URL       string        `yaml:"url"`
	IndexTTL  time.Duration `yaml:"index_ttl"`
	FileTTL   time.Duration `yaml:"file_ttl"`
	MaxSizeGB int           `yaml:"max_size_gb"`
}

type Mirror struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

type PackageCache struct {
	Enabled   bool   `yaml:"enabled"`
	Dir       string `yaml:"dir"`
	MaxSizeGB int64  `yaml:"max_size_gb"`
}

// CacheDir 和 StoreDir 一样，在环境变量和 flag 覆盖后解析 data_dir。
func (c Config) CacheDir() string {
	if c.Runner.Cache.Dir != "" {
		return c.Runner.Cache.Dir
	}
	return filepath.Join(c.DataDir, "cache")
}

type Metadata struct {
	RefreshInterval time.Duration `yaml:"refresh_interval"`
	CacheTTL        time.Duration `yaml:"cache_ttl"`
}

type Diagnostics struct {
	Retention        time.Duration `yaml:"retention"`
	KeepContainerTTL time.Duration `yaml:"keep_container_ttl"`
	MaxKept          int           `yaml:"max_kept"`
}

func Default() Config {
	return Config{
		Server:  Server{Listen: ":8000", DefaultDistro: "openwrt", CORS: CORS{PublicOrigins: []string{"*"}, AdminOrigins: []string{}}},
		Log:     Log{Format: "json", Level: "info"},
		DataDir: "data",
		Admin: Admin{
			SessionTTL:         24 * time.Hour,
			AccessTokenTTL:     15 * time.Minute,
			RefreshTokenTTL:    30 * 24 * time.Hour,
			RefreshAbsoluteTTL: 90 * 24 * time.Hour,
			OIDC: OIDC{
				Scopes:     []string{"openid", "profile", "email"},
				ButtonText: "使用 SSO 登录",
			},
		},
		Queue:       Queue{Driver: "sqlite", MaxConcurrentBuilds: 2, MaxPendingJobs: 200, JobTimeout: 10 * time.Minute, BuildTTL: 7 * 24 * time.Hour, BuildUnversionedTTL: 24 * time.Hour, BuildDefaultsTTL: 30 * time.Minute, BuildFailureTTL: time.Hour},
		Build:       Build{MaxDefaultsLength: 20480, MaxCustomRootfsSizeMB: 1024},
		Store:       Store{Driver: "local"},
		Cleaner:     Cleaner{Interval: 10 * time.Minute, OrphanGrace: time.Hour},
		Stats:       Stats{Driver: "sqlite"},
		Runtime:     Runtime{Driver: "docker", Socket: "unix:///var/run/docker.sock", PullPolicy: "missing", RollingRecheck: 6 * time.Hour, ScavengerInterval: 5 * time.Minute},
		Runner:      Runner{Verbose: true, Cache: PackageCache{Enabled: true, MaxSizeGB: 20}, Mirrors: []Mirror{}},
		MirrorCache: MirrorCache{IndexTTL: 10 * time.Minute, FileTTL: 720 * time.Hour, MaxSizeGB: 20},
		Metadata:    Metadata{RefreshInterval: time.Hour, CacheTTL: time.Hour},
		Diagnostics: Diagnostics{Retention: 7 * 24 * time.Hour, KeepContainerTTL: time.Hour, MaxKept: 3},
	}
}

// Overrides 仅包含用户显式设置的 flag，空字符串同样参与覆盖与校验。
type Overrides struct {
	Listen   *string
	LogLevel *string
	DataDir  *string
}

// Decode 保留未指定字段的默认值，拒绝未知键及多个 YAML 文档。
func Decode(r io.Reader) (Config, error) {
	cfg := Default()
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	if err := d.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("解码配置: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("配置只允许一个 YAML 文档")
	}
	return cfg, nil
}

// overlayAllowed 是允许从 SQLite 覆盖的启动配置字段白名单。
// log.*、data_dir、server.listen、runtime.driver/socket、队列/存储驱动、
// admin.users/session_secret/api_token 不在其中：它们在 logger/DB 打开后才生效，
// 覆盖会造成状态分裂或压过 flag/环境变量的优先级。
var overlayAllowed = map[string]map[string]bool{
	"server":       {"default_distro": true, "cors": true},
	"admin":        {"session_ttl": true, "access_token_ttl": true, "refresh_token_ttl": true, "refresh_absolute_ttl": true, "oidc": true},
	"queue":        {"max_concurrent_builds": true, "max_pending_jobs": true, "job_timeout": true, "build_ttl": true, "build_unversioned_ttl": true, "build_defaults_ttl": true, "build_failure_ttl": true},
	"build":        {"allow_defaults": true, "max_defaults_length": true, "max_custom_rootfs_size_mb": true, "default_rootfs_size_mb": true, "default_kernel_size_mb": true, "repository_allow_list": true},
	"cleaner":      {"interval": true, "orphan_grace": true},
	"runtime":      {"rolling_recheck": true, "scavenger_interval": true, "pull_policy": true, "memory_limit": true, "cpus": true},
	"runner":       {"verbose": true, "cache": true, "mirrors": true},
	"mirror_cache": {"enabled": true, "url": true, "index_ttl": true, "file_ttl": true, "max_size_gb": true},
	"metadata":     {"refresh_interval": true, "cache_ttl": true},
	"diagnostics":  {"retention": true, "keep_container_ttl": true, "max_kept": true},
}

// OverlayAllowed 返回 SQLite 配置覆盖白名单的副本，供设置 schema 与测试核对。
func OverlayAllowed() map[string]map[string]bool {
	allowed := make(map[string]map[string]bool, len(overlayAllowed))
	for section, fields := range overlayAllowed {
		copied := make(map[string]bool, len(fields))
		for key, ok := range fields {
			copied[key] = ok
		}
		allowed[section] = copied
	}
	return allowed
}

// Overlay 把部分配置（YAML/JSON）叠加到现有配置上，仅覆盖白名单内出现的字段。
func Overlay(cfg *Config, data []byte) error {
	var probe map[string]any
	if err := yaml.Unmarshal(data, &probe); err != nil {
		return fmt.Errorf("解析配置覆盖: %w", err)
	}
	for section, raw := range probe {
		fields, ok := overlayAllowed[section]
		if !ok {
			return fmt.Errorf("配置覆盖不允许字段 %s", section)
		}
		values, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("配置覆盖 %s 必须是对象", section)
		}
		for key := range values {
			if !fields[key] {
				return fmt.Errorf("配置覆盖不允许字段 %s.%s", section, key)
			}
		}
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(cfg); err != nil {
		return fmt.Errorf("叠加配置: %w", err)
	}
	return nil
}

// OverlayChecked 叠加配置并校验结果，供启动加载与后台保存预检共用。
func OverlayChecked(cfg *Config, data []byte) error {
	if err := Overlay(cfg, data); err != nil {
		return err
	}
	return cfg.Validate()
}

// FindConfigFile 返回找到的有效配置文件路径，未找到时返回错误。
func FindConfigFile(path string) (string, error) {
	paths := []string{"asu.yaml", "asu.yml", "/etc/asu/asu.yaml", "/etc/asu/asu.yml"}
	if path != "" {
		paths = []string{path}
	}
	for _, candidate := range paths {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if path != "" {
			return "", fmt.Errorf("配置文件不存在: %s", path)
		}
	}
	return "", errors.New("未找到配置文件 (查找了 ./asu.yaml, ./asu.yml, /etc/asu/asu.yaml, /etc/asu/asu.yml)")
}

// Load 显式指定的文件必须存在；否则依次查找当前目录和系统配置。
func Load(path string, flags Overrides) (Config, error) {
	cfg := Default()
	paths := []string{"asu.yaml", "asu.yml", "/etc/asu/asu.yaml", "/etc/asu/asu.yml"}
	if path != "" {
		paths = []string{path}
	}
	for _, candidate := range paths {
		f, err := os.Open(candidate)
		if errors.Is(err, os.ErrNotExist) && path == "" {
			continue
		}
		if err != nil {
			return Config{}, fmt.Errorf("读取配置 %s: %w", candidate, err)
		}
		cfg, err = Decode(f)
		closeErr := f.Close()
		if err != nil {
			return Config{}, fmt.Errorf("配置 %s: %w", candidate, err)
		}
		if closeErr != nil {
			return Config{}, fmt.Errorf("关闭配置 %s: %w", candidate, closeErr)
		}
		break
	}
	for key, dst := range map[string]*string{
		"ASU_SERVER_LISTEN": &cfg.Server.Listen,
		"ASU_LOG_LEVEL":     &cfg.Log.Level,
		"ASU_DATA_DIR":      &cfg.DataDir,
		"ASU_ADMIN_TOKEN":   &cfg.Admin.APIToken,
	} {
		if value, ok := os.LookupEnv(key); ok {
			*dst = value
		}
	}
	if flags.Listen != nil {
		cfg.Server.Listen = *flags.Listen
	}
	if flags.LogLevel != nil {
		cfg.Log.Level = *flags.LogLevel
	}
	if flags.DataDir != nil {
		cfg.DataDir = *flags.DataDir
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	for i, mirror := range c.Runner.Mirrors {
		for key, value := range map[string]string{"from": mirror.From, "to": mirror.To} {
			u, err := url.Parse(value)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || !strings.HasSuffix(value, "/") || strings.ContainsAny(value, "\x00\r\n\t ") {
				return fmt.Errorf("runner.mirrors[%d].%s: 必须为以 / 结尾的 http/https URL 前缀", i, key)
			}
		}
	}
	if c.Runner.Cache.MaxSizeGB < 0 || c.Runner.Cache.MaxSizeGB > (1<<63-1)/(1<<30) {
		return errors.New("runner.cache.max_size_gb: 必须为非负且可表示字节数的整数")
	}
	if strings.ContainsAny(c.Runner.Cache.Dir, "\x00\r\n") || c.Runner.Cache.Dir != "" && strings.TrimSpace(c.Runner.Cache.Dir) == "" {
		return errors.New("runner.cache.dir: 必须为有效目录路径或空字符串")
	}
	if err := sources.ValidateDistribution(c.Server.DefaultDistro); err != nil {
		return fmt.Errorf("server.default_distro: %w", err)
	}
	for _, origin := range c.Server.CORS.AdminOrigins {
		if strings.Contains(origin, "*") {
			return errors.New("server.cors.admin_origins: 不允许通配符，必须为精确来源")
		}
	}
	if _, port, err := net.SplitHostPort(c.Server.Listen); err != nil {
		return fmt.Errorf("server.listen: %w", err)
	} else if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return errors.New("server.listen: 端口必须为 0 到 65535 的整数")
	}
	switch c.Log.Format {
	case "json", "text", "plain", "console":
	default:
		return errors.New("log.format: 仅支持 json、text 或 plain")
	}
	if _, err := zapcore.ParseLevel(c.Log.Level); err != nil {
		return fmt.Errorf("log.level: %w", err)
	}
	if c.Log.File != "" && (strings.TrimSpace(c.Log.File) == "" || strings.ContainsAny(c.Log.File, "\x00\r\n") || filepath.Clean(c.Log.File) == "." || strings.HasSuffix(c.Log.File, string(os.PathSeparator))) {
		return errors.New("log.file: 必须为有效文件路径或空字符串")
	}
	if c.DataDir == "" {
		return errors.New("data_dir: 不得为空")
	}
	seen := make(map[string]bool)
	for i, user := range c.Admin.Users {
		if strings.TrimSpace(user.Name) == "" || seen[user.Name] {
			return fmt.Errorf("admin.users[%d].name: 不得为空或重复", i)
		}
		seen[user.Name] = true
		if _, err := bcrypt.Cost([]byte(user.PasswordHash)); err != nil {
			return fmt.Errorf("admin.users[%d].password_hash: 必须为 bcrypt 哈希: %w", i, err)
		}
	}
	if _, err := queue.Lookup(c.Queue.Driver); err != nil {
		return fmt.Errorf("queue.driver: %w", err)
	}
	if _, err := store.Lookup(c.Store.Driver); err != nil {
		return fmt.Errorf("store.driver: %w", err)
	}
	if _, err := stats.Lookup(c.Stats.Driver); err != nil {
		return fmt.Errorf("stats.driver: %w", err)
	}
	if _, err := runtime.Lookup(c.Runtime.Driver); err != nil {
		return fmt.Errorf("runtime.driver: %w", err)
	}
	if c.Runtime.Socket == "" {
		return errors.New("runtime.socket: 不得为空")
	}
	if c.Runtime.PullPolicy != "missing" && c.Runtime.PullPolicy != "always" && c.Runtime.PullPolicy != "never" {
		return errors.New("runtime.pull_policy: 仅支持 missing、always 或 never")
	}
	for path, value := range map[string]time.Duration{
		"cleaner.interval":               c.Cleaner.Interval,
		"cleaner.orphan_grace":           c.Cleaner.OrphanGrace,
		"runtime.rolling_recheck":        c.Runtime.RollingRecheck,
		"runtime.scavenger_interval":     c.Runtime.ScavengerInterval,
		"admin.session_ttl":              c.Admin.SessionTTL,
		"admin.access_token_ttl":         c.Admin.AccessTokenTTL,
		"admin.refresh_token_ttl":        c.Admin.RefreshTokenTTL,
		"admin.refresh_absolute_ttl":     c.Admin.RefreshAbsoluteTTL,
		"queue.job_timeout":              c.Queue.JobTimeout,
		"queue.build_ttl":                c.Queue.BuildTTL,
		"queue.build_unversioned_ttl":    c.Queue.BuildUnversionedTTL,
		"queue.build_defaults_ttl":       c.Queue.BuildDefaultsTTL,
		"queue.build_failure_ttl":        c.Queue.BuildFailureTTL,
		"metadata.refresh_interval":      c.Metadata.RefreshInterval,
		"metadata.cache_ttl":             c.Metadata.CacheTTL,
		"diagnostics.retention":          c.Diagnostics.Retention,
		"diagnostics.keep_container_ttl": c.Diagnostics.KeepContainerTTL,
	} {
		if value <= 0 {
			return fmt.Errorf("%s: 必须大于 0", path)
		}
	}
	if c.Queue.MaxConcurrentBuilds <= 0 {
		return errors.New("queue.max_concurrent_builds: 必须大于 0")
	}
	if c.Queue.MaxPendingJobs <= 0 {
		return errors.New("queue.max_pending_jobs: 必须大于 0")
	}
	if c.Build.MaxDefaultsLength <= 0 {
		return errors.New("build.max_defaults_length: 必须大于 0")
	}
	if c.Build.MaxCustomRootfsSizeMB <= 0 {
		return errors.New("build.max_custom_rootfs_size_mb: 必须大于 0")
	}
	if c.Build.DefaultRootfsSizeMB < 0 {
		return errors.New("build.default_rootfs_size_mb: 不得小于 0")
	}
	// 默认值会注入到未指定 rootfs_size_mb 的请求，必须落在公开请求允许的上限内。
	if c.Build.DefaultRootfsSizeMB > c.Build.MaxCustomRootfsSizeMB {
		return errors.New("build.default_rootfs_size_mb: 不得大于 build.max_custom_rootfs_size_mb")
	}
	if c.Build.DefaultKernelSizeMB < 0 {
		return errors.New("build.default_kernel_size_mb: 不得小于 0")
	}
	if c.Diagnostics.MaxKept < 0 {
		return errors.New("diagnostics.max_kept: 不得小于 0")
	}
	if c.Runtime.MemoryLimit < 0 {
		return errors.New("runtime.memory_limit: 不得小于 0")
	}
	if c.Runtime.CPUs < 0 {
		return errors.New("runtime.cpus: 不得小于 0")
	}
	if c.Admin.OIDC.Enabled {
		if strings.TrimSpace(c.Admin.OIDC.Issuer) == "" {
			return errors.New("admin.oidc.issuer: 不得为空")
		}
		if strings.TrimSpace(c.Admin.OIDC.ClientID) == "" {
			return errors.New("admin.oidc.client_id: 不得为空")
		}
		if strings.TrimSpace(c.Admin.OIDC.ClientSecret) == "" {
			return errors.New("admin.oidc.client_secret: 不得为空")
		}
	}
	return nil
}
