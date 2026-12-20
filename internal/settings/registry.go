package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/sources"
)

// Kind 是注册表值的类型，决定 JSON 编解码与前端控件。
type Kind string

const (
	KindString     Kind = "string"
	KindInt        Kind = "int"
	KindBool       Kind = "bool"
	KindDuration   Kind = "duration"
	KindFloat      Kind = "float"
	KindStringList Kind = "string_list"
	KindMirrorList Kind = "mirror_list"
)

// Stage 表示修改何时生效，供后续 serve 组装读取。
type Stage string

const (
	// StageImmediate 立即生效，例如每次请求都会重新读取的校验参数。
	StageImmediate Stage = "immediate"
	// StageNextBuild 在下一次构建时生效。
	StageNextBuild Stage = "next_build"
	// StageRestart 需要重启进程，因为值在启动时被组件构造捕获。
	StageRestart Stage = "restart"
)

// Definition 描述一个可在运行时调整的配置项。
type Definition struct {
	Key         string
	Section     string
	Group       string
	Label       string
	Description string
	Kind        Kind
	Default     any
	Options     []Option
	Min, Max    *float64
	Unit        string
	Stage       Stage
	Secret      bool
	Validate    func(any) error
}

// Registry 返回全部动态配置项，顺序即设置页的显示顺序。
// 静态配置（监听地址、驱动、socket、日志、admin 用户等）不在此列，仍留在 YAML。
func Registry() []Definition {
	return []Definition{
		// server
		{Key: "server.default_distro", Section: "server", Label: "默认发行版", Description: "无路径前缀时使用的发行版，必须在 sources 中启用。", Kind: KindString, Default: "openwrt", Stage: StageImmediate, Validate: validateDistro},
		{Key: "server.cors.public_origins", Section: "server", Label: "公开跨域来源", Description: "允许跨域访问 /api/、/json/、/store/ 的来源；* 表示全部且不带凭据。", Kind: KindStringList, Default: []string{"*"}, Stage: StageImmediate},
		{Key: "server.cors.admin_origins", Section: "server", Label: "管理跨域来源", Description: "允许跨域访问管理 API 的精确来源，禁止通配符。", Kind: KindStringList, Default: []string{}, Stage: StageImmediate, Validate: validateAdminOrigins},

		// admin
		{Key: "admin.session_ttl", Section: "admin", Label: "会话有效期", Description: "管理后台登录会话的持续时间。", Kind: KindDuration, Default: 24 * time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "admin.access_token_ttl", Section: "admin", Label: "访问令牌有效期", Description: "OIDC 访问令牌的持续时间。", Kind: KindDuration, Default: 15 * time.Minute, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "admin.refresh_token_ttl", Section: "admin", Label: "刷新令牌有效期", Description: "刷新令牌的持续时间。", Kind: KindDuration, Default: 30 * 24 * time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "admin.refresh_absolute_ttl", Section: "admin", Label: "刷新令牌绝对有效期", Description: "刷新令牌无论如何刷新都不会超过的总时长。", Kind: KindDuration, Default: 90 * 24 * time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "admin.oidc.enabled", Section: "admin", Group: "OIDC 单点登录", Label: "启用 OIDC", Description: "开启后登录页显示单点登录按钮。", Kind: KindBool, Default: false, Stage: StageImmediate},
		{Key: "admin.oidc.issuer", Section: "admin", Group: "OIDC 单点登录", Label: "Issuer", Description: "OIDC 提供方的 issuer 地址。", Kind: KindString, Default: "", Stage: StageImmediate},
		{Key: "admin.oidc.client_id", Section: "admin", Group: "OIDC 单点登录", Label: "Client ID", Description: "OIDC 客户端标识。", Kind: KindString, Default: "", Stage: StageImmediate},
		{Key: "admin.oidc.client_secret", Section: "admin", Group: "OIDC 单点登录", Label: "Client Secret", Description: "OIDC 客户端密钥；API 只返回是否已设置。", Kind: KindString, Default: "", Stage: StageImmediate, Secret: true},
		{Key: "admin.oidc.redirect_url", Section: "admin", Group: "OIDC 单点登录", Label: "回调地址", Description: "OIDC 提供方回调到本服务的地址。", Kind: KindString, Default: "", Stage: StageImmediate},
		{Key: "admin.oidc.scopes", Section: "admin", Group: "OIDC 单点登录", Label: "Scopes", Description: "请求的 OIDC 授权范围。", Kind: KindStringList, Default: []string{"openid", "profile", "email"}, Stage: StageImmediate},
		{Key: "admin.oidc.button_text", Section: "admin", Group: "OIDC 单点登录", Label: "登录按钮文案", Description: "登录页单点登录按钮显示的文字。", Kind: KindString, Default: "使用 SSO 登录", Stage: StageImmediate},

		// queue
		{Key: "queue.max_concurrent_builds", Section: "queue", Label: "最大并发构建", Description: "同时运行的构建任务数。", Kind: KindInt, Default: 2, Min: number(1), Unit: "个", Stage: StageImmediate},
		{Key: "queue.max_pending_jobs", Section: "queue", Label: "最大排队任务", Description: "排队中的任务达到上限后拒绝新请求。", Kind: KindInt, Default: 200, Min: number(1), Unit: "个", Stage: StageImmediate},
		{Key: "queue.job_timeout", Section: "queue", Label: "构建超时", Description: "单次构建的最长运行时间，每次构建时读取。", Kind: KindDuration, Default: 10 * time.Minute, Stage: StageNextBuild, Validate: positiveDuration},
		{Key: "queue.build_ttl", Section: "queue", Label: "带版本产物保留期", Description: "含 packages 与 versions 的公开产物的保留时长。", Kind: KindDuration, Default: 7 * 24 * time.Hour, Stage: StageNextBuild, Validate: positiveDuration},
		{Key: "queue.build_unversioned_ttl", Section: "queue", Label: "无版本产物保留期", Description: "其余公开产物的保留时长。", Kind: KindDuration, Default: 24 * time.Hour, Stage: StageNextBuild, Validate: positiveDuration},
		{Key: "queue.build_defaults_ttl", Section: "queue", Label: "defaults 产物保留期", Description: "带 defaults 的公开产物的保留时长，优先于其他产物期限。", Kind: KindDuration, Default: 30 * time.Minute, Stage: StageNextBuild, Validate: positiveDuration},
		{Key: "queue.build_failure_ttl", Section: "queue", Label: "失败记录保留期", Description: "失败构建记录的保留时长。", Kind: KindDuration, Default: time.Hour, Stage: StageNextBuild, Validate: positiveDuration},

		// build
		{Key: "build.allow_defaults", Section: "build", Label: "允许 defaults", Description: "允许请求使用镜像的默认包列表。", Kind: KindBool, Default: false, Stage: StageImmediate},
		{Key: "build.max_defaults_length", Section: "build", Label: "defaults 最大长度", Description: "请求携带的 defaults 最大长度。", Kind: KindInt, Default: 20480, Min: number(1), Unit: "字节", Stage: StageImmediate},
		{Key: "build.max_custom_rootfs_size_mb", Section: "build", Label: "自定义 rootfs 上限", Description: "自定义 rootfs 的最大体积。", Kind: KindInt, Default: 1024, Min: number(1), Unit: "MB", Stage: StageImmediate},
		{Key: "build.repository_allow_list", Section: "build", Label: "允许的自定义仓库", Description: "为空时不允许请求指定自定义仓库。", Kind: KindStringList, Default: []string(nil), Stage: StageImmediate},
		{Key: "build.default_rootfs_size_mb", Section: "build", Label: "默认 rootfs 分区大小", Description: "请求未指定 rootfs_size_mb 时在计算 request_hash 前注入；0 表示不覆盖。", Kind: KindInt, Default: 0, Min: number(0), Unit: "MB", Stage: StageNextBuild},
		{Key: "build.default_kernel_size_mb", Section: "build", Label: "默认 Boot 分区大小", Description: "构建时改写 ImageBuilder 的 Boot（kernel）分区大小；0 表示沿用默认值。", Kind: KindInt, Default: 0, Min: number(0), Unit: "MB", Stage: StageNextBuild},

		// cleaner
		{Key: "cleaner.interval", Section: "cleaner", Label: "清理周期", Description: "后台清理任务的运行间隔，启动时也会执行一次。", Kind: KindDuration, Default: 10 * time.Minute, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "cleaner.orphan_grace", Section: "cleaner", Label: "孤儿目录宽限期", Description: "无任务记录的公开产物目录至少保留的时长。", Kind: KindDuration, Default: time.Hour, Stage: StageImmediate, Validate: positiveDuration},

		// runtime
		{Key: "runtime.rolling_recheck", Section: "runtime", Label: "rolling 镜像复查间隔", Description: "rolling 发行版镜像强制复查的间隔。", Kind: KindDuration, Default: 6 * time.Hour, Stage: StageNextBuild, Validate: positiveDuration},
		{Key: "runtime.scavenger_interval", Section: "runtime", Label: "回收扫描间隔", Description: "容器与镜像回收后台任务的运行间隔。", Kind: KindDuration, Default: 5 * time.Minute, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "runtime.pull_policy", Section: "runtime", Label: "镜像拉取策略", Description: "构建前如何处理本地镜像。", Kind: KindString, Default: "missing", Options: []Option{{Value: "missing", Label: "缺失时拉取"}, {Value: "always", Label: "总是拉取"}, {Value: "never", Label: "从不拉取"}}, Stage: StageNextBuild},
		{Key: "runtime.memory_limit", Section: "runtime", Label: "内存上限", Description: "每个构建容器的内存限制，0 表示不限。", Kind: KindInt, Default: 0, Min: number(0), Unit: "字节", Stage: StageNextBuild},
		{Key: "runtime.cpus", Section: "runtime", Label: "CPU 上限", Description: "每个构建容器可用的 CPU 核数，0 表示不限。", Kind: KindFloat, Default: float64(0), Min: number(0), Unit: "核", Stage: StageNextBuild},

		// runner
		{Key: "runner.verbose", Section: "runner", Label: "详细构建日志", Description: "向 make image 添加 V=s，任务自身仍可单独开启。", Kind: KindBool, Default: true, Stage: StageNextBuild},
		{Key: "runner.cache.enabled", Section: "runner", Group: "包缓存", Label: "启用包缓存", Description: "在任务之间复用已下载的 apk/ipk 包。", Kind: KindBool, Default: true, Stage: StageNextBuild},
		{Key: "runner.cache.dir", Section: "runner", Group: "包缓存", Label: "缓存目录", Description: "留空时使用 {data_dir}/cache；修改后需重启。", Kind: KindString, Default: "", Stage: StageRestart},
		{Key: "runner.cache.max_size_gb", Section: "runner", Group: "包缓存", Label: "缓存上限", Description: "包缓存的最大体积，0 表示下次清理时清空。", Kind: KindInt, Default: 20, Min: number(0), Unit: "GB", Stage: StageImmediate},
		{Key: "runner.mirrors", Section: "runner", Label: "仓库镜像", Description: "按顺序替换原始仓库 URL 前缀，不改变自定义仓库。", Kind: KindMirrorList, Default: []config.Mirror{}, Stage: StageNextBuild, Validate: validateMirrors},

		// mirror_cache
		{Key: "mirror_cache.enabled", Section: "mirror_cache", Label: "启用内嵌镜像缓存", Description: "构建时把官方仓库地址统一重写到本服务的内嵌缓存，减少对镜像站的重复请求；启用后优先于仓库镜像规则。", Kind: KindBool, Default: false, Stage: StageNextBuild},
		{Key: "mirror_cache.url", Section: "mirror_cache", Label: "缓存地址", Description: "构建容器访问本服务的地址；留空时自动推断，推断不到或不可达时手工填写（如 http://asu-go:8965）。", Kind: KindString, Default: "", Stage: StageNextBuild, Validate: validateMirrorCacheURL},
		{Key: "mirror_cache.index_ttl", Section: "mirror_cache", Group: "缓存策略", Label: "索引缓存有效期", Description: "Packages、packages.adb、index.json 等索引文件的缓存时长。", Kind: KindDuration, Default: 10 * time.Minute, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "mirror_cache.file_ttl", Section: "mirror_cache", Group: "缓存策略", Label: "文件缓存有效期", Description: "apk/ipk 包与镜像 tarball 等大文件的缓存时长。", Kind: KindDuration, Default: 720 * time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "mirror_cache.max_size_gb", Section: "mirror_cache", Group: "缓存策略", Label: "缓存上限", Description: "镜像缓存的最大体积，超出后按最久未用删除。", Kind: KindInt, Default: 20, Min: number(1), Unit: "GB", Stage: StageImmediate},

		// metadata
		{Key: "metadata.refresh_interval", Section: "metadata", Label: "元数据刷新间隔", Description: "后台同步上游元数据的间隔。", Kind: KindDuration, Default: time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "metadata.cache_ttl", Section: "metadata", Label: "元数据缓存有效期", Description: "复用磁盘元数据缓存的时长。", Kind: KindDuration, Default: time.Hour, Stage: StageImmediate, Validate: positiveDuration},

		// diagnostics
		{Key: "diagnostics.retention", Section: "diagnostics", Label: "诊断保留期", Description: "诊断记录与产物的保留时长。", Kind: KindDuration, Default: 7 * 24 * time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "diagnostics.keep_container_ttl", Section: "diagnostics", Label: "保留容器时长", Description: "保留诊断容器的最长时间。", Kind: KindDuration, Default: time.Hour, Stage: StageImmediate, Validate: positiveDuration},
		{Key: "diagnostics.max_kept", Section: "diagnostics", Label: "最多保留容器数", Description: "保留诊断容器的最大数量。", Kind: KindInt, Default: 3, Min: number(0), Unit: "个", Stage: StageImmediate},
	}
}

