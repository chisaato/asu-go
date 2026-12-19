package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// fakeAdminSettings 允许运行中修改返回值，证明每次调用都重新读取。
type fakeAdminSettings struct {
	mu    sync.Mutex
	value settings.AdminSettings
	err   error
	calls int
}

func (f *fakeAdminSettings) Admin(context.Context) (settings.AdminSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.value, f.err
}
func (f *fakeAdminSettings) set(value settings.AdminSettings) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.value = value
}
func (f *fakeAdminSettings) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}
func (f *fakeAdminSettings) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestAuthReadsRuntimeSettings(t *testing.T) {
	cfg := sessionConfig(t)
	provider := &fakeAdminSettings{value: settings.AdminSettings{
		SessionTTL: 2 * time.Hour, AccessTokenTTL: time.Minute, RefreshTokenTTL: time.Hour, RefreshAbsoluteTTL: 2 * time.Hour,
	}}
	s, err := newSessions(cfg, zap.NewNop(), WithAuthSettings(provider))
	if err != nil {
		t.Fatal(err)
	}
	values := s.authValues(context.Background())
	if values.sessionTTL != 2*time.Hour || values.accessTTL != time.Minute || values.refreshTTL != time.Hour || values.refreshAbsoluteTTL != 2*time.Hour {
		t.Fatalf("应使用运行时配置: %+v", values)
	}

	// 同一对象在两次调用之间改值，第二次立即生效。
	provider.set(settings.AdminSettings{SessionTTL: 3 * time.Hour, AccessTokenTTL: 2 * time.Minute, RefreshTokenTTL: 2 * time.Hour, RefreshAbsoluteTTL: 3 * time.Hour})
	values = s.authValues(context.Background())
	if values.sessionTTL != 3*time.Hour || values.accessTTL != 2*time.Minute || values.refreshTTL != 2*time.Hour || values.refreshAbsoluteTTL != 3*time.Hour {
		t.Fatalf("应读取最新值: %+v", values)
	}

	// 读取失败回退构造时的静态值。
	provider.fail(errors.New("boom"))
	values = s.authValues(context.Background())
	if values.sessionTTL != cfg.SessionTTL || values.accessTTL != 15*time.Minute {
		t.Fatalf("应回退静态值: %+v", values)
	}
	if provider.callCount() < 3 {
		t.Fatalf("每次都应读取: %d", provider.callCount())
	}
}

func TestOIDCConfigReadPerRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := sessionConfig(t)
	provider := &fakeAdminSettings{value: settings.AdminSettings{
		OIDC: settings.OIDCSettings{Enabled: true, Issuer: "https://issuer.example", ClientID: "client", ButtonText: "第一次"},
	}}
	router := gin.New()
	if _, err := RegisterAuth(router, cfg, zap.NewNop(), WithAuthSettings(provider)); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		w := sessionRequest(router, "GET", "/admin/api/auth/config", "", nil, "")
		if w.Code != 200 {
			t.Fatalf("auth config: %d %s", w.Code, w.Body)
		}
		var body struct {
			Enabled    bool   `json:"oidc_enabled"`
			ButtonText string `json:"oidc_button_text"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.Enabled {
			t.Fatal("OIDC 应为启用")
		}
		return body.ButtonText
	}
	if got := read(); got != "第一次" {
		t.Fatalf("按钮文案: %q", got)
	}
	provider.set(settings.AdminSettings{OIDC: settings.OIDCSettings{Enabled: true, Issuer: "https://issuer.example", ClientID: "client", ButtonText: "第二次"}})
	if got := read(); got != "第二次" {
		t.Fatalf("OIDC 配置应按请求重新读取: %q", got)
	}
	if provider.callCount() < 2 {
		t.Fatalf("provider 应被再次调用: %d", provider.callCount())
	}
}

func apiTokenRouter(t *testing.T) (*gin.Engine, *AuthStore) {
	t.Helper()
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
	router := gin.New()
	if _, err := RegisterAuth(router, config.Admin{SessionSecret: "test-secret", SessionTTL: time.Hour}, zap.NewNop(), WithDB(database.DB)); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewAuthStore(database.DB).CreateFirstUser(ctx, "alice", string(hash)); err != nil {
		t.Fatal(err)
	}
	return router, NewAuthStore(database.DB)
}

func loginCookie(t *testing.T, router *gin.Engine) *http.Cookie {
	t.Helper()
	w := sessionRequest(router, "POST", "/admin/api/login", `{"name":"alice","password":"correct"}`, nil, "")
	if w.Code != 200 {
		t.Fatalf("登录: %d %s", w.Code, w.Body)
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == accessTokenCookie {
			return cookie
		}
	}
	t.Fatal("缺少访问令牌 Cookie")
	return nil
}

func bearerRequest(router *gin.Engine, method, path, token string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestAPITokenLifecycle(t *testing.T) {
	router, store := apiTokenRouter(t)
	access := loginCookie(t, router)
	w := sessionRequest(router, "POST", "/admin/api/tokens", `{"name":"cli"}`, access, "asu-admin")
	if w.Code != 201 {
		t.Fatalf("创建 Token: %d %s", w.Code, w.Body)
	}
	var created struct {
		Token  string `json:"token"`
		ID     string `json:"id"`
		Prefix string `json:"prefix"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, APITokenPrefix) || created.ID == "" || !strings.HasPrefix(created.Token, created.Prefix) {
		t.Fatalf("创建结果: %+v", created)
	}

	// Bearer 认证不依赖 Cookie，写操作也不要求 CSRF 头。
	w = bearerRequest(router, "POST", "/admin/api/tokens", created.Token, `{"name":"second"}`)
	if w.Code != 201 {
		t.Fatalf("Bearer 写请求: %d %s", w.Code, w.Body)
	}

	// 列表不含明文与哈希。
	w = bearerRequest(router, "GET", "/admin/api/tokens", created.Token, "")
	if w.Code != 200 {
		t.Fatalf("列表: %d %s", w.Code, w.Body)
	}
	body := w.Body.String()
	if strings.Contains(body, created.Token) || strings.Contains(body, HashToken(created.Token)) {
		t.Fatalf("列表泄漏敏感值: %s", body)
	}
	if !strings.Contains(body, created.ID) {
		t.Fatalf("列表缺少元数据: %s", body)
	}

	// 使用后刷新 last_used_at。
	var lastUsed *time.Time
	tokens, err := store.ListAPITokens(context.Background(), userIDFor(t, store, "alice"))
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range tokens {
		if token.ID == created.ID {
			lastUsed = token.LastUsedAt
		}
	}
	if lastUsed == nil {
		t.Fatal("last_used_at 未更新")
	}

	// 撤销后立即失效。
	if w := bearerRequest(router, "DELETE", "/admin/api/tokens/"+created.ID, created.Token, ""); w.Code != 204 {
		t.Fatalf("撤销: %d %s", w.Code, w.Body)
	}
	if w := bearerRequest(router, "GET", "/admin/api/me", created.Token, ""); w.Code != 401 {
		t.Fatalf("撤销后仍可认证: %d", w.Code)
	}
	// 重复撤销返回 404。
	if w := bearerRequest(router, "DELETE", "/admin/api/tokens/"+created.ID, created.Token, ""); w.Code != 401 {
		t.Fatalf("撤销后 Token 不应再通过认证: %d", w.Code)
	}
}

func TestExpiredAPITokenRejected(t *testing.T) {
	router, store := apiTokenRouter(t)
	past := time.Now().Add(-time.Hour)
	plaintext, _, err := store.CreateAPIToken(context.Background(), userIDFor(t, store, "alice"), "expired", &past)
	if err != nil {
		t.Fatal(err)
	}
	if w := bearerRequest(router, "GET", "/admin/api/me", plaintext, ""); w.Code != 401 {
		t.Fatalf("过期 Token 被接受: %d", w.Code)
	}
}

func userIDFor(t *testing.T, store *AuthStore, username string) string {
	t.Helper()
	var id string
	if err := store.db.QueryRow(`SELECT id FROM admin_users WHERE username = ?`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
