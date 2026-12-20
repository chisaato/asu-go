package settings

import (
	"reflect"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
)

// Option 是 select 字段的一个可选项。
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field 描述一个可在管理后台编辑的配置叶子字段。
type Field struct {
	Path        string   `json:"path"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Type        string   `json:"type"`
	Group       string   `json:"group,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	ManagedBy   string   `json:"managed_by,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
}

// Section 是一组相关字段，对应管理后台设置页的一个分类。
type Section struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	Icon        string  `json:"icon"`
	Fields      []Field `json:"fields"`
}

// Schema 是结构化设置页的完整描述。
type Schema struct {
	Sections []Section `json:"sections"`
}

// sectionMeta 是分类的静态展示信息，顺序即设置页的显示顺序。
type sectionMeta struct {
	id          string
	label       string
	description string
	icon        string
}

var sectionOrder = []sectionMeta{
	{"server", "服务与来源", "公开接口的默认发行版与跨域来源。", "i-lucide-server"},
	{"admin", "管理与会话", "管理员会话、令牌与单点登录。", "i-lucide-shield-check"},
	{"queue", "构建队列", "并发数、排队上限与产物保留期限。", "i-lucide-list-checks"},
	{"build", "构建策略", "默认包、长度限制与自定义仓库白名单。", "i-lucide-hammer"},
	{"cleaner", "清理任务", "过期产物与孤儿目录的回收周期。", "i-lucide-trash-2"},
	{"runtime", "容器运行时", "镜像拉取策略、资源限制与后台回收。", "i-lucide-box"},
	{"runner", "构建执行器", "日志详细度、包缓存与仓库镜像。", "i-lucide-terminal"},
	{"mirror_cache", "镜像缓存", "内嵌仓库缓存：地址与缓存策略。", "i-lucide-archive"},
	{"metadata", "元数据", "上游元数据的刷新与缓存。", "i-lucide-database"},
	{"diagnostics", "诊断", "诊断记录与保留容器的保留策略。", "i-lucide-stethoscope"},
}

// fieldMeta 覆盖从 Go 类型推断不出的展示信息。
type fieldMeta struct {
	label       string
	description string
	group       string
	typ         string
	options     []Option
	min         *float64
	max         *float64
	unit        string
	managedBy   string
	secret      bool
}

func number(v float64) *float64 { return &v }

var (
	pullPolicyOptions = []Option{
		{Value: "missing", Label: "缺失时拉取"},
		{Value: "always", Label: "总是拉取"},
		{Value: "never", Label: "从不拉取"},
	}
	oidcGroup  = "OIDC 单点登录"
	cacheGroup = "包缓存"
)

