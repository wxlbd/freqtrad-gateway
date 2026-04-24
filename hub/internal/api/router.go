package api

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/control/auth"
	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type BotService interface {
	List(ctx context.Context) ([]*bots.Bot, error)
	Get(ctx context.Context, id uuid.UUID) (*bots.Bot, error)
}

type BotMonitorClient interface {
	Version(ctx context.Context, botID uuid.UUID) (bots.VersionResp, error)
	Status(ctx context.Context, botID uuid.UUID) ([]bots.TradeStatus, error)
	Count(ctx context.Context, botID uuid.UUID) (bots.CountResp, error)
	Profit(ctx context.Context, botID uuid.UUID) (bots.ProfitResp, error)
	Locks(ctx context.Context, botID uuid.UUID) (bots.LocksResp, error)
}

type BotMonitorClientFactory func(bot *bots.Bot) BotMonitorClient

func NewRouter(jwtSecret string, botService BotService, clientFactory BotMonitorClientFactory) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery(), httpx.RequestIDMiddleware())

	handler := NewBotsHandler(botService, clientFactory)
	aggregateHandler := NewAggregateHandler(botService, clientFactory)
	apiGroup := router.Group("/api/hub/v1")
	apiGroup.Use(auth.JWT(jwtSecret), rbac.RequireRole(rbac.RoleViewer))
	handler.RegisterRoutes(apiGroup)
	aggregateHandler.RegisterRoutes(apiGroup)

	return router
}
