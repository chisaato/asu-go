package mirrorcache

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
)

// rewriteTransport 把上游请求重写到测试服务器，测试不访问真实网络。
type rewriteTransport struct {
	target *url.URL
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = ""
	return http.DefaultTransport.RoundTrip(clone)
}

// fakeUpstream 是可变的测试上游：内容、ETag、状态码和延迟都能在请求之间修改。
type fakeUpstream struct {
	mu      sync.Mutex
	content string
	etag    string
	status  int
	delay   time.Duration
	hits    int
	lastINM string
}

func (u *fakeUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.hits++
	u.lastINM = r.Header.Get("If-None-Match")
	content, etag, status, delay := u.content, u.etag, u.status, u.delay
	u.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}
	if status != 0 {
		http.Error(w, "upstream failure", status)
		return
	}
	if etag != "" {
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, content)
}

func (u *fakeUpstream) set(fn func(*fakeUpstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	fn(u)
}

func (u *fakeUpstream) hitCount() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.hits
}

func (u *fakeUpstream) lastIfNoneMatch() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.lastINM
}

// fakeSettings 是可变的运行期设置提供者。
type fakeSettings struct {
	mu     sync.Mutex
	values SettingsValues
	err    error
	calls  int
}

func (f *fakeSettings) MirrorCacheSettings(_ context.Context) (SettingsValues, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.values, f.err
}

func (f *fakeSettings) set(values SettingsValues, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values, f.err = values, err
}