// fieldMetaByPath 为每个叶子字段提供中文标签与说明。
var fieldMetaByPath = map[string]fieldMeta{
	"server.default_distro":           {label: "默认发行版", description: "无路径前缀时使用的发行版，必须在 sources 中启用。"},
	"server.cors.public_origins":      {label: "公开跨域来源", description: "允许跨域访问 /api/、/json/、/store/ 的来源；* 表示全部且不带凭据。"},
	"server.cors.admin_origins":       {label: "管理跨域来源", description: "允许跨域访问管理 API 的精确来源，禁止通配符。"},
	"admin.session_ttl":               {label: "会话有效期", description: "管理后台登录会话的持续时间。"},
	"admin.access_token_ttl":          {label: "访问令牌有效期", description: "OIDC 访问令牌的持续时间。"},
	"admin.refresh_token_ttl":         {label: "刷新令牌有效期", description: "刷新令牌的持续时间。"},
	"admin.refresh_absolute_ttl":      {label: "刷新令牌绝对有效期", description: "刷新令牌无论如何刷新都不会超过的总时长。"},
	"admin.oidc.enabled":              {label: "启用 OIDC", description: "开启后登录页显示单点登录按钮。", group: oidcGroup},
	"admin.oidc.issuer":               {label: "Issuer", description: "OIDC 提供方的 issuer 地址。", group: oidcGroup},
	"admin.oidc.client_id":            {label: "Client ID", description: "OIDC 客户端标识。", group: oidcGroup},
	"admin.oidc.client_secret":        {label: "Client Secret", description: "OIDC 客户端密钥；保存后不再回显，留空保持已保存的值。", group: oidcGroup, typ: "secret", secret: true},
	"admin.oidc.redirect_url":         {label: "回调地址", description: "OIDC 提供方回调到本服务的地址。", group: oidcGroup},
	"admin.oidc.scopes":               {label: "Scopes", description: "请求的 OIDC 授权范围。", group: oidcGroup},
	"admin.oidc.button_text":          {label: "登录按钮文案", description: "登录页单点登录按钮显示的文字。", group: oidcGroup},
	"queue.max_concurrent_builds":     {label: "最大并发构建", description: "同时运行的构建任务数。", min: number(1), unit: "个"},
	"queue.max_pending_jobs":          {label: "最大排队任务", description: "排队中的任务达到上限后拒绝新请求。", min: number(1), unit: "个"},
	"queue.job_timeout":               {label: "构建超时", description: "由「构建参数」卡片管理，不在本表单编辑。", managedBy: "build-defaults"},
	"queue.build_ttl":                 {label: "带版本产物保留期", description: "含 packages 与 versions 的公开产物的保留时长。"},
	"queue.build_unversioned_ttl":     {label: "无版本产物保留期", description: "其余公开产物的保留时长。"},
	"queue.build_defaults_ttl":        {label: "defaults 产物保留期", description: "带 defaults 的公开产物的保留时长，优先于其他产物期限。"},
	"queue.build_failure_ttl":         {label: "失败记录保留期", description: "失败构建记录的保留时长。"},
	"build.allow_defaults":            {label: "允许 defaults", description: "允许请求使用镜像的默认包列表。"},
	"build.max_defaults_length":       {label: "defaults 最大长度", description: "请求携带的 defaults 最大长度。", min: number(1), unit: "字节"},
	"build.max_custom_rootfs_size_mb": {label: "自定义 rootfs 上限", description: "自定义 rootfs 的最大体积。", min: number(1), unit: "MB"},
	"build.default_rootfs_size_mb":    {label: "默认 rootfs 分区大小", description: "由「构建参数」卡片管理，不在本表单编辑。", min: number(0), unit: "MB", managedBy: "build-defaults"},
	"build.default_kernel_size_mb":    {label: "默认 Boot 分区大小", description: "由「构建参数」卡片管理，不在本表单编辑。", min: number(0), unit: "MB", managedBy: "build-defaults"},
	"build.repository_allow_list":     {label: "允许的自定义仓库", description: "为空时不允许请求指定自定义仓库。"},
	"cleaner.interval":                {label: "清理周期", description: "后台清理任务的运行间隔，启动时也会执行一次。"},
	"cleaner.orphan_grace":            {label: "孤儿目录宽限期", description: "无任务记录的公开产物目录至少保留的时长。"},
	"runtime.pull_policy":             {label: "镜像拉取策略", description: "构建前如何处理本地镜像。", typ: "select", options: pullPolicyOptions},
	"runtime.memory_limit":            {label: "内存上限", description: "每个构建容器的内存限制，0 表示不限。", min: number(0), unit: "字节"},
	"runtime.cpus":                    {label: "CPU 上限", description: "每个构建容器可用的 CPU 核数，0 表示不限。", min: number(0), unit: "核"},
	"runtime.rolling_recheck":         {label: "rolling 镜像复查间隔", description: "rolling 发行版镜像强制复查的间隔。"},
	"runtime.scavenger_interval":      {label: "回收扫描间隔", description: "容器与镜像回收后台任务的运行间隔。"},
	"runner.verbose":                  {label: "详细构建日志", description: "向 make image 添加 V=s，任务自身仍可单独开启。"},
	"runner.cache.enabled":            {label: "启用包缓存", description: "在任务之间复用已下载的 apk/ipk 包。", group: cacheGroup},
	"runner.cache.dir":                {label: "缓存目录", description: "留空时使用 {data_dir}/cache。", group: cacheGroup, typ: "path"},
	"runner.cache.max_size_gb":        {label: "缓存上限", description: "包缓存的最大体积，0 表示下次清理时清空。", group: cacheGroup, min: number(0), unit: "GB"},
	"runner.mirrors":                  {label: "仓库镜像", description: "按顺序替换原始仓库 URL 前缀，不改变自定义仓库。"},
	"mirror_cache.enabled":            {label: "启用内嵌镜像缓存", description: "构建时把仓库地址重写到本服务的内嵌缓存，减少对镜像站的重复请求。"},
	"mirror_cache.url":                {label: "缓存地址", description: "构建容器访问本服务的地址；留空时自动推断。"},
	"mirror_cache.index_ttl":          {label: "索引缓存有效期", description: "Packages、packages.adb、index.json 等索引文件的缓存时长。", group: "缓存策略"},
	"mirror_cache.file_ttl":           {label: "文件缓存有效期", description: "apk/ipk 包与镜像 tarball 等大文件的缓存时长。", group: "缓存策略"},
	"mirror_cache.max_size_gb":        {label: "缓存上限", description: "镜像缓存的最大体积，超出后按最久未用删除。", group: "缓存策略", min: number(1), unit: "GB"},
	"metadata.refresh_interval":       {label: "元数据刷新间隔", description: "后台同步上游元数据的间隔。"},
	"metadata.cache_ttl":              {label: "元数据缓存有效期", description: "复用磁盘元数据缓存的时长。"},
	"diagnostics.retention":           {label: "诊断保留期", description: "诊断记录与产物的保留时长。"},
	"diagnostics.keep_container_ttl":  {label: "保留容器时长", description: "保留诊断容器的最长时间。"},
	"diagnostics.max_kept":            {label: "最多保留容器数", description: "保留诊断容器的最大数量。", min: number(0), unit: "个"},
}

