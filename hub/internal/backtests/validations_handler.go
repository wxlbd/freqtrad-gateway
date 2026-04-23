package backtests

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type ValidationsHandler struct {
	queue   ValidationQueue
	service *PublishabilityService
}

func NewValidationsHandler(queue ValidationQueue) *ValidationsHandler {
	return &ValidationsHandler{queue: queue, service: NewPublishabilityService(queue, nil)}
}

func (h *ValidationsHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/:id/validations", h.Get)
	group.POST("/:id/validations/:gate", h.Enqueue)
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