// RegistryByKey 返回按键索引的注册表。
func RegistryByKey() map[string]Definition {
	defs := Registry()
	out := make(map[string]Definition, len(defs))
	for _, def := range defs {
		out[def.Key] = def
	}
	return out
}

func positiveDuration(value any) error {
	duration, ok := value.(time.Duration)
	if !ok {
		return fmt.Errorf("必须是时长")
	}
	if duration <= 0 {
		return fmt.Errorf("必须大于 0")
	}
	return nil
}

func validateDistro(value any) error {
	distro, ok := value.(string)
	if !ok {
		return fmt.Errorf("必须是字符串")
	}
	return sources.ValidateDistribution(distro)
}

func validateAdminOrigins(value any) error {
	origins, ok := value.([]string)
	if !ok {
		return fmt.Errorf("必须是字符串列表")
	}
	for _, origin := range origins {
		if strings.Contains(origin, "*") {
			return fmt.Errorf("不允许通配符，必须为精确来源")
		}
	}
	return nil
}

// validateMirrorCacheURL 允许留空（自动推断），非空时必须是 http/https 基地址。
func validateMirrorCacheURL(value any) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("必须是字符串")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.ContainsAny(text, "\x00\r\n\t ") {
		return fmt.Errorf("必须是以 http:// 或 https:// 开头的地址，或留空自动推断")
	}
	return nil
}

