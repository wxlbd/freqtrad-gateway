package pairlists

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	data "github.com/freqtrade/hub/internal/data"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *data.Service
}

func NewHandler(service *data.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/pairlists/:id", h.Get)
}

func (h *Handler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid pairlist snapshot id"})
		return
	}
	snapshot, pairs, err := h.service.GetPairlistSnapshot(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{
		"id":           snapshot.ID,
		"source_type":  snapshot.SourceType,
		"pair_count":   snapshot.PairCount,
		"pairlist_ref": snapshot.Ref,
		"created_at":   snapshot.CreatedAt,
		"pairs":        pairs,
	}})
}
