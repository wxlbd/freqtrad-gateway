package backtests

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type ValidationsHandler struct {
	queue   ValidationQueue
	service *PublishabilityService
}

func NewValidationsHandler(queue ValidationQueue, service ...*PublishabilityService) *ValidationsHandler {
	publishability := NewPublishabilityService(queue, nil)
	if len(service) > 0 && service[0] != nil {
		publishability = service[0]
	}
	return &ValidationsHandler{queue: queue, service: publishability}
}

func (h *ValidationsHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/:id/validations", h.Get)
	group.POST("/:id/validations/:gate", h.Enqueue)
	group.POST("/:id/validations/:gate/override", h.Override)
}

func (h *ValidationsHandler) Enqueue(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "idempotency key required"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid backtest task id"})
		return
	}
	gateType := c.Param("gate")
	task := h.queue.GetTask(taskID)
	if task == nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "backtest task not found"})
		return
	}
	if task.Status != "completed" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "TASK_NOT_COMPLETED", Message: "backtest task not completed"})
		return
	}
	queuedTask, gate := h.queue.EnqueueValidation(idemKey, taskID, gateType)
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"task_id": queuedTask.ID, "gate_id": gate.ID, "status": gate.Status}})
}

func (h *ValidationsHandler) Get(c *gin.Context) {
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid backtest task id"})
		return
	}
	publishability, err := h.service.EvaluatePublishability(c.Request.Context(), taskID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	_, _, _, _, gates, _ := h.queue.Evaluate(taskID)
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"publishability": publishability, "gates": gates}})
}

func (h *ValidationsHandler) Override(c *gin.Context) {
	roleValue, _ := c.Get("role")
	if fmt.Sprint(roleValue) != "admin" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "admin required"})
		return
	}
	gateID, err := uuid.Parse(c.Param("gate"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid gate id"})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	actorID := uuid.Nil
	if rawActor, ok := c.Get("actor_id"); ok {
		if actorStr, ok := rawActor.(string); ok {
			if parsed, parseErr := uuid.Parse(actorStr); parseErr == nil {
				actorID = parsed
			}
		}
	}
	if actorID == uuid.Nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "actor required"})
		return
	}
	if err := h.service.GrantManualOverride(c.Request.Context(), gateID, actorID, req.Reason); err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"status": "override_granted"}})
}
