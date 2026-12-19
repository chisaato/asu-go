package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/chisaato/asu-go/internal/api"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/chisaato/asu-go/internal/sources"
	"github.com/gin-gonic/gin"
)

type fakeServerSettings struct {
	mu    sync.Mutex
	value settings.ServerSettings
	calls int
}

func (f *fakeServerSettings) Server(context.Context) (settings.ServerSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.value, nil
}
func (f *fakeServerSettings) set(value settings.ServerSettings) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.value = value
}

func TestDistroScopeReadsDefaultPerRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	database, err := db.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	catalog := sources.NewStore(database)
	for _, distribution := range []string{"openwrt", "immortalwrt"} {
		source := sources.NewSource()
		source.Distribution = distribution
		source.Version = "24.10.0"
		source.Branch = "24.10"
		source.Image = "docker.io/library/alpine"
		source.UpstreamURL = "https://example.com"
		source.TagTemplate = "latest"
		source.Targets = map[string]any{"x86/64": "x86_64"}
		if _, err := catalog.Create(ctx, source); err != nil {
			t.Fatal(err)
		}
	}
	provider := &fakeServerSettings{value: settings.ServerSettings{DefaultDistro: "openwrt"}}
	router := gin.New()
	router.Use(api.DistroScopeWithSettings(catalog, "openwrt", provider))
	router.GET("/api/v1/test", func(c *gin.Context) { c.String(http.StatusOK, c.GetString("public_distro")) })
	get := func() string {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/test", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("状态: %d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	if got := get(); got != "openwrt" {
		t.Fatalf("默认发行版: %q", got)
	}
	// 同一中间件在两次请求之间改值，第二次立即生效。
	provider.set(settings.ServerSettings{DefaultDistro: "immortalwrt"})
	if got := get(); got != "immortalwrt" {
		t.Fatalf("应按请求读取最新默认发行版: %q", got)
	}
	if provider.calls < 2 {
		t.Fatalf("provider 应被再次调用: %d", provider.calls)
	}
}
