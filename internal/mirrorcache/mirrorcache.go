// Package mirrorcache 实现 asu-go 内嵌的 HTTP 镜像缓存：把构建容器的 apk/opkg
// 请求反向代理到上游镜像站，并把响应缓存到本地磁盘，避免重复下载索引和包。
package mirrorcache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	// cacheHeader 在响应上标记缓存结果：HIT、MISS、STALE。
	cacheHeader = "X-ASU-Cache"

	defaultMaxBytes int64 = 20 << 30
	defaultIndexTTL       = 10 * time.Minute
	defaultFileTTL        = 720 * time.Hour

	// mirrorPrefix 是镜像代理挂载的路径前缀。
	mirrorPrefix = "/mirror/"
)

// Options 是缓存代理的构造参数；零值字段会退回默认值。
// UpstreamHosts 是构建仓库的官方上游主机，也是允许代理的白名单。
func UpstreamHosts() []string {
	return []string{"downloads.openwrt.org", "downloads.immortalwrt.org"}
}

type Options struct {
	Dir           string        // 缓存目录（如 data_dir/mirror-cache）
	MaxBytes      int64         // LRU 上限，<=0 用 20 GiB
	IndexTTL      time.Duration // 索引类文件 TTL，<=0 用 10 分钟
	FileTTL       time.Duration // 大文件（包/镜像）TTL，<=0 用 720 小时
	UpstreamHosts []string      // 允许代理的上游主机白名单
	Client        *http.Client  // 为空用带 30s 超时的默认客户端
	Logger        *zap.Logger   // 为空用 no-op 日志
	// Settings 可选：在运行期覆盖 TTL 与 LRU 上限；未注入或读取失败时沿用静态值。
	Settings SettingsProvider
}

// SettingsProvider 在运行期提供缓存参数；未注入或失败时沿用 Options 静态值。
type SettingsProvider interface {
	MirrorCacheSettings(ctx context.Context) (SettingsValues, error)
}

// SettingsValues 是可运行期覆盖的缓存参数；零值字段表示沿用静态配置。
type SettingsValues struct {
	IndexTTL time.Duration
	FileTTL  time.Duration
	MaxBytes int64
}

// Cache 是带磁盘缓存的镜像反向代理，实现 http.Handler。
type Cache struct {
	dir      string
	maxBytes int64
	indexTTL time.Duration
	fileTTL  time.Duration
	hosts    map[string]struct{}
	client   *http.Client
	logger   *zap.Logger
	settings SettingsProvider

	// now 可被测试替换，用于控制 TTL 判定。
	now func() time.Time

	mu      sync.Mutex
	flights map[string]*flight

	lruMu sync.Mutex
}

// New 建目录、清理残留临时文件，并做一次启动时的 LRU 清理。
func New(opts Options) (*Cache, error) {
	if opts.Dir == "" {
		return nil, errors.New("mirrorcache: 缓存目录不能为空")
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = defaultMaxBytes
	}
	if opts.IndexTTL <= 0 {
		opts.IndexTTL = defaultIndexTTL
	}
	if opts.FileTTL <= 0 {
		opts.FileTTL = defaultFileTTL
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Second}
	}
	if opts.Logger == nil {
		opts.Logger = zap.NewNop()
	}

	hosts := make(map[string]struct{}, len(opts.UpstreamHosts))
	for _, host := range opts.UpstreamHosts {
		if host = normalizeHost(host); host != "" {
			hosts[host] = struct{}{}
		}
	}

	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("mirrorcache: 创建缓存目录: %w", err)
	}
	c := &Cache{
		dir:      opts.Dir,
		maxBytes: opts.MaxBytes,
		indexTTL: opts.IndexTTL,
		fileTTL:  opts.FileTTL,
		hosts:    hosts,
		client:   opts.Client,
		logger:   opts.Logger,
		settings: opts.Settings,
		now:      time.Now,
		flights:  make(map[string]*flight),
	}
	c.cleanupTemp()
	c.enforceLRU(c.maxBytes)
	return c, nil
}

