package data

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

type resolveRequest struct {
	BotID string   `json:"bot_id"`
	Pairs []string `json:"pairs"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/pairlists/resolve", h.Resolve)
}

func (h *Handler) Resolve(c *gin.Context) {
	var req resolveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	var (
		snapshot *Snapshot
		err error
	)
	if len(req.Pairs) > 0 {
		snapshot, err = h.service.FreezeStatic(c.Request.Context(), req.Pairs)
	} else {
		botID, parseErr := uuid.Parse(req.BotID)
		if parseErr != nil {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "bot_id is required"})
			return
		}
		snapshot, err = h.service.FreezeResolved(c.Request.Context(), botID)
	}
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"id": snapshot.ID, "source_type": snapshot.SourceType, "pair_count": snapshot.PairCount}})
}
