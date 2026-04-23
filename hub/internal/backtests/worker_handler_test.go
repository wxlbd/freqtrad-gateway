//go:build integration

package backtests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestWorkerClaimHeartbeat_WithoutWorkerToken_Returns401(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/claim", bytes.NewBufferString(`{"worker_id":"bt-1","task_type":"backtest"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", got, http.StatusUnauthorized)
	}
}

func TestWorkerClaimHeartbeat_Claim_ReturnsTaskTypeInPayload(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"timerange":"20240101-20240401"}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/claim", bytes.NewBufferString(`{"worker_id":"bt-1","task_type":"backtest"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseWorkerBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	if got := data["task_type"]; got != "backtest" {
		t.Fatalf("data.task_type = %v, want backtest", got)
	}
	if got := data["lease_id"]; got == "00000000-0000-0000-0000-000000000000" || got == nil || got == "" {
		t.Fatalf("data.lease_id = %v, want non-empty", got)
	}
}

func TestWorkerClaimHeartbeat_Claim_NoTask_Returns204(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/claim", bytes.NewBufferString(`{"worker_id":"bt-1","task_type":"backtest"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
	}
}

func TestWorkerClaimHeartbeat_ValidLease_ExtendsTTL(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"timerange":"20240101-20240401"}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "bt-1", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	oldExpires := *task.LeaseExpiresAt
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/heartbeat", bytes.NewBufferString(`{"lease_id":"`+task.LeaseID.String()+`","phase":"claimed","progress_pct":60}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseWorkerBody(t, recorder.Body.Bytes())
	leaseExpiresAtRaw := body["data"].(map[string]any)["lease_expires_at"].(string)
	leaseExpiresAt, err := time.Parse(time.RFC3339Nano, leaseExpiresAtRaw)
	if err != nil {
		t.Fatalf("Parse(lease_expires_at) error = %v", err)
	}
	if !leaseExpiresAt.After(oldExpires) {
		t.Fatalf("lease_expires_at = %s, want > %s", leaseExpiresAt, oldExpires)
	}
	_ = db
}

func TestWorkerClaimHeartbeat_WrongLease_Returns409TaskLeaseExpired(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"timerange":"20240101-20240401"}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "bt-1", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/heartbeat", bytes.NewBufferString(`{"lease_id":"`+uuid.Must(uuid.NewRandom()).String()+`","phase":"claimed","progress_pct":60}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
	body := parseWorkerBody(t, recorder.Body.Bytes())
	errorBody := body["error"].(map[string]any)
	if got := errorBody["code"]; got != "TASK_LEASE_EXPIRED" {
		t.Fatalf("error.code = %v, want TASK_LEASE_EXPIRED", got)
	}
}

func TestWorkerClaimHeartbeat_PhaseTransition_Persists(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"timerange":"20240101-20240401"}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "bt-1", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	router := newWorkerRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/heartbeat", bytes.NewBufferString(`{"lease_id":"`+task.LeaseID.String()+`","phase":"preparing","progress_pct":10}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	var status string
	if err := db.Raw(`SELECT status FROM worker_tasks WHERE id = ?`, task.ID).Row().Scan(&status); err != nil {
		t.Fatalf("select status error = %v", err)
	}
	if status != "preparing" {
		t.Fatalf("status = %q, want preparing", status)
	}
}

func newWorkerRouter(t *testing.T, repo *Repository) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler := NewWorkerHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	group := router.Group("/api/hub/internal/v1")
	group.Use(RequireWorkerTokenValues([]string{"worker-secret"}))
	handler.RegisterRoutes(group)
	return router
}

func parseWorkerBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