// ServeHTTP 处理 /mirror/{host}/{rest...} 形式的代理请求。
func (c *Cache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, rest, ok := c.parseUpstream(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 每个请求只读取一次运行期设置，TTL 与 LRU 上限都用这份快照。
	lim := c.limits(r.Context())
	upstream := "https://" + host + "/" + rest
	if q := r.URL.RawQuery; q != "" {
		upstream += "?" + q
	}
	key := keyFor(upstream)
	ttl := c.ttlFor(rest, lim)
	meta := c.loadMeta(key)

	// HEAD 不触发缓存填充：有缓存就回头部，没有就只转发上游头部。
	if r.Method == http.MethodHead {
		if meta != nil {
			label := "HIT"
			if !c.fresh(meta, ttl) {
				label = "STALE"
			}
			if c.serve(w, r, key, meta, label) {
				return
			}
		}
		c.forwardHead(w, r, upstream)
		return
	}

	if meta != nil && c.fresh(meta, ttl) {
		if c.serve(w, r, key, meta, "HIT") {
			return
		}
		c.dropEntry(key)
	}

	call, leader := c.acquire(key)
	if leader {
		// 拿到 single-flight 所有权后重新读取，避免等待期间别的请求已写入。
		meta = c.loadMeta(key)
		if meta != nil && c.fresh(meta, ttl) {
			if c.serve(w, r, key, meta, "HIT") {
				c.finish(key, call, flightResult{entry: meta})
				return
			}
			c.dropEntry(key)
		}
		res := c.refresh(w, r, key, upstream, meta, lim)
		c.finish(key, call, res)
		return
	}

	// 跟随者等待唯一的回源结果。
	select {
	case <-call.done:
	case <-r.Context().Done():
		return
	}
	c.replay(w, r, key, call.res)
}

// parseUpstream 从请求路径解析出白名单内的上游主机与剩余路径；路径保持转义形式。
func (c *Cache) parseUpstream(r *http.Request) (host, rest string, ok bool) {
	p := r.URL.EscapedPath()
	if !strings.HasPrefix(p, mirrorPrefix) {
		return "", "", false
	}
	host, rest, _ = strings.Cut(strings.TrimPrefix(p, mirrorPrefix), "/")
	host = normalizeHost(host)
	if host == "" {
		return "", "", false
	}
	if _, allowed := c.hosts[host]; !allowed {
		return "", "", false
	}
	return host, rest, true
}

// normalizeHost 统一白名单与请求中的主机写法：小写、去掉 scheme 与末尾斜杠。
func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	return strings.TrimSuffix(host, "/")
}

// limits 是一次请求生效的缓存参数快照。
type limits struct {
	maxBytes int64
	indexTTL time.Duration
	fileTTL  time.Duration
}

// limits 读取运行期设置；未注入、读取失败或非正值时回退到静态配置。
func (c *Cache) limits(ctx context.Context) limits {
	l := limits{maxBytes: c.maxBytes, indexTTL: c.indexTTL, fileTTL: c.fileTTL}
	if c.settings == nil {
		return l
	}
	values, err := c.settings.MirrorCacheSettings(ctx)
	if err != nil {
		c.logger.Warn("mirrorcache: 读取运行期设置失败，沿用静态配置", zap.Error(err))
		return l
	}
	if values.IndexTTL > 0 {
		l.indexTTL = values.IndexTTL
	}
	if values.FileTTL > 0 {
		l.fileTTL = values.FileTTL
	}
	if values.MaxBytes > 0 {
		l.maxBytes = values.MaxBytes
	}
	return l
}

// fresh 判断缓存条目是否仍在 TTL 内。
func (c *Cache) fresh(meta *entryMeta, ttl time.Duration) bool {
	return c.now().Sub(meta.FetchedAt) < ttl
}

