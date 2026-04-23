package runtimeconfig

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type ManifestHandler struct {
	service *Service
}

func NewManifestHandler(service *Service) *ManifestHandler {
	return &ManifestHandler{service: service}
}

func (h *ManifestHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/launch-manifests/:id", h.Get)
}

func (h *ManifestHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid launch manifest id"})
		return
	}
	manifest, err := h.service.GetManifest(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{
		"id":                   manifest.ID,
		"config_snapshot_id":   manifest.ConfigRef,
		"data_snapshot_id":     manifest.DataSnapshotID,
		"pairlist_snapshot_id": manifest.PairlistSnapshotID,
	}})
}
