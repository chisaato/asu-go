package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/chisaato/asu-go/internal/admin"
	"github.com/chisaato/asu-go/internal/api"
	"github.com/chisaato/asu-go/internal/buildreq"
	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/cors"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/httplog"
	"github.com/chisaato/asu-go/internal/logcontext"
	"github.com/chisaato/asu-go/internal/logging"
	"github.com/chisaato/asu-go/internal/metadata"
	"github.com/chisaato/asu-go/internal/mirrorcache"
	"github.com/chisaato/asu-go/internal/queue"
	"github.com/chisaato/asu-go/internal/runner"
	"github.com/chisaato/asu-go/internal/runtime"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/chisaato/asu-go/internal/sources"
	"github.com/chisaato/asu-go/internal/store"
	"github.com/chisaato/asu-go/internal/stream"
	"github.com/chisaato/asu-go/internal/webui"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

func runServe(parent context.Context, cfg config.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	logger, err := logging.New(cfg.Log)
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()
	logger.Info("生效配置", zap.String("component", "server"), zap.String("version", Version), zap.String("listen", cfg.Server.Listen), zap.String("data_dir", cfg.DataDir), zap.String("engine", cfg.Runtime.Driver), zap.String("socket", cfg.Runtime.Socket), zap.Int("max_concurrent_builds", cfg.Queue.MaxConcurrentBuilds), zap.String("queue_driver", cfg.Queue.Driver), zap.String("store_driver", cfg.Store.Driver), zap.String("stats_driver", cfg.Stats.Driver), zap.String("log_level", cfg.Log.Level), zap.String("log_format", cfg.Log.Format))
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	database, err := db.OpenExisting(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	if err := database.Migrate(ctx); err != nil {
		return err
	}
	settingsProvider := settings.NewProvider(database.DB)
	catalog := sources.NewStore(database)
	if err := catalog.SeedDefaults(ctx); err != nil {
		return err
	}
	_ = catalog.PruneObsolete(ctx)
	defaultDistro := cfg.Server.DefaultDistro
	if serverSettings, err := settingsProvider.Server(ctx); err == nil {
		defaultDistro = serverSettings.DefaultDistro
	} else {
		logger.Warn("读取服务设置失败，回退到启动配置", zap.String("component", "settings"), zap.Error(err))
	}
	if err := api.ValidateCatalog(ctx, catalog, defaultDistro); err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("HTTP 请求处理异常", zap.String("component", "http"), zap.String("request_id", logcontext.RequestID(c.Request.Context())), zap.String("panic_type", fmt.Sprintf("%T", recovered)), zap.Error(errors.New("HTTP handler panic")))
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	})
	router.Use(httplog.HTTP(logger))
	mirrorCache, err := mirrorcache.New(mirrorcache.Options{
		Dir:           filepath.Join(cfg.DataDir, "mirror-cache"),
		MaxBytes:      int64(cfg.MirrorCache.MaxSizeGB) << 30,
		IndexTTL:      cfg.MirrorCache.IndexTTL,
		FileTTL:       cfg.MirrorCache.FileTTL,
		UpstreamHosts: mirrorcache.UpstreamHosts(),
		Logger:        logger.With(zap.String("component", "mirror-cache")),
		Settings:      mirrorCacheSettings{settingsProvider},
	})
	if err != nil {
		return fmt.Errorf("镜像缓存: %w", err)
	}
	router.GET("/mirror/*path", gin.WrapH(mirrorCache))
	router.HEAD("/mirror/*path", gin.WrapH(mirrorCache))
	router.Use(api.DistroScopeWithSettings(catalog, cfg.Server.DefaultDistro, settingsProvider))
	router.Use(cors.NewWithSettings(cfg.Server.CORS, settingsProvider))
	public := []gin.IRouter{router, router.Group("/:distro")}
	webui.Register(router)
	adminGroup, err := admin.RegisterAuth(router, cfg.Admin, logger, admin.WithDataDir(cfg.DataDir), admin.WithDB(database.DB), admin.WithAuthSettings(settingsProvider))
	if err != nil {
		return err
	}
	admin.RegisterSources(adminGroup, catalog)
	upstream := metadata.NewClient("asu-go/" + Version)
	metadataCache := &metadata.Cache{Dir: cfg.DataDir, TTL: cfg.Metadata.CacheTTL, Client: upstream, Logger: logger.With(zap.String("component", "metadata-cache")), Settings: metadataSettings{settingsProvider}}
	meta := &metadata.Service{Store: catalog, Client: upstream, Version: Version, Cache: metadataCache}
	for _, routes := range public {
		api.RegisterMetadata(routes, meta)
	}
	hub, err := stream.NewHub(cfg.DataDir, stream.DefaultCapacity)
	if err != nil {
		return fmt.Errorf("日志 Hub: %w", err)
	}
	defer func() { _ = hub.Close() }()
	rt, err := runtime.Open(cfg.Runtime.Driver, runtime.Options{Logger: logger, Socket: cfg.Runtime.Socket, MemoryLimit: cfg.Runtime.MemoryLimit, CPUs: cfg.Runtime.CPUs, PullPolicy: cfg.Runtime.PullPolicy, Settings: runtimeSettings{settingsProvider}})
	if err != nil {
		return err
	}
	defer func() { _ = rt.Close() }()
	if _, err := rt.Info(ctx); err != nil {
		return err
	}
	packageCache := &runner.PackageCache{Enabled: cfg.Runner.Cache.Enabled, Dir: cfg.CacheDir(), MaxBytes: cfg.Runner.Cache.MaxSizeGB * (1 << 30), Logger: logger}
	buildRunner := &runner.Runner{Logger: logger, Runtime: rt, Hub: hub, JobTimeout: cfg.Queue.JobTimeout, RollingRecheck: cfg.Runtime.RollingRecheck, Verbose: cfg.Runner.Verbose, Cache: packageCache, Settings: runnerSettings{provider: settingsProvider, listen: cfg.Server.Listen, logger: logger}}
	for _, mirror := range cfg.Runner.Mirrors {
		buildRunner.Mirrors = append(buildRunner.Mirrors, runner.Mirror{From: mirror.From, To: mirror.To})
	}
	jobs := queue.NewSQLite(database.DB, catalog, meta, buildRunner, queue.Options{
		Logger: logger, DataDir: cfg.DataDir, MaxConcurrentBuilds: cfg.Queue.MaxConcurrentBuilds, MaxPendingJobs: cfg.Queue.MaxPendingJobs,
		BuildTTL: cfg.Queue.BuildTTL, BuildUnversionedTTL: cfg.Queue.BuildUnversionedTTL, BuildDefaultsTTL: cfg.Queue.BuildDefaultsTTL, BuildFailureTTL: cfg.Queue.BuildFailureTTL, Retention: cfg.Diagnostics.Retention,
		Limits:              buildreq.Limits{AllowDefaults: cfg.Build.AllowDefaults, MaxDefaultsLength: cfg.Build.MaxDefaultsLength, MaxCustomRootfsSizeMB: cfg.Build.MaxCustomRootfsSizeMB, RepositoryAllowList: cfg.Build.RepositoryAllowList},
		DefaultRootfsSizeMB: cfg.Build.DefaultRootfsSizeMB,
		DefaultKernelSizeMB: cfg.Build.DefaultKernelSizeMB,
		Settings:            queueSettings{settingsProvider},
	})
	logService := stream.Service{Hub: hub, Jobs: jobs}
	admin.RegisterLogs(adminGroup, logService)
	admin.RegisterEvents(adminGroup, jobs, rt, &cfg, logService)
	admin.RegisterOverview(adminGroup, jobs, rt, &cfg)
	admin.RegisterSettings(adminGroup, &cfg, rt)
	admin.RegisterRegistrySettings(adminGroup, &cfg, settingsProvider)
	registerModsPreview(adminGroup, settingsProvider, cfg.Server.Listen, logger)
	artifactStore := &store.Local{Dir: cfg.StoreDir(), Logger: logger}
	jobs.Publisher = artifactStore
	for _, routes := range public {
		api.RegisterStore(routes, artifactStore, jobs.StoreVisible)
	}
	cleaner := &queue.Cleaner{Jobs: jobs, Store: artifactStore, StoreDir: cfg.StoreDir(), Interval: cfg.Cleaner.Interval, OrphanGrace: cfg.Cleaner.OrphanGrace, Logger: logger.With(zap.String("component", "cleaner")), PackageCache: packageCache, Settings: queueSettings{settingsProvider}}
	admin.RegisterStore(adminGroup, cleaner)
	admin.RegisterJobs(adminGroup, jobs)
	for _, routes := range public {
		api.RegisterBuild(routes, jobs)
	}
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/:distro/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return fmt.Errorf("server.listen: %w", err)
	}
	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error { return cleaner.Run(groupCtx) })
	group.Go(func() error { return jobs.Run(groupCtx) })
	scavenger := &runner.Scavenger{Logger: logger, Runtime: rt, Jobs: jobs, Interval: cfg.Runtime.ScavengerInterval, KeepContainerTTL: cfg.Diagnostics.KeepContainerTTL, MaxKept: cfg.Diagnostics.MaxKept, Settings: runnerSettings{provider: settingsProvider, listen: cfg.Server.Listen, logger: logger}}
	group.Go(func() error { return scavenger.Run(groupCtx) })
	syncer := &metadata.Syncer{Store: catalog, Client: upstream, Cache: metadataCache, Logger: logger.With(zap.String("component", "metadata")), Settings: metadataSettings{settingsProvider}}
	group.Go(func() error { return syncer.Run(groupCtx, cfg.Metadata.RefreshInterval) })
	group.Go(func() error {
		logger.Info("服务已启动", zap.String("component", "server"), zap.String("listen", listener.Addr().String()))
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP 服务: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		<-groupCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		logger.Info("正在关闭服务", zap.String("component", "server"))
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("关闭 HTTP 服务: %w", err)
		}
		return nil
	})
	return group.Wait()
}