// flight 是同 URL 并发请求的 single-flight 记录。
type flight struct {
	done chan struct{}
	res  flightResult
}

// flightResult 是回源结果：要么是可供读取的缓存条目，要么是需原样回放的上游响应。
type flightResult struct {
	entry *entryMeta
	stale bool
	pass  *passthrough
}

// passthrough 是未缓存的上游响应，供等待者回放。
type passthrough struct {
	status int
	header http.Header
	body   []byte
}

// acquire 返回该 URL 的 flight；leader 为 true 时由调用者负责回源并 finish。
func (c *Cache) acquire(key string) (f *flight, leader bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.flights[key]; ok {
		return existing, false
	}
	f = &flight{done: make(chan struct{})}
	c.flights[key] = f
	return f, true
}

// finish 发布结果并唤醒等待者。
func (c *Cache) finish(key string, f *flight, res flightResult) {
	f.res = res
	c.mu.Lock()
	delete(c.flights, key)
	c.mu.Unlock()
	close(f.done)
}

// replay 把 leader 的结果写给等待者。
func (c *Cache) replay(w http.ResponseWriter, r *http.Request, key string, res flightResult) {
	switch {
	case res.entry != nil:
		label := "HIT"
		if res.stale {
			label = "STALE"
		}
		if c.serve(w, r, key, res.entry, label) {
			return
		}
		http.Error(w, "cache entry unavailable", http.StatusBadGateway)
	case res.pass != nil:
		writePass(w, res.pass)
	default:
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}
}

// refresh 是 leader 的回源流程：条件请求、写入缓存或返回旧内容，并直接写响应。
func (c *Cache) refresh(w http.ResponseWriter, r *http.Request, key, upstream string, meta *entryMeta, lim limits) flightResult {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstream, nil)
	if err != nil {
		c.logger.Warn("mirrorcache: 构造上游请求失败", zap.String("url", upstream), zap.Error(err))
		http.Error(w, "invalid upstream url", http.StatusBadGateway)
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}
	}
	if meta != nil {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.LastModified != "" {
			req.Header.Set("If-Modified-Since", meta.LastModified)
		}
	}

	resp, err := c.client.Do(req)
	if err != nil {
		if meta != nil {
			c.logger.Warn("mirrorcache: 回源失败，返回旧缓存", zap.String("url", upstream), zap.Error(err))
			if c.serve(w, r, key, meta, "STALE") {
				return flightResult{entry: meta, stale: true}
			}
		}
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotModified && meta != nil:
		meta.FetchedAt = c.now()
		if err := c.saveMeta(key, meta); err != nil {
			c.logger.Warn("mirrorcache: 刷新元数据失败", zap.String("url", upstream), zap.Error(err))
		}
		if c.serve(w, r, key, meta, "HIT") {
			return flightResult{entry: meta}
		}
		http.Error(w, "cache entry unavailable", http.StatusBadGateway)
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}

	case resp.StatusCode == http.StatusOK:
		return c.storeUpstream(w, r, key, upstream, resp, meta, lim)

	default:
		body, _ := io.ReadAll(resp.Body)
		if meta != nil {
			c.logger.Warn("mirrorcache: 上游状态异常，返回旧缓存",
				zap.String("url", upstream), zap.Int("status", resp.StatusCode))
			if c.serve(w, r, key, meta, "STALE") {
				return flightResult{entry: meta, stale: true}
			}
		}
		pass := &passthrough{status: resp.StatusCode, header: resp.Header.Clone(), body: body}
		writePass(w, pass)
		return flightResult{pass: pass}
	}
}