func validateMirrors(value any) error {
	mirrors, ok := value.([]config.Mirror)
	if !ok {
		return fmt.Errorf("必须是 from/to 镜像列表")
	}
	for i, mirror := range mirrors {
		for name, value := range map[string]string{"from": mirror.From, "to": mirror.To} {
			u, err := url.Parse(value)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || !strings.HasSuffix(value, "/") || strings.ContainsAny(value, "\x00\r\n\t ") {
				return fmt.Errorf("mirrors[%d].%s: 必须为以 / 结尾的 http/https URL 前缀", i, name)
			}
		}
	}
	return nil
}

// ValidateValue 校验一个已按 Kind 转换的值。
func ValidateValue(def Definition, value any) error {
	if def.Min != nil || def.Max != nil {
		number, ok := numericValue(value)
		if !ok {
			return fmt.Errorf("不是数值")
		}
		if def.Min != nil && number < *def.Min {
			return fmt.Errorf("不得小于 %v", *def.Min)
		}
		if def.Max != nil && number > *def.Max {
			return fmt.Errorf("不得大于 %v", *def.Max)
		}
	}
	if len(def.Options) > 0 {
		text, _ := value.(string)
		for _, option := range def.Options {
			if option.Value == text {
				return nil
			}
		}
		return fmt.Errorf("仅支持 %s", optionValues(def.Options))
	}
	if def.Validate != nil {
		return def.Validate(value)
	}
	return nil
}