var durationType = reflect.TypeOf(time.Duration(0))

// DefaultSchema 从 config.Default() 的结构生成字段清单：包含哪些字段由配置
// 覆盖白名单决定，字段类型由 Go 字段类型推断，避免与配置结构重复维护。
func DefaultSchema() Schema {
	root := reflect.TypeOf(config.Default())
	allowed := config.OverlayAllowed()
	schema := Schema{Sections: make([]Section, 0, len(sectionOrder))}
	for _, meta := range sectionOrder {
		fields, ok := allowed[meta.id]
		if !ok {
			continue
		}
		sectionType, ok := yamlFieldType(root, meta.id)
		if !ok {
			continue
		}
		section := Section{ID: meta.id, Label: meta.label, Description: meta.description, Icon: meta.icon, Fields: []Field{}}
		collectFields(meta.id, sectionType, fields, &section.Fields)
		schema.Sections = append(schema.Sections, section)
	}
	return schema
}

// collectFields 递归展开结构体；allowed 为 nil 表示父级已整体允许，包含全部子字段。
func collectFields(prefix string, t reflect.Type, allowed map[string]bool, out *[]Field) {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		name := yamlName(sf)
		if name == "" || name == "-" || allowed != nil && !allowed[name] {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if sf.Type.Kind() == reflect.Struct && sf.Type != durationType {
			collectFields(path, sf.Type, nil, out)
			continue
		}
		field := Field{Path: path, Label: path, Type: inferredType(sf.Type)}
		if meta, ok := fieldMetaByPath[path]; ok {
			if meta.label != "" {
				field.Label = meta.label
			}
			field.Description = meta.description
			field.Group = meta.group
			if meta.typ != "" {
				field.Type = meta.typ
			}
			field.Options = meta.options
			field.Min = meta.min
			field.Max = meta.max
			field.Unit = meta.unit
			field.ManagedBy = meta.managedBy
			field.Secret = meta.secret
		}
		*out = append(*out, field)
	}
}

func yamlName(sf reflect.StructField) string {
	return strings.Split(sf.Tag.Get("yaml"), ",")[0]
}

// yamlFieldType 按 yaml 标签名查找结构体字段类型。
func yamlFieldType(t reflect.Type, name string) (reflect.Type, bool) {
	for i := 0; i < t.NumField(); i++ {
		if yamlName(t.Field(i)) == name {
			return t.Field(i).Type, true
		}
	}
	return nil, false
}

// inferredType 把 Go 字段类型映射为前端可用的控件类型。
func inferredType(t reflect.Type) string {
	if t == durationType {
		return "duration"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "int"
	case reflect.Float32, reflect.Float64:
		return "float"
	case reflect.String:
		return "string"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Struct {
			return "mirror_list"
		}
		return "string_list"
	}
	return "string"
}
