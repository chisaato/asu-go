package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
)

func TestJobTimeoutEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := database.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}

	store := &settings.Store{DB: database.DB}
	router := gin.New()
	RegisterSettingsWrite(router.Group("/admin/api"), store, 10*time.Minute)

	get := func() (int, JobTimeoutResponse) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/api/settings/job-timeout", nil))
		var res JobTimeoutResponse
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, res
	}

	code, res := get()
	if code != http.StatusOK || res.JobTimeout != "10m0s" || res.Configured {
		t.Fatalf("未设置时应回退配置值: %d %+v", code, res)
	}

	put := func(body string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/admin/api/settings/job-timeout", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w.Code
	}

	if code := put(`{"job_timeout":"25m"}`); code != http.StatusOK {
		t.Fatalf("设置应成功: %d", code)
	}
	code, res = get()
	if code != http.StatusOK || res.JobTimeout != "25m0s" || !res.Configured {
		t.Fatalf("应读到持久化值: %d %+v", code, res)
	}

	for _, invalid := range []string{`{"job_timeout":"0s"}`, `{"job_timeout":"abc"}`, `{}`} {
		if code := put(invalid); code != http.StatusUnprocessableEntity {
			t.Fatalf("无效值应被拒绝: %s -> %d", invalid, code)
		}
	}
}

type overlayReply struct {
	Configured bool            `json:"configured"`
	Values     map[string]any  `json:"values"`
	Effective  map[string]any  `json:"effective"`
	SecretsSet []string        `json:"secrets_set"`
	Schema     settings.Schema `json:"schema"`
}

func newOverlayRouter(t *testing.T) (*gin.Engine, *settings.Store, *config.Config) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	store := &settings.Store{DB: database.DB}
	cfg := config.Default()
	router := gin.New()
	RegisterConfigSettings(router.Group("/admin/api"), store, &cfg)
	return router, store, &cfg
}

func getOverlay(t *testing.T, router *gin.Engine) overlayReply {
	t.Helper()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/api/settings/overlay", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET overlay 失败: %d %s", w.Code, w.Body.String())
	}
	var res overlayReply
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func putOverlay(t *testing.T, router *gin.Engine, values map[string]any) (int, overlayReply) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"values": values})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/admin/api/settings/overlay", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	var res overlayReply
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, res
}

// jsonShape 把期望值过一遍 JSON，与响应解码后的 map[string]any 可比。
func jsonShape(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOverlayRoundTrip(t *testing.T) {
	router, _, _ := newOverlayRouter(t)

	initial := getOverlay(t, router)
	if initial.Configured || len(initial.Values) != 0 || len(initial.Schema.Sections) == 0 {
		t.Fatalf("初始状态应为未配置: %+v", initial)
	}
	if _, ok := initial.Effective["queue.max_concurrent_builds"]; !ok {
		t.Fatal("effective 应包含全部 schema 字段")
	}

	want := map[string]any{
		"queue.max_concurrent_builds": 4,
		"cleaner.interval":            "15m",
		"runtime.cpus":                2.5,
		"runner.mirrors": []any{
			map[string]any{"from": "https://downloads.openwrt.org/", "to": "https://mirrors.ustc.edu.cn/openwrt/"},
		},
	}
	code, saved := putOverlay(t, router, want)
	if code != http.StatusOK {
		t.Fatalf("保存应成功: %d", code)
	}
	if !saved.Configured {
		t.Fatal("保存后 configured 应为 true")
	}

	got := getOverlay(t, router)
	if !reflect.DeepEqual(got.Values, jsonShape(t, want)) {
		t.Fatalf("GET 回读不一致:\nwant %#v\ngot  %#v", jsonShape(t, want), got.Values)
	}
}

func TestOverlayRejectsInvalidValues(t *testing.T) {
	router, _, _ := newOverlayRouter(t)
	for _, values := range []map[string]any{
		{"runtime.pull_policy": "bogus"},
		{"diagnostics.max_kept": -1},
		{"metadata.cache_ttl": "abc"},
	} {
		if code, _ := putOverlay(t, router, values); code != http.StatusUnprocessableEntity {
			t.Errorf("无效值应返回 422: %#v -> %d", values, code)
		}
	}
}

func TestOverlayRejectsUnknownAndManagedPaths(t *testing.T) {
	router, _, _ := newOverlayRouter(t)
	if code, _ := putOverlay(t, router, map[string]any{"queue.not_exist": 1}); code != http.StatusUnprocessableEntity {
		t.Fatalf("未知路径应返回 422: %d", code)
	}

	body, _ := json.Marshal(map[string]any{"values": map[string]any{"queue.job_timeout": "30m"}})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/admin/api/settings/overlay", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("job_timeout 应返回 422: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "job-timeout") {
		t.Fatalf("错误应提示 job-timeout 端点: %s", w.Body.String())
	}
}

