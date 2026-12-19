package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chisaato/asu-go/internal/settings"
)

func getRegistryValues(t *testing.T, router http.Handler) registryValuesResponse {
	t.Helper()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/api/settings/registry/values", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("读取动态设置失败: %d %s", w.Code, w.Body.String())
	}
	var state registryValuesResponse
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func putRegistryValues(t *testing.T, router http.Handler, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/admin/api/settings/registry/values", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	return w
}

func TestRegistrySchema(t *testing.T) {
	router, _, _ := newRegistryRouter(t)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/api/settings/registry/schema", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("schema: %d", w.Code)
	}
	var schema registrySchemaResponse
	if err := json.Unmarshal(w.Body.Bytes(), &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.Sections) == 0 {
		t.Fatal("schema 不应为空")
	}
	found := false
	secret := false
	for _, section := range schema.Sections {
		for _, field := range section.Fields {
			if field.Key == "queue.job_timeout" {
				found = true
				if field.Kind != settings.KindDuration || field.Default != "10m0s" {
					t.Fatalf("queue.job_timeout 字段不正确: %+v", field)
				}
			}
			if field.Key == "admin.oidc.client_secret" && field.Secret {
				secret = true
			}
		}
	}
	if !found || !secret {
		t.Fatalf("缺少预期字段: job_timeout=%v secret=%v", found, secret)
	}
}

func TestRegistryValuesRoundTrip(t *testing.T) {
	router, store, _ := newRegistryRouter(t)
	initial := getRegistryValues(t, router)
	if initial.Revision == "" {
		t.Fatal("应有 revision")
	}
	if initial.Effective["queue.job_timeout"] != "10m0s" {
		t.Fatalf("默认值不正确: %v", initial.Effective["queue.job_timeout"])
	}

	w := putRegistryValues(t, router, registryWriteRequest{
		Revision: initial.Revision,
		Values: map[string]any{
			"queue.job_timeout":        "45m",
			"admin.oidc.client_secret": "s3cret",
			"runner.mirrors": []any{
				map[string]any{"from": "https://a.example/", "to": "https://b.example/"},
			},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	updated := getRegistryValues(t, router)
	if updated.Values["queue.job_timeout"] != "45m0s" {
		t.Fatalf("保存后值不正确: %v", updated.Values["queue.job_timeout"])
	}
	if _, leaked := updated.Values["admin.oidc.client_secret"]; leaked {
		t.Fatal("secret 不应回显")
	}
	if !updated.SecretsSet["admin.oidc.client_secret"] {
		t.Fatal("secret 应标记为已设置")
	}

	provider := settings.NewProvider(store.DB)
	queue, err := provider.Queue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if queue.JobTimeout.String() != "45m0s" {
		t.Fatalf("provider 应读出新值: %v", queue.JobTimeout)
	}
	adminSettings, err := provider.Admin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if adminSettings.OIDC.ClientSecret != "s3cret" {
		t.Fatalf("provider 应读出 secret: %q", adminSettings.OIDC.ClientSecret)
	}
}

func TestRegistryWriteValidation(t *testing.T) {
	router, _, _ := newRegistryRouter(t)
	state := getRegistryValues(t, router)

	cases := []struct {
		name string
		body registryWriteRequest
		code int
	}{
		{"未知键", registryWriteRequest{Values: map[string]any{"nope.key": 1}}, http.StatusBadRequest},
		{"无效时长", registryWriteRequest{Values: map[string]any{"queue.job_timeout": "abc"}}, http.StatusBadRequest},
		{"低于最小值", registryWriteRequest{Values: map[string]any{"queue.max_concurrent_builds": 0}}, http.StatusBadRequest},
		{"过期 revision", registryWriteRequest{Revision: "stale", Values: map[string]any{"queue.job_timeout": "20m"}}, http.StatusConflict},
	}
	for _, tc := range cases {
		if w := putRegistryValues(t, router, tc.body); w.Code != tc.code {
			t.Fatalf("%s: 期望 %d，得到 %d %s", tc.name, tc.code, w.Code, w.Body.String())
		}
	}

	// 保存后按 revision 重置回默认值。
	w := putRegistryValues(t, router, registryWriteRequest{Revision: state.Revision, Values: map[string]any{"queue.job_timeout": "45m"}})
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d", w.Code)
	}
	state = getRegistryValues(t, router)
	if w := putRegistryValues(t, router, registryWriteRequest{Revision: state.Revision, Reset: []string{"queue.job_timeout"}}); w.Code != http.StatusOK {
		t.Fatalf("重置失败: %d %s", w.Code, w.Body.String())
	}
	state = getRegistryValues(t, router)
	if state.Effective["queue.job_timeout"] != "10m0s" {
		t.Fatalf("重置后应回默认值: %v", state.Effective["queue.job_timeout"])
	}
}

func TestRegistryStartupReadOnly(t *testing.T) {
	router, _, _ := newRegistryRouter(t)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/api/settings/registry/startup", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("startup: %d", w.Code)
	}
	var response struct {
		Entries []startupEntry `json:"entries"`
		Note    string         `json:"note"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Entries) == 0 || response.Note == "" {
		t.Fatal("启动期信息不应为空")
	}
	secret := false
	for _, entry := range response.Entries {
		if entry.Secret && entry.Value == "未设置" {
			secret = true
		}
	}
	if !secret {
		t.Fatal("会话密钥应只显示是否设置")
	}
}
