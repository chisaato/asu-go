package cli

import (
	"net/http"

	"github.com/chisaato/asu-go/internal/mods"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// modsPreviewRequest 描述一次假设的构建请求，用于查看会触发哪些 Mod。
type modsPreviewRequest struct {
	Distro       string   `json:"distro"`
	Version      string   `json:"version"`
	Target       string   `json:"target"`
	Profile      string   `json:"profile"`
	Packages     []string `json:"packages"`
	Filesystem   string   `json:"filesystem"`
	KernelSizeMB int      `json:"kernel_size_mb"`
	ModsDisabled []string `json:"mods_disabled"`
}

type modsPreviewEffects struct {
	Mirrors []mods.Mirror     `json:"mirrors"`
	Config  []mods.ConfigEdit `json:"config"`
	Script  []string          `json:"script"`
}

type modsPreviewApplied struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Effects modsPreviewEffects `json:"effects"`
}

type modsPreviewSkipped struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type modsPreviewResponse struct {
	Applied []modsPreviewApplied `json:"applied"`
	Skipped []modsPreviewSkipped `json:"skipped"`
	Mirrors []mods.Mirror        `json:"mirrors"`
	Config  []mods.ConfigEdit    `json:"config"`
}

// modsMatch 是匹配条件的 JSON 形态；空列表表示该维度不限制。
type modsMatch struct {
	Distros     []string `json:"distros"`
	Targets     []string `json:"targets"`
	Profiles    []string `json:"profiles"`
	Packages    []string `json:"packages"`
	Filesystems []string `json:"filesystems"`
}

func matchResponse(match mods.Match) modsMatch {
	return modsMatch{
		Distros:     nonNil(match.Distros),
		Targets:     nonNil(match.Targets),
		Profiles:    nonNil(match.Profiles),
		Packages:    nonNil(match.Packages),
		Filesystems: nonNil(match.Filesystems),
	}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// registerModsPreview 挂载后台的 Mod 列表、开关与预览接口。
func registerModsPreview(group *gin.RouterGroup, provider *settings.Provider, listen string, logger *zap.Logger) {
	group.GET("/mods", func(c *gin.Context) {
		enabled, err := provider.Mods(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		type item struct {
			ID          string    `json:"id"`
			Name        string    `json:"name"`
			Description string    `json:"description"`
			Enabled     bool      `json:"enabled"`
			When        modsMatch `json:"when"`
			Changes     []string  `json:"changes"`
		}
		items := make([]item, 0, len(mods.Registry()))
		for _, mod := range mods.Registry() {
			items = append(items, item{
				ID: mod.ID, Name: mod.Name, Description: mod.Description,
				Enabled: enabled.Enabled[mod.ID], When: matchResponse(mod.When), Changes: mod.Changes,
			})
		}
		c.JSON(http.StatusOK, gin.H{"mods": items})
	})
	group.PUT("/mods/:id", func(c *gin.Context) {
		id := c.Param("id")
		known := false
		for _, mod := range mods.Registry() {
			if mod.ID == id {
				known = true
				break
			}
		}
		if !known {
			c.JSON(http.StatusNotFound, gin.H{"error": "未知的 Mod"})
			return
		}
		var request struct {
			Enabled *bool `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&request); err != nil || request.Enabled == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的请求体"})
			return
		}
		if err := provider.SetModEnabled(c.Request.Context(), id, *request.Enabled); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": id, "enabled": *request.Enabled})
	})
	group.POST("/mods/preview", func(c *gin.Context) {
		var request modsPreviewRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的请求体"})
			return
		}
		ctx := c.Request.Context()
		runnerSettings, err := provider.Runner(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		cache, err := provider.MirrorCache(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		modsEnabled, err := provider.Mods(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		mirrors := make([]mods.Mirror, 0, len(runnerSettings.Mirrors))
		for _, mirror := range runnerSettings.Mirrors {
			mirrors = append(mirrors, mods.Mirror{From: mirror.From, To: mirror.To})
		}
		cacheURL, _ := resolveMirrorCacheURL(cache.URL, listen, logger)
		plan := mods.Plan(mods.Input{
			Distribution:       request.Distro,
			Version:            request.Version,
			Target:             request.Target,
			Profile:            request.Profile,
			Packages:           request.Packages,
			Filesystem:         request.Filesystem,
			KernelSizeMB:       request.KernelSizeMB,
			Mirrors:            mirrors,
			MirrorCacheEnabled: cache.Enabled,
			MirrorCacheURL:     cacheURL,
		}, mods.Options{Enabled: modsEnabled.Enabled, Disabled: request.ModsDisabled})
		response := modsPreviewResponse{
			Applied: make([]modsPreviewApplied, 0, len(plan.Applied)),
			Skipped: make([]modsPreviewSkipped, 0, len(plan.Skipped)),
			Mirrors: plan.Mirrors(),
			Config:  plan.ConfigEdits(),
		}
		for _, applied := range plan.Applied {
			response.Applied = append(response.Applied, modsPreviewApplied{
				ID:   applied.ID,
				Name: applied.Name,
				Effects: modsPreviewEffects{
					Mirrors: applied.Effects.Mirrors,
					Config:  applied.Effects.Config,
					Script:  applied.Effects.Script,
				},
			})
		}
		for _, skipped := range plan.Skipped {
			response.Skipped = append(response.Skipped, modsPreviewSkipped{ID: skipped.ID, Name: skipped.Name, Reason: skipped.Reason})
		}
		c.JSON(http.StatusOK, response)
	})
}
