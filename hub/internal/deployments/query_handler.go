package deployments

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type QueryRepository interface {
	List(ctx context.Context, botID *uuid.UUID, mode string, limit int) ([]Deployment, error)
	GetDetail(ctx context.Context, id uuid.UUID) (*DeploymentDetail, error)
}

type QueryHandler struct {
	repo QueryRepository
}

func NewQueryHandler(repo QueryRepository) *QueryHandler {
	return &QueryHandler{repo: repo}
}

func (h *QueryHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/deployments", h.List)
	group.GET("/deployments/:id", h.Get)
}

func (h *QueryHandler) List(c *gin.Context) {
	var (
		botID *uuid.UUID
		err   error
	)
	if rawBotID := c.Query("bot_id"); rawBotID != "" {
		parsed, parseErr := uuid.Parse(rawBotID)
		if parseErr != nil {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid bot_id"})
			return
		}
		botID = &parsed
	}
	items, err := h.repo.List(c.Request.Context(), botID, c.Query("mode"), 100)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	rows := make([]gin.H, 0, len(items))
	for _, item := range items {
		rows = append(rows, gin.H{
			"deployment_id":      item.ID,
			"target_bot":         item.TargetBotID,
			"target_bot_id":      item.TargetBotID,
			"launch_manifest_id": item.LaunchManifestID,
			"drift_status":       item.DriftStatus,
			"mode":               item.Mode,
			"created_at":         item.CreatedAt.UTC().Format(time.RFC3339Nano),
			"created_by":         item.CreatedBy,
		})
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": rows})
}

func (h *QueryHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid deployment id"})
		return
	}
	detail, err := h.repo.GetDetail(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{
		"deployment_id":            detail.ID,
		"target_bot":               detail.TargetBotID,
		"target_bot_id":            detail.TargetBotID,
		"launch_manifest_id":       detail.LaunchManifestID,
		"config_ref":               detail.ConfigRef,
		"data_snapshot_id":         detail.DataSnapshotID,
		"pairlist_snapshot_id":     detail.PairlistSnapshotID,
		"image_digest":             detail.ImageDigest,
		"target_freqtrade_version": detail.TargetFreqtradeVersion,
		"drift_status":             detail.DriftStatus,
		"mode":                     detail.Mode,
		"created_at":               detail.CreatedAt.UTC().Format(time.RFC3339Nano),
		"created_by":               detail.CreatedBy,
	}})
}
