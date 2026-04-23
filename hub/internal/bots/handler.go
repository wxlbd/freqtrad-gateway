package bots

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/control/audit"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *Service
	audit   *audit.Service
}

type registerRequest struct {
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	WSBaseURL   string `json:"ws_base_url"`
	Mode        string `json:"mode"`
	Credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
		WSToken  string `json:"ws_token"`
	} `json:"credentials"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("", h.Register)
}

func (h *Handler) RegisterProtectedRoutes(group *gin.RouterGroup) {
	group.GET("/:id", h.Get)
	group.PATCH("/:id", h.Patch)
	group.DELETE("/:id", h.Delete)
	group.POST("/:id/actions/:action", h.Action)
	group.GET("/:id/candles", h.Candles)
}

func (h *Handler) SetActionClientFactory(factory func(bot *Bot) ActionClient) {
	h.service.SetActionClientFactory(factory)
}

func (h *Handler) SetAuditService(service *audit.Service) {
	h.audit = service
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}

	bot, err := h.service.Register(c.Request.Context(), RegisterInput{
		Name:      req.Name,
		BaseURL:   req.BaseURL,
		WSBaseURL: req.WSBaseURL,
		Mode:      req.Mode,
		Username:  req.Credentials.Username,
		Password:  req.Credentials.Password,
		WSToken:   req.Credentials.WSToken,
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	httpx.WriteJSON(c, http.StatusCreated, gin.H{
		"data": gin.H{
			"id":    bot.ID,
			"name":  bot.Name,
			"mode":  bot.Mode,
			"state": bot.State,
		},
	})
}

func (h *Handler) Get(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	bot, err := h.service.Get(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{
		"data": gin.H{
			"id":    bot.ID,
			"name":  bot.Name,
			"mode":  bot.Mode,
			"state": bot.State,
		},
	})
}

func (h *Handler) Patch(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if err := c.ShouldBindJSON(&raw); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}

	var patch BotPatch
	for key, value := range raw {
		switch key {
		case "name":
			var decoded string
			if err := json.Unmarshal(value, &decoded); err != nil {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
				return
			}
			patch.Name = &decoded
		case "base_url":
			var decoded string
			if err := json.Unmarshal(value, &decoded); err != nil {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
				return
			}
			patch.BaseURL = &decoded
		case "ws_base_url":
			var decoded string
			if err := json.Unmarshal(value, &decoded); err != nil {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
				return
			}
			patch.WSBaseURL = &decoded
		default:
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid patch field", Details: map[string]any{"field": key}})
			return
		}
	}

	bot, err := h.service.Update(c.Request.Context(), botID, patch)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{
		"data": gin.H{
			"id":    bot.ID,
			"name":  bot.Name,
			"mode":  bot.Mode,
			"state": bot.State,
		},
	})
}

func (h *Handler) Delete(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), botID); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if h.audit != nil {
		ev := audit.Event{
			ActorID:    actorID(c),
			TargetID:   botID.String(),
			Action:     "bot.delete",
			TargetType: "bot",
			RequestJSON: []byte(`{}`),
			ResultJSON:  []byte(`{"status":"deleted"}`),
		}
		if _, err := h.audit.Append(c.Request.Context(), ev); err != nil {
			httpx.WriteError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Action(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	if err := h.service.ProxyAction(c.Request.Context(), botID, c.Param("action")); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Candles(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	pair := c.Query("pair")
	timeframe := c.Query("timeframe")
	if pair == "" || timeframe == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "pair and timeframe are required"})
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid limit"})
		return
	}
	response, err := h.service.GetCandles(c.Request.Context(), botID, pair, timeframe, limit)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": response})
}

func parseBotID(c *gin.Context) (uuid.UUID, bool) {
	botID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid bot id"})
		return uuid.Nil, false
	}
	return botID, true
}

func actorID(c *gin.Context) string {
	value, ok := c.Get("actor_id")
	if !ok {
		return ""
	}
	actor, _ := value.(string)
	return actor
}
