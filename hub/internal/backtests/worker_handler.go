package backtests

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type WorkerHandler struct {
	repo *Repository
}

func NewWorkerHandler(repo *Repository) *WorkerHandler {
	return &WorkerHandler{repo: repo}
}

func (h *WorkerHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/worker-tasks/claim", h.Claim)
	group.POST("/worker-tasks/:id/heartbeat", h.Heartbeat)
	group.POST("/worker-tasks/:id/events", h.Events)
	group.POST("/worker-tasks/:id/complete", h.Complete)
	group.POST("/worker-tasks/:id/fail", h.Fail)
}

func RequireWorkerToken() gin.HandlerFunc {
	return RequireWorkerTokenValues(strings.Split(os.Getenv("HUB_WORKER_TOKEN"), ","))
}

func RequireWorkerTokenValues(allowed []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("X-Worker-Token"))
		for _, candidate := range allowed {
			if strings.TrimSpace(candidate) == token && token != "" {
				c.Next()
				return
			}
		}
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "worker token required"})
	}
}

func (h *WorkerHandler) Claim(c *gin.Context) {
	var req struct {
		WorkerID string `json:"worker_id"`
		TaskType string `json:"task_type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	task, err := h.repo.Claim(c.Request.Context(), req.TaskType, req.WorkerID, 30*time.Second)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	if task == nil {
		c.Status(http.StatusNoContent)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{
		"task_id":   task.ID,
		"lease_id":  task.LeaseID,
		"task_type": task.Type,
		"payload":   json.RawMessage(task.Payload),
	}})
}

func (h *WorkerHandler) Heartbeat(c *gin.Context) {
	var req struct {
		LeaseID     string `json:"lease_id"`
		Phase       string `json:"phase"`
		ProgressPct int    `json:"progress_pct"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	leaseID, err := uuid.Parse(req.LeaseID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid lease id"})
		return
	}
	leaseExpiresAt, err := h.repo.Heartbeat(c.Request.Context(), taskID, leaseID, req.Phase, 30*time.Second)
	if err != nil {
		if err == ErrLeaseMismatch {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "TASK_LEASE_EXPIRED", Message: "task lease expired"})
			return
		}
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"lease_expires_at": leaseExpiresAt.UTC().Format(time.RFC3339Nano)}})
}

func (h *WorkerHandler) Events(c *gin.Context) {
	var req struct {
		LeaseID     string         `json:"lease_id"`
		EventSeq    int64          `json:"event_seq"`
		Phase       string         `json:"phase"`
		ProgressPct *int           `json:"progress_pct"`
		Message     string         `json:"message"`
		Metrics     map[string]any `json:"metrics"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	leaseID, err := uuid.Parse(req.LeaseID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid lease id"})
		return
	}
	metrics, _ := json.Marshal(req.Metrics)
	if err := h.repo.AddEvent(c.Request.Context(), taskID, leaseID, req.EventSeq, req.Phase, req.ProgressPct, req.Message, metrics); err != nil {
		if err == ErrLeaseMismatch {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "TASK_LEASE_EXPIRED", Message: "task lease expired"})
			return
		}
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *WorkerHandler) Complete(c *gin.Context) {
	var req struct {
		LeaseID        string `json:"lease_id"`
		ArtifactPrefix string `json:"artifact_prefix"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	leaseID, err := uuid.Parse(req.LeaseID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid lease id"})
		return
	}
	if err := h.repo.CompleteTask(c.Request.Context(), taskID, leaseID, req.ArtifactPrefix); err != nil {
		if err == ErrLeaseMismatch || err == ErrIllegalTransition {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "TASK_LEASE_EXPIRED", Message: "task lease expired"})
			return
		}
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *WorkerHandler) Fail(c *gin.Context) {
	var req struct {
		LeaseID      string `json:"lease_id"`
		ErrorCode    string `json:"error_code"`
		ErrorMessage string `json:"error_message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	taskID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	leaseID, err := uuid.Parse(req.LeaseID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid lease id"})
		return
	}
	if err := h.repo.FailTask(c.Request.Context(), taskID, leaseID, req.ErrorCode, req.ErrorMessage); err != nil {
		if err == ErrLeaseMismatch || err == ErrIllegalTransition {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "TASK_LEASE_EXPIRED", Message: "task lease expired"})
			return
		}
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
