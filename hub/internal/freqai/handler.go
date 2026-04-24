package freqai

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/bots/:id/freqai/summary", h.Summary)
	group.GET("/bots/:id/freqai/predictions", h.Predictions)
	group.GET("/bots/:id/freqai/training", h.Training)
	group.GET("/bots/:id/freqai/features", h.Features)
}

func (h *Handler) Summary(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	capability, err := h.service.Detect(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	if !capability.Enabled {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "FEATURE_NOT_ENABLED", Message: "FreqAI is not enabled for this bot."})
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": capability})
}

func (h *Handler) Predictions(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	payload, err := h.service.Predictions(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": payload})
}

func (h *Handler) Training(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	payload, err := h.service.Training(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": payload})
}

func (h *Handler) Features(c *gin.Context) {
	botID, ok := parseBotID(c)
	if !ok {
		return
	}
	payload, err := h.service.Features(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": payload})
}

func parseBotID(c *gin.Context) (uuid.UUID, bool) {
	botID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid bot id"})
		return uuid.Nil, false
	}
	return botID, true
}