// storeUpstream 把 200 响应边转发给客户端边写入临时文件，成功后原子替换缓存。
func (c *Cache) storeUpstream(w http.ResponseWriter, r *http.Request, key, upstream string, resp *http.Response, old *entryMeta, lim limits) flightResult {
	tmp, err := os.CreateTemp(c.dir, ".tmp-data-*")
	if err != nil {
		c.logger.Error("mirrorcache: 创建临时文件失败", zap.Error(err))
		copyHeaders(w.Header(), resp.Header)
		w.Header().Set(cacheHeader, "MISS")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, resp.Body)
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}
	}
	tmpName := tmp.Name()

	meta := &entryMeta{
		URL:          upstream,
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		ContentType:  resp.Header.Get("Content-Type"),
	}
	h := w.Header()
	if meta.ContentType != "" {
		h.Set("Content-Type", meta.ContentType)
	}
	if resp.ContentLength >= 0 {
		h.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	h.Set(cacheHeader, "MISS")
	w.WriteHeader(http.StatusOK)

	_, copyErr := io.Copy(io.MultiWriter(tmp, w), resp.Body)
	if closeErr := tmp.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		// 响应可能已部分发出，只能保证磁盘上不留下半截数据。
		_ = os.Remove(tmpName)
		if old != nil {
			return flightResult{entry: old, stale: true}
		}
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}
	}

	meta.FetchedAt = c.now()
	if err := c.install(key, tmpName, meta); err != nil {
		_ = os.Remove(tmpName)
		c.logger.Error("mirrorcache: 写入缓存失败", zap.String("url", upstream), zap.Error(err))
		if old != nil {
			return flightResult{entry: old, stale: true}
		}
		return flightResult{pass: &passthrough{status: http.StatusBadGateway}}
	}
	c.enforceLRU(lim.maxBytes)
	return flightResult{entry: meta}
}

// serve 直接从磁盘返回缓存条目；文件不可用时返回 false，由调用者回源。
func (c *Cache) serve(w http.ResponseWriter, r *http.Request, key string, meta *entryMeta, label string) bool {
	f, err := os.Open(c.dataPath(key))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return false
	}

	h := w.Header()
	if meta.ContentType != "" {
		h.Set("Content-Type", meta.ContentType)
	}
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	h.Set(cacheHeader, label)
	if meta.ETag != "" {
		h.Set("ETag", meta.ETag)
	}
	if meta.LastModified != "" {
		h.Set("Last-Modified", meta.LastModified)
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return true
	}
	_, _ = io.Copy(w, f)
	return true
}

// forwardHead 在无缓存时只转发 HEAD 请求，不写入缓存。
func (c *Cache) forwardHead(w http.ResponseWriter, r *http.Request, upstream string) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodHead, upstream, nil)
	if err != nil {
		http.Error(w, "invalid upstream url", http.StatusBadGateway)
		return
	}
	resp, err := c.client.Do(req)
	if err != nil {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	copyHeaders(w.Header(), resp.Header)
	w.Header().Set(cacheHeader, "MISS")
	w.WriteHeader(resp.StatusCode)
}

// writePass 回放未缓存的上游响应。
func writePass(w http.ResponseWriter, p *passthrough) {
	h := w.Header()
	copyHeaders(h, p.header)
	h.Del("Content-Length")
	switch p.status {
	case http.StatusNoContent, http.StatusNotModified:
	default:
		h.Set("Content-Length", strconv.Itoa(len(p.body)))
	}
	w.WriteHeader(p.status)
	if len(p.body) > 0 {
		_, _ = w.Write(p.body)
	}
}

// hopHeaders 是不能在代理中透传的逐跳头部。
var hopHeaders = map[string]struct{}{
	"Connection":          {},
	"Keep-Alive":          {},
	"Proxy-Authenticate":  {},
	"Proxy-Authorization": {},
	"Te":                  {},
	"Trailer":             {},
	"Transfer-Encoding":   {},
	"Upgrade":             {},
}

// copyHeaders 复制头部并跳过逐跳字段。
func copyHeaders(dst, src http.Header) {
	for k, vs := range src {
		if _, hop := hopHeaders[http.CanonicalHeaderKey(k)]; hop {
			continue
		}
		for _, v := range vs {
			dst.Add(k, v)
		}
	}
}