func numericValue(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, true
	case time.Duration:
		return float64(v), true
	}
	return 0, false
}

func optionValues(options []Option) string {
	values := make([]string, len(options))
	for i, option := range options {
		values[i] = option.Value
	}
	return strings.Join(values, "、")
}

// Coerce 把 YAML/JSON 风格的任意值转换为 Kind 对应的规范 Go 类型。
// Provider 读取 kv 与 Import 读取 YAML 共用它，保证两边类型一致。
func Coerce(kind Kind, value any) (any, error) {
	switch kind {
	case KindString:
		if v, ok := value.(string); ok {
			return v, nil
		}
		return nil, fmt.Errorf("必须是字符串")
	case KindBool:
		if v, ok := value.(bool); ok {
			return v, nil
		}
		return nil, fmt.Errorf("必须是布尔值")
	case KindInt:
		switch v := value.(type) {
		case int:
			return v, nil
		case int64:
			return int(v), nil
		case float64:
			if v != math.Trunc(v) || v < math.MinInt64 || v > math.MaxInt64 {
				return nil, fmt.Errorf("必须是整数")
			}
			return int(v), nil
		}
		return nil, fmt.Errorf("必须是整数")
	case KindFloat:
		switch v := value.(type) {
		case float64:
			return v, nil
		case int:
			return float64(v), nil
		case int64:
			return float64(v), nil
		}
		return nil, fmt.Errorf("必须是数值")
	case KindDuration:
		switch v := value.(type) {
		case time.Duration:
			return v, nil
		case string:
			duration, err := time.ParseDuration(v)
			if err != nil {
				return nil, fmt.Errorf("无效的时长 %q: %w", v, err)
			}
			return duration, nil
		}
		return nil, fmt.Errorf("必须是 Go duration 字符串")
	case KindStringList:
		switch v := value.(type) {
		case []string:
			return v, nil
		case []any:
			list := make([]string, len(v))
			for i, item := range v {
				text, ok := item.(string)
				if !ok {
					return nil, fmt.Errorf("第 %d 项必须是字符串", i)
				}
				list[i] = text
			}
			return list, nil
		}
		return nil, fmt.Errorf("必须是字符串列表")
	case KindMirrorList:
		switch v := value.(type) {
		case []config.Mirror:
			return v, nil
		case []any:
			mirrors := make([]config.Mirror, 0, len(v))
			for i, item := range v {
				mirror, err := coerceMirror(item)
				if err != nil {
					return nil, fmt.Errorf("第 %d 项: %w", i, err)
				}
				mirrors = append(mirrors, mirror)
			}
			return mirrors, nil
		}
		return nil, fmt.Errorf("必须是 from/to 镜像列表")
	}
	return nil, fmt.Errorf("未知类型 %q", kind)
}

func coerceMirror(value any) (config.Mirror, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return config.Mirror{}, err
	}
	var mirror config.Mirror
	if err := json.Unmarshal(raw, &mirror); err != nil {
		return config.Mirror{}, fmt.Errorf("必须是 from/to 对象: %w", err)
	}
	if mirror.From == "" || mirror.To == "" {
		return config.Mirror{}, fmt.Errorf("from 与 to 不得为空")
	}
	return mirror, nil
}
