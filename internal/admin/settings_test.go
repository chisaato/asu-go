package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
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
