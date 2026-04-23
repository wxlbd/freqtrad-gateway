package deployments

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) PublishDryRun(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "idempotency key required"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	var req struct {
		TargetBotID string `json:"target_bot_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	botID, err := uuid.Parse(req.TargetBotID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid target_bot_id"})
		return
	}
	actorID := uuid.Must(uuid.NewRandom())
	if rawActor, ok := c.Get("actor_id"); ok {
		if actorStr, ok := rawActor.(string); ok {
			if parsed, parseErr := uuid.Parse(actorStr); parseErr == nil {
				actorID = parsed
			}
		}
	}
	deployment, err := h.service.PublishDryRun(c.Request.Context(), taskID, botID, actorID, idemKey)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"deployment_id": deployment.ID, "drift_status": deployment.DriftStatus, "launch_manifest_id": deployment.LaunchManifestID}})
}

func (h *Handler) PublishLive(c *gin.Context) {
	roleValue, _ := c.Get(rbac.ContextKeyRole)
	if roleValue != rbac.RoleAdmin {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "admin required"})
		return
	}
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "idempotency key required"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	var req struct {
		TargetBotID   string `json:"target_bot_id"`
		ConfirmPhrase string `json:"confirm_phrase"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	botID, err := uuid.Parse(req.TargetBotID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid target_bot_id"})
		return
	}
	actorID := uuid.Must(uuid.NewRandom())
	if rawActor, ok := c.Get("actor_id"); ok {
		if actorStr, ok := rawActor.(string); ok {
			if parsed, parseErr := uuid.Parse(actorStr); parseErr == nil {
				actorID = parsed
			}
		}
	}
	deployment, err := h.service.PublishLive(c.Request.Context(), taskID, botID, actorID, idemKey, req.ConfirmPhrase)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"deployment_id": deployment.ID, "launch_manifest_id": deployment.LaunchManifestID}})
}
