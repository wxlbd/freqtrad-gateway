package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/api"
	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/control/audit"
	"github.com/freqtrade/hub/internal/control/auth"
	"github.com/freqtrade/hub/internal/control/idempotency"
	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/data"
	"github.com/freqtrade/hub/internal/deployments"
	"github.com/freqtrade/hub/internal/events"
	"github.com/freqtrade/hub/internal/freqai"
	"github.com/freqtrade/hub/internal/pairlists"
	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/config"
	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/logging"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
	"github.com/freqtrade/hub/internal/platform/redisx"
	"github.com/freqtrade/hub/internal/runtimeconfig"
)

const appName = "hub-gateway"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		writeMainError(err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(cfg.LogLevel, false)
	db, err := postgres.Open(ctx, cfg.DBURL)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	redisClient, err := redisx.Open(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer redisClient.Close()

	store, err := objectstore.New(objectstore.Config{
		Endpoint:  cfg.S3Endpoint,
		AccessKey: cfg.S3AccessKey,
		SecretKey: cfg.S3SecretKey,
		Bucket:    cfg.S3Bucket,
		UseSSL:    cfg.S3UseSSL,
	})
	if err != nil {
		return err
	}

	clk := platformclock.RealClock{}
	authService := auth.NewService(auth.NewRepository(db), cfg.JWTSecret, clk, logger)
	authHandler := auth.NewHandler(authService)
	botService := bots.NewService(bots.NewRepository(db), cfg.MasterKey)
	botHandler := bots.NewHandler(botService)
	deploymentRepo := deployments.NewRepository(db)
	backtestRepo := backtests.NewRepository(db)
	idempotencyStore := idempotency.NewStore(db, clk)
	auditService := audit.NewService(db, store, clk)
	botHandler.SetAuditService(auditService)
	publishabilityService := backtests.NewPublishabilityService(backtestRepo, auditService)
	deploymentQueryHandler := deployments.NewQueryHandler(deploymentRepo)

	httpClient := &http.Client{}
	var sessionStore *bots.SessionStore
	sessionStore = bots.NewSessionStore(clk,
		func(ctx context.Context, botID uuid.UUID) (*bots.Session, error) {
			bot, err := botService.Get(ctx, botID)
			if err != nil {
				return nil, err
			}
			username, password, _, err := botService.GetDecryptedCredentials(ctx, botID)
			if err != nil {
				return nil, err
			}
			rawClient := bots.NewFreqtradeClient(bot.BaseURL, nil, httpClient)
			accessToken, refreshToken, expiresAt, err := rawClient.Login(ctx, username, password)
			if err != nil {
				return nil, err
			}
			return &bots.Session{AccessToken: accessToken, RefreshToken: refreshToken, ExpiresAt: expiresAt, RefreshedAt: clk.Now()}, nil
		},
		func(ctx context.Context, botID uuid.UUID, refreshToken string) (*bots.Session, error) {
			bot, err := botService.Get(ctx, botID)
			if err != nil {
				return nil, err
			}
			rawClient := bots.NewFreqtradeClient(bot.BaseURL, nil, httpClient)
			accessToken, expiresAt, err := rawClient.Refresh(ctx, refreshToken)
			if err != nil {
				return nil, err
			}
			return &bots.Session{AccessToken: accessToken, RefreshToken: refreshToken, ExpiresAt: expiresAt, RefreshedAt: clk.Now()}, nil
		},
	)

	clientFactory := func(bot *bots.Bot) api.BotMonitorClient {
		return bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient)
	}
	actionClientFactory := func(bot *bots.Bot) bots.ActionClient {
		return bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient)
	}
	botHandler.SetActionClientFactory(actionClientFactory)
	resolvedPairlistFetcher := func(ctx context.Context, botID uuid.UUID) ([]string, error) {
		bot, err := botService.Get(ctx, botID)
		if err != nil {
			return nil, err
		}
		configMap, err := bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient).ShowConfigMap(ctx, botID)
		if err != nil {
			return nil, err
		}
		exchange, _ := configMap["exchange"].(map[string]any)
		rawPairs, _ := exchange["pair_whitelist"].([]any)
		pairs := make([]string, 0, len(rawPairs))
		for _, item := range rawPairs {
			if pair, ok := item.(string); ok {
				pairs = append(pairs, pair)
			}
		}
		return pairs, nil
	}
	dataService := data.NewService(db, store, resolvedPairlistFetcher)
	dataHandler := data.NewDataHandler(dataService)
	pairlistResolveHandler := data.NewHandler(dataService)
	pairlistHandler := pairlists.NewHandler(dataService)
	runtimeShowConfigFetcher := func(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
		bot, err := botService.Get(ctx, botID)
		if err != nil {
			return nil, err
		}
		return bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient).ShowConfigMap(ctx, botID)
	}
	runtimeReloader := func(ctx context.Context, botID uuid.UUID) error {
		bot, err := botService.Get(ctx, botID)
		if err != nil {
			return err
		}
		return bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient).ReloadConfig(ctx, botID)
	}
	runtimeHandler := runtimeconfig.NewHandler(runtimeconfig.NewRuntimeService(db, store, runtimeShowConfigFetcher, runtimeReloader))
	manifestHandler := runtimeconfig.NewManifestHandler(runtimeconfig.NewSnapshotService(db, store))
	backtestHandler := backtests.NewHandler(backtestRepo, publishabilityService)
	validationsHandler := backtests.NewValidationsHandler(backtestRepo, publishabilityService)
	workerHandler := backtests.NewWorkerHandler(backtestRepo)
	freqaiHandler := freqai.NewHandler(freqai.NewService(func(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
		bot, err := botService.Get(ctx, botID)
		if err != nil {
			return nil, err
		}
		return bots.NewFreqtradeClient(bot.BaseURL, sessionStore, httpClient).ShowConfigMap(ctx, botID)
	}))
	deploymentHandler := deployments.NewHandler(deployments.NewService(
		deployments.NewRuntimeDeps(db, deploymentRepo, publishabilityService, botService, sessionStore, store, idempotencyStore, auditService),
	))
	leaseManager := events.NewManager(redisClient, clk, appName+"-"+uuid.Must(uuid.NewRandom()).String())
	publisher := events.NewPublisher(redisClient, clk)
	bridge := events.NewUpstreamBridge(botService, botService, leaseManager, publisher)
	go func() {
		_ = bridge.Run(ctx)
	}()

	router := gin.New()
	router.Use(gin.Recovery(), httpx.RequestIDMiddleware())
	router.GET("/healthz", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	authHandler.RegisterRoutes(router.Group("/api/hub/v1/auth"))
	internalGroup := router.Group("/api/hub/internal/v1")
	internalGroup.Use(backtests.RequireWorkerToken())
	workerHandler.RegisterRoutes(internalGroup)
	apiGroup := router.Group("/api/hub/v1")
	apiGroup.Use(auth.JWT(cfg.JWTSecret), rbac.RequireRole(rbac.RoleViewer))
	api.NewBotsHandler(botService, clientFactory).RegisterRoutes(apiGroup)
	api.NewAggregateHandler(botService, clientFactory).RegisterRoutes(apiGroup)
	api.RegisterWSRoutes(apiGroup, api.NewWSHub(redisClient))
	botReadGroup := apiGroup.Group("/bots")
	botReadGroup.GET("/:id", botHandler.Get)
	botReadGroup.GET("/:id/candles", botHandler.Candles)
	botOperatorGroup := apiGroup.Group("/bots")
	botOperatorGroup.Use(rbac.RequireRole(rbac.RoleOperator))
	botOperatorGroup.POST("", botHandler.Register)
	botOperatorGroup.PATCH("/:id", botHandler.Patch)
	botOperatorGroup.POST("/:id/actions/:action", botHandler.Action)
	runtimeReadGroup := apiGroup.Group("/bots")
	runtimeReadGroup.GET("/:id/config", runtimeHandler.GetRuntimeConfig)
	runtimeWriteGroup := apiGroup.Group("/bots")
	runtimeWriteGroup.Use(rbac.RequireRole(rbac.RoleOperator))
	runtimeWriteGroup.POST("/:id/config/reload", idempotency.Middleware(idempotencyStore, true), runtimeHandler.ReloadRuntimeConfig)
	runtimeWriteGroup.PUT("/:id/config/runtime", idempotency.Middleware(idempotencyStore, true), runtimeHandler.UpdateRuntimeConfig)
	botAdminGroup := apiGroup.Group("/bots")
	botAdminGroup.Use(rbac.RequireRole(rbac.RoleAdmin))
	botAdminGroup.DELETE("/:id", botHandler.Delete)

	dataReadGroup := apiGroup.Group("")
	dataReadGroup.GET("/data-snapshots", dataHandler.List)
	dataReadGroup.GET("/data-snapshots/:id", dataHandler.Get)
	dataReadGroup.GET("/pairlists/:id", pairlistHandler.Get)
	dataReadGroup.GET("/launch-manifests/:id", manifestHandler.Get)

	dataWriteGroup := apiGroup.Group("")
	dataWriteGroup.Use(rbac.RequireRole(rbac.RoleOperator))
	dataWriteGroup.POST("/data-snapshots", dataHandler.Create)
	dataWriteGroup.POST("/pairlists/resolve", pairlistResolveHandler.Resolve)

	backtestReadGroup := apiGroup.Group("/backtests")
	backtestReadGroup.GET("", backtestHandler.List)
	backtestReadGroup.GET("/:id", backtestHandler.Get)
	backtestReadGroup.GET("/:id/validations", validationsHandler.Get)
	backtestWriteGroup := apiGroup.Group("/backtests")
	backtestWriteGroup.Use(rbac.RequireRole(rbac.RoleOperator))
	backtestWriteGroup.POST("", backtestHandler.Create)
	backtestWriteGroup.POST("/:id/validations/:gate", validationsHandler.Enqueue)
	backtestAdminGroup := apiGroup.Group("/backtests")
	backtestAdminGroup.Use(rbac.RequireRole(rbac.RoleAdmin))
	backtestAdminGroup.POST("/:id/validations/:gate/override", validationsHandler.Override)
	deploymentQueryHandler.RegisterRoutes(apiGroup)
	freqaiHandler.RegisterRoutes(apiGroup)
	dryRunPublishGroup := apiGroup.Group("/backtests")
	dryRunPublishGroup.Use(rbac.RequireRole(rbac.RoleOperator))
	dryRunPublishGroup.POST("/:id/publish/dry-run", deploymentHandler.PublishDryRun)
	livePublishGroup := apiGroup.Group("/backtests")
	livePublishGroup.Use(rbac.RequireRole(rbac.RoleAdmin))
	livePublishGroup.POST("/:id/publish/live", deploymentHandler.PublishLive)

	server := &http.Server{Addr: cfg.HTTPAddr, Handler: router}
	serverErrCh := make(chan error, 1)
	go func() {
		logger.Info("hub-gateway started", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
			return
		}
		serverErrCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("hub-gateway stopping")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-serverErrCh
	case err := <-serverErrCh:
		return err
	}
}

func writeMainError(err error) {
	if errors.Is(err, config.ErrConfigInvalid) {
		_, _ = fmt.Fprintf(os.Stderr, "CONFIG_INVALID: %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
}
