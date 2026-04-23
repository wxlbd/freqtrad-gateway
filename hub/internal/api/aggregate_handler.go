package api

import (
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type AggregateHandler struct {
	bots          BotService
	clientFactory BotMonitorClientFactory
}

func NewAggregateHandler(botService BotService, clientFactory BotMonitorClientFactory) *AggregateHandler {
	return &AggregateHandler{bots: botService, clientFactory: clientFactory}
}

func (h *AggregateHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/aggregate/open-trades", h.GetOpenTrades)
	group.GET("/aggregate/profit", h.GetProfit)
}

func (h *AggregateHandler) GetOpenTrades(c *gin.Context) {
	items, err := h.bots.List(c.Request.Context())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	results := make([]map[string]any, len(items))
	var total int
	group, ctx := errgroup.WithContext(c.Request.Context())
	for i, bot := range items {
		i, bot := i, bot
		group.Go(func() error {
			client := h.clientFactory(bot)
			if client == nil {
				results[i] = map[string]any{"bot_id": bot.ID.String(), "error": map[string]any{"code": "UPSTREAM_ERROR"}}
				return nil
			}
			status, err := client.Status(ctx, bot.ID)
			if err != nil {
				results[i] = map[string]any{"bot_id": bot.ID.String(), "error": errorPayload(err)}
				return nil
			}
			results[i] = map[string]any{"bot_id": bot.ID.String(), "open_trades": len(status)}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		httpx.WriteError(c, err)
		return
	}
	for _, item := range results {
		if openTrades, ok := item["open_trades"].(int); ok {
			total += openTrades
		}
	}
	httpx.WriteJSON(c, 200, gin.H{"data": gin.H{"total": total, "by_bot": results}})
}

func (h *AggregateHandler) GetProfit(c *gin.Context) {
	items, err := h.bots.List(c.Request.Context())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	results := make([]map[string]any, len(items))
	var total float64
	group, ctx := errgroup.WithContext(c.Request.Context())
	for i, bot := range items {
		i, bot := i, bot
		group.Go(func() error {
			client := h.clientFactory(bot)
			if client == nil {
				results[i] = map[string]any{"bot_id": bot.ID.String(), "error": map[string]any{"code": "UPSTREAM_ERROR"}}
				return nil
			}
			profit, err := client.Profit(ctx, bot.ID)
			if err != nil {
				results[i] = map[string]any{"bot_id": bot.ID.String(), "error": errorPayload(err)}
				return nil
			}
			results[i] = map[string]any{"bot_id": bot.ID.String(), "profit_pct": profit.ProfitAllPercent}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		httpx.WriteError(c, err)
		return
	}
	for _, item := range results {
		if profitPct, ok := item["profit_pct"].(float64); ok {
			total += profitPct
		}
	}
	httpx.WriteJSON(c, 200, gin.H{"data": gin.H{"total_profit_pct": total, "by_bot": results}})
}

func errorPayload(err error) map[string]any {
	if apiErr, ok := err.(*httpx.APIError); ok {
		return map[string]any{"code": apiErr.Code}
	}
	return map[string]any{"code": "UPSTREAM_ERROR"}
}