func (f *fakeSettings) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// newCache 启动测试上游并构造缓存，默认白名单为 mirror.test。
func newCache(t *testing.T, up *fakeUpstream, mutate func(*Options)) *Cache {
	t.Helper()
	up.set(func(u *fakeUpstream) {
		u.hits = 0
		u.lastINM = ""
	})
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("解析测试服务器地址: %v", err)
	}
	opts := Options{
		Dir:           t.TempDir(),
		UpstreamHosts: []string{"mirror.test"},
		Client:        &http.Client{Transport: rewriteTransport{target: target}},
		Logger:        zap.NewNop(),
	}
	if mutate != nil {
		mutate(&opts)
	}
	c, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func doRequest(t *testing.T, c *Cache, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestMissThenHit(t *testing.T) {
	up := &fakeUpstream{content: "hello", etag: `"v1"`}
	c := newCache(t, up, nil)
	target := "http://asu.local/mirror/mirror.test/releases/23.05.3/Packages.gz"

	rec := doRequest(t, c, http.MethodGet, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("首次请求状态 = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("首次请求 body = %q, want %q", rec.Body.String(), "hello")
	}
	if got := rec.Header().Get(cacheHeader); got != "MISS" {
		t.Fatalf("首次请求 %s = %q, want MISS", cacheHeader, got)
	}

	// 主机名大小写不敏感，第二次请求应直接命中本地缓存。
	rec = doRequest(t, c, http.MethodGet, "http://asu.local/mirror/MIRROR.TEST/releases/23.05.3/Packages.gz")
	if got := rec.Header().Get(cacheHeader); got != "HIT" {
		t.Fatalf("第二次请求 %s = %q, want HIT", cacheHeader, got)
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("第二次请求 body = %q, want %q", rec.Body.String(), "hello")
	}
	if got := up.hitCount(); got != 1 {
		t.Fatalf("上游请求次数 = %d, want 1", got)
	}
}

func TestRevalidateNotModified(t *testing.T) {
	up := &fakeUpstream{content: "index", etag: `"v1"`}
	now := time.Unix(1_700_000_000, 0)
	c := newCache(t, up, func(o *Options) { o.IndexTTL = time.Minute })
	c.now = func() time.Time { return now }
	target := "http://asu.local/mirror/mirror.test/releases/Packages"

	doRequest(t, c, http.MethodGet, target)

	now = now.Add(2 * time.Minute)
	rec := doRequest(t, c, http.MethodGet, target)
	if rec.Body.String() != "index" {
		t.Fatalf("条件请求 body = %q, want %q", rec.Body.String(), "index")
	}
	if got := up.lastIfNoneMatch(); got != `"v1"` {
		t.Fatalf("If-None-Match = %q, want %q", got, `"v1"`)
	}

	// 304 刷新了 fetched_at，紧接着的请求命中且不再回源。
	doRequest(t, c, http.MethodGet, target)
	if got := up.hitCount(); got != 2 {
		t.Fatalf("上游请求次数 = %d, want 2", got)
	}
}

func TestRevalidateChanged(t *testing.T) {
	up := &fakeUpstream{content: "old", etag: `"v1"`}
	now := time.Unix(1_700_000_000, 0)
	c := newCache(t, up, func(o *Options) { o.IndexTTL = time.Minute })
	c.now = func() time.Time { return now }
	target := "http://asu.local/mirror/mirror.test/releases/Packages"

	doRequest(t, c, http.MethodGet, target)

	up.set(func(u *fakeUpstream) {
		u.content = "new"
		u.etag = `"v2"`
	})
	now = now.Add(2 * time.Minute)

	rec := doRequest(t, c, http.MethodGet, target)
	if rec.Body.String() != "new" {
		t.Fatalf("更新后 body = %q, want %q", rec.Body.String(), "new")
	}
	if got := rec.Header().Get(cacheHeader); got != "MISS" {
		t.Fatalf("%s = %q, want MISS", cacheHeader, got)
	}
	if got := up.hitCount(); got != 2 {
		t.Fatalf("上游请求次数 = %d, want 2", got)
	}
}

func TestStaleWhenUpstreamFails(t *testing.T) {
	up := &fakeUpstream{content: "old", etag: `"v1"`}
	now := time.Unix(1_700_000_000, 0)
	c := newCache(t, up, func(o *Options) { o.IndexTTL = time.Minute })
	c.now = func() time.Time { return now }
	target := "http://asu.local/mirror/mirror.test/releases/Packages"

	doRequest(t, c, http.MethodGet, target)

	up.set(func(u *fakeUpstream) { u.status = http.StatusForbidden })
	now = now.Add(2 * time.Minute)

	rec := doRequest(t, c, http.MethodGet, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态 = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "old" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "old")
	}
	if got := rec.Header().Get(cacheHeader); got != "STALE" {
		t.Fatalf("%s = %q, want STALE", cacheHeader, got)
	}
}

func TestPassthroughWithoutCache(t *testing.T) {
	up := &fakeUpstream{status: http.StatusForbidden}
	c := newCache(t, up, nil)

	rec := doRequest(t, c, http.MethodGet, "http://asu.local/mirror/mirror.test/blocked.apk")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("状态 = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "upstream failure") {
		t.Fatalf("body = %q, 应透传上游错误内容", rec.Body.String())
	}
}

func TestHostMethodAndHead(t *testing.T) {
	up := &fakeUpstream{content: "head-content", etag: `"h1"`}
	c := newCache(t, up, nil)
	target := "http://asu.local/mirror/mirror.test/a.apk"

	if rec := doRequest(t, c, http.MethodGet, "http://asu.local/mirror/other.test/a.apk"); rec.Code != http.StatusNotFound {
		t.Fatalf("白名单外主机状态 = %d, want 404", rec.Code)
	}
	if rec := doRequest(t, c, http.MethodPost, target); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 状态 = %d, want 405", rec.Code)
	}

	// 无缓存时 HEAD 只转发头部，不写缓存。
	rec := doRequest(t, c, http.MethodHead, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD 状态 = %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("HEAD body 长度 = %d, want 0", rec.Body.Len())
	}
	hits := up.hitCount()

	doRequest(t, c, http.MethodGet, target)
	rec = doRequest(t, c, http.MethodHead, target)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("缓存后 HEAD 状态 = %d, body 长度 = %d, want 200/0", rec.Code, rec.Body.Len())
	}
	if got, want := rec.Header().Get("Content-Length"), strconv.Itoa(len("head-content")); got != want {
		t.Fatalf("HEAD Content-Length = %q, want %q", got, want)
	}
	if got := up.hitCount(); got != hits+1 {
		t.Fatalf("上游请求次数 = %d, want %d（缓存的 HEAD 不应回源）", got, hits+1)
	}
}

