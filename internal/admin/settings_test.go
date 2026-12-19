package admin

import (
	"context"
	"testing"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
)

func newRegistryRouter(t *testing.T) (*gin.Engine, *settings.Store, *config.Config) {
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
	RegisterRegistrySettings(router.Group("/admin/api"), &cfg, settings.NewProvider(database.DB))
	return router, store, &cfg
}