func TestOverlaySecretMerge(t *testing.T) {
	router, store, _ := newOverlayRouter(t)
	ctx := context.Background()

	if code, _ := putOverlay(t, router, map[string]any{"admin.oidc.client_secret": "s3cr3t"}); code != http.StatusOK {
		t.Fatalf("保存 secret 应成功: %d", code)
	}
	res := getOverlay(t, router)
	if _, leaked := res.Values["admin.oidc.client_secret"]; leaked {
		t.Fatal("values 不应回显 secret")
	}
	if !reflect.DeepEqual(res.SecretsSet, []string{"admin.oidc.client_secret"}) {
		t.Fatalf("secrets_set 应列出已设置的 secret: %#v", res.SecretsSet)
	}
	if res.Effective["admin.oidc.client_secret"] != "" {
		t.Fatal("effective 中的 secret 应置空")
	}

	if code, _ := putOverlay(t, router, map[string]any{"queue.max_pending_jobs": 100}); code != http.StatusOK {
		t.Fatalf("第二次保存应成功: %d", code)
	}
	raw, ok, err := store.Config(ctx)
	if err != nil || !ok {
		t.Fatalf("覆盖应存在: %v %v", ok, err)
	}
	stored, err := settings.DecodeOverlay(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := settings.LookupPath(stored, "admin.oidc.client_secret"); got != "s3cr3t" {
		t.Fatalf("未提交 secret 时应保留旧值: %#v", got)
	}
}

func TestOverlayDelete(t *testing.T) {
	router, store, _ := newOverlayRouter(t)
	if code, _ := putOverlay(t, router, map[string]any{"queue.max_pending_jobs": 50}); code != http.StatusOK {
		t.Fatalf("保存应成功: %d", code)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/admin/api/settings/overlay", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"configured":false`) {
		t.Fatalf("删除应成功: %d %s", w.Code, w.Body.String())
	}
	if _, ok, err := store.Config(context.Background()); err != nil || ok {
		t.Fatalf("kv 键应被删除: %v %v", ok, err)
	}
	if res := getOverlay(t, router); res.Configured || len(res.Values) != 0 {
		t.Fatalf("删除后应为未配置: %+v", res)
	}
}

func TestOverlayLegacyJobTimeoutIsDroppedOnSave(t *testing.T) {
	router, store, _ := newOverlayRouter(t)
	ctx := context.Background()
	if err := store.SetConfig(ctx, []byte("queue:\n  job_timeout: 30m\n")); err != nil {
		t.Fatal(err)
	}
	res := getOverlay(t, router)
	if got := res.Values["queue.job_timeout"]; got != "30m" {
		t.Fatalf("旧覆盖中的 job_timeout 应照常显示: %#v", got)
	}

	if code, _ := putOverlay(t, router, map[string]any{"queue.max_pending_jobs": 50}); code != http.StatusOK {
		t.Fatalf("保存应成功: %d", code)
	}
	raw, ok, err := store.Config(ctx)
	if err != nil || !ok {
		t.Fatalf("覆盖应存在: %v %v", ok, err)
	}
	stored, err := settings.DecodeOverlay(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := settings.LookupPath(stored, "queue.job_timeout"); found {
		t.Fatal("保存后 job_timeout 应被移除")
	}
}