func TestTTLClassification(t *testing.T) {
	indexTTL, fileTTL := time.Minute, time.Hour
	cases := []struct {
		path string
		want time.Duration
	}{
		{"releases/23.05.3/targets/x/packages/base-files_1.0.apk", fileTTL},
		{"releases/23.05.3/targets/x/packages/luci.ipk", fileTTL},
		{"releases/23.05.3/targets/x/kernel.bin", fileTTL},
		{"releases/23.05.3/targets/x/openwrt-squashfs.img.gz", fileTTL},
		{"releases/23.05.3/targets/x/archive.tar.zst", fileTTL},
		{"releases/23.05.3/targets/x/profiles.manifest", fileTTL},
		{"releases/23.05.3/targets/x/Packages.gz", indexTTL},
		{"releases/23.05.3/targets/x/Packages", indexTTL},
		{"releases/23.05.3/targets/x/Packages.sig", indexTTL},
		{"releases/23.05.3/targets/x/packages.adb", indexTTL},
		{"releases/23.05.3/targets/x/index.json", indexTTL},
		{"releases/23.05.3/targets/x/sha256sums", indexTTL},
	}
	for _, tc := range cases {
		if got := classifyTTL(tc.path, indexTTL, fileTTL); got != tc.want {
			t.Errorf("classifyTTL(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestLRUEviction(t *testing.T) {
	up := &fakeUpstream{content: strings.Repeat("a", 100)}
	c := newCache(t, up, func(o *Options) { o.MaxBytes = 150 })

	doRequest(t, c, http.MethodGet, "http://asu.local/mirror/mirror.test/a.apk")
	firstKey := keyFor("https://mirror.test/a.apk")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(c.dataPath(firstKey), old, old); err != nil {
		t.Fatalf("调整 mtime: %v", err)
	}

	up.set(func(u *fakeUpstream) { u.content = strings.Repeat("b", 100) })
	doRequest(t, c, http.MethodGet, "http://asu.local/mirror/mirror.test/b.apk")

	if _, err := os.Stat(c.dataPath(firstKey)); !os.IsNotExist(err) {
		t.Fatalf("最旧的数据文件应被删除, stat err = %v", err)
	}
	if _, err := os.Stat(c.metaPath(firstKey)); !os.IsNotExist(err) {
		t.Fatalf("最旧的元数据文件应被删除, stat err = %v", err)
	}
	if _, err := os.Stat(c.dataPath(keyFor("https://mirror.test/b.apk"))); err != nil {
		t.Fatalf("最新的数据文件应保留: %v", err)
	}
}

func TestSingleFlight(t *testing.T) {
	up := &fakeUpstream{content: "slow"}
	up.set(func(u *fakeUpstream) { u.delay = 50 * time.Millisecond })
	c := newCache(t, up, nil)
	target := "http://asu.local/mirror/mirror.test/slow.apk"

	const n = 5
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- doRequest(t, c, http.MethodGet, target)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	if got := up.hitCount(); got != 1 {
		t.Fatalf("上游请求次数 = %d, want 1（single-flight）", got)
	}
	for rec := range results {
		if rec.Code != http.StatusOK || rec.Body.String() != "slow" {
			t.Fatalf("并发响应 = %d/%q, want 200/%q", rec.Code, rec.Body.String(), "slow")
		}
	}
}

func TestSettingsProvider(t *testing.T) {
	up := &fakeUpstream{content: "index", etag: `"v1"`}
	settings := &fakeSettings{values: SettingsValues{IndexTTL: time.Nanosecond}}
	c := newCache(t, up, func(o *Options) {
		o.IndexTTL = time.Hour
		o.Settings = settings
	})
	target := "http://asu.local/mirror/mirror.test/releases/Packages"

	doRequest(t, c, http.MethodGet, target)

	// 静态 TTL 是一小时，但 provider 给了 1ns，第二次请求已过期并条件回源。
	rec := doRequest(t, c, http.MethodGet, target)
	if rec.Body.String() != "index" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "index")
	}
	if got := up.hitCount(); got != 2 {
		t.Fatalf("上游请求次数 = %d, want 2（provider TTL 生效）", got)
	}

	// 两次请求之间改 TTL：下一次请求直接命中。
	settings.set(SettingsValues{IndexTTL: time.Hour}, nil)
	rec = doRequest(t, c, http.MethodGet, target)
	if got := rec.Header().Get(cacheHeader); got != "HIT" {
		t.Fatalf("%s = %q, want HIT", cacheHeader, got)
	}
	if got := up.hitCount(); got != 2 {
		t.Fatalf("上游请求次数 = %d, want 2", got)
	}

	// provider 报错：回退到静态 TTL（一小时），仍然命中。
	settings.set(SettingsValues{}, fmt.Errorf("settings unavailable"))
	rec = doRequest(t, c, http.MethodGet, target)
	if got := rec.Header().Get(cacheHeader); got != "HIT" {
		t.Fatalf("%s = %q, want HIT（回退静态 TTL）", cacheHeader, got)
	}
	if got := up.hitCount(); got != 2 {
		t.Fatalf("上游请求次数 = %d, want 2", got)
	}

	if got := settings.callCount(); got != 4 {
		t.Fatalf("provider 调用次数 = %d, want 4（每个请求一次）", got)
	}
}
