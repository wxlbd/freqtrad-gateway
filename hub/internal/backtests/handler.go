package backtests

import (
	"encoding/json"
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type BacktestHandlerRepository interface {
	CreateTask(idempotencyKey string, launchManifestID, dataSnapshotID uuid.UUID, strategyRef string) (*Task, error)
	DataSnapshotStatus(id uuid.UUID) string
	ListTasks(status string) []*Task
	GetTaskDetail(id uuid.UUID) (*Task, *BacktestResult, []TaskEvent, error)
}

type Handler struct {
	repo           BacktestHandlerRepository
	publishability *PublishabilityService
}

func NewHandler(repo BacktestHandlerRepository, publishability ...*PublishabilityService) *Handler {
	handler := &Handler{repo: repo}
	if len(publishability) > 0 {
		handler.publishability = publishability[0]
	}
	return handler
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("", h.Create)
	group.GET("", h.List)
	group.GET("/:id", h.Get)
}

func (h *Handler) Create(c *gin.Context) {
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "idempotency key required"})
		return
	}
	var req struct {
		LaunchManifestID string `json:"launch_manifest_id"`
		DataSnapshotID   string `json:"data_snapshot_id"`
		StrategyRef      string `json:"strategy_ref"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	if req.LaunchManifestID == "" || req.DataSnapshotID == "" || req.StrategyRef == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "required fields missing"})
		return
	}
	launchManifestID, err := uuid.Parse(req.LaunchManifestID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid launch_manifest_id"})
		return
	}
	dataSnapshotID, err := uuid.Parse(req.DataSnapshotID)
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid data_snapshot_id"})
		return
	}
	if h.repo.DataSnapshotStatus(dataSnapshotID) != "ready" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "DATA_SNAPSHOT_NOT_READY", Message: "data snapshot not ready"})
		return
	}
	task, err := h.repo.CreateTask(idempotencyKey, launchManifestID, dataSnapshotID, req.StrategyRef)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusCreated, gin.H{"data": gin.H{"task_id": task.ID, "status": task.Status}})
}

func (h *Handler) List(c *gin.Context) {
	tasks := h.repo.ListTasks(c.Query("status"))
	items := make([]gin.H, 0, len(tasks))
	for _, task := range tasks {
		row := gin.H{
			"task_id": task.ID,
			"status":  task.Status,
		}
		var payload BacktestPayload
		if err := json.Unmarshal(task.Payload, &payload); err == nil {
			row["strategy"] = filepath.Base(payload.StrategyRef)
		}
		publishable := false
		if h.publishability != nil {
			result, err := h.publishability.EvaluatePublishability(c.Request.Context(), task.ID)
			publishable = err == nil && result.Status == "publishable"
		}
		row["publishable"] = publishable
		items = append(items, row)
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": items})
}

func (h *Handler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid task id"})
		return
	}
	task, result, events, err := h.repo.GetTaskDetail(id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	if task == nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "backtest task not found"})
		return
	}
	var resultBody any = nil
	if result != nil {
		resultBody = gin.H{"metrics": result.Metrics, "artifact_prefix": result.AnalysisPrefix}
	}
	var payload BacktestPayload
	_ = json.Unmarshal(task.Payload, &payload)
	if events == nil {
		events = []TaskEvent{}
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{
		"task_id":            task.ID,
		"task_type":          task.Type,
		"status":             task.Status,
		"launch_manifest_id": payload.LaunchManifestID,
		"data_snapshot_id":   payload.DataSnapshotID,
		"strategy_ref":       payload.StrategyRef,
		"events":             events,
		"result":             resultBody,
	}})
}
