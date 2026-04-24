package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type BotsHandler struct {
	bots          BotService
	clientFactory BotMonitorClientFactory
}

func NewBotsHandler(botService BotService, clientFactory BotMonitorClientFactory) *BotsHandler {
	return &BotsHandler{bots: botService, clientFactory: clientFactory}
}

func (h *BotsHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/bots", h.ListBots)
	group.GET("/bots/:id/status", h.GetStatus)
	group.GET("/bots/:id/count", h.GetCount)
	group.GET("/bots/:id/profit", h.GetProfit)
	group.GET("/bots/:id/locks", h.GetLocks)
}

func (h *BotsHandler) ListBots(c *gin.Context) {
	items, err := h.bots.List(c.Request.Context())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	response := make([]gin.H, len(items))
	group, ctx := errgroup.WithContext(c.Request.Context())
	for i, item := range items {
		i, item := i, item
		group.Go(func() error {
			response[i] = h.buildBotSummary(ctx, item)
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": response})
}

func (h *BotsHandler) GetStatus(c *gin.Context) {
	bot, client, ok := h.resolveClient(c)
	if !ok {
		return
	}
	status, err := client.Status(c.Request.Context(), bot.ID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": status})
}

func (h *BotsHandler) GetCount(c *gin.Context) {
	bot, client, ok := h.resolveClient(c)
	if !ok {
		return
	}
	count, err := client.Count(c.Request.Context(), bot.ID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"current": count.Current, "max": count.MaxOpen, "total_stake": count.TotalStake}})
}

func (h *BotsHandler) GetProfit(c *gin.Context) {
	bot, client, ok := h.resolveClient(c)
	if !ok {
		return
	}
	profit, err := client.Profit(c.Request.Context(), bot.ID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": profit})
}

func (h *BotsHandler) GetLocks(c *gin.Context) {
	bot, client, ok := h.resolveClient(c)
	if !ok {
		return
	}
	locks, err := client.Locks(c.Request.Context(), bot.ID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": locks})
}

func (h *BotsHandler) resolveClient(c *gin.Context) (*bots.Bot, BotMonitorClient, bool) {
	botID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid bot id"})
		return nil, nil, false
	}
	bot, err := h.bots.Get(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return nil, nil, false
	}
	client := h.clientFactory(bot)
	if client == nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadGateway, Code: "UPSTREAM_ERROR", Message: "upstream client unavailable", Details: map[string]any{"upstream_status": http.StatusBadGateway}})
		return nil, nil, false
	}
	return bot, client, true
}

func (h *BotsHandler) buildBotSummary(ctx context.Context, bot *bots.Bot) gin.H {
	state := bot.State
	version := bot.Version
	apiVersion := bot.APIVersion

	client := h.clientFactory(bot)
	if client != nil {
		liveVersion, err := client.Version(ctx, bot.ID)
		switch {
		case err == nil:
			state = "online"
			version = liveVersion.Version
			apiVersion = liveVersion.APIVersion
		case isBotAuthExpired(err):
			state = "auth_expired"
		default:
			state = "offline"
		}
	}

	return gin.H{
		"id":             bot.ID,
		"name":           bot.Name,
		"mode":           bot.Mode,
		"state":          state,
		"version":        version,
		"api_version":    apiVersion,
		"force_entry_on": bot.ForceEntryOn,
		"freqai_enabled": bot.FreqAIEnabled,
	}
}

func isBotAuthExpired(err error) bool {
	var apiErr *httpx.APIError
	return errors.As(err, &apiErr) && apiErr.Code == "BOT_AUTH_EXPIRED"
}
