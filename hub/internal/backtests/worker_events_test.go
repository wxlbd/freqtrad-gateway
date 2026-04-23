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
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestWorkerEvents_IdempotentBySeq(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepoWithEvents(t)
	task := enqueueAndClaimTask(t, repo)
	router := newWorkerEventsRouter(t, repo)
	body := `{"lease_id":"` + task.LeaseID.String() + `","event_seq":7,"phase":"running","progress_pct":60,"message":"working","metrics":{"cpu":1}}`

	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/events", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Worker-Token", "worker-secret")
		router.ServeHTTP(recorder, req)
		if got := recorder.Code; got != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
		}
	}

	var count int64
	if err := db.Table("worker_events").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("worker_events rows = %d, want 1", count)
	}
}

func TestWorkerEvents_WrongLease_Returns409(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepoWithEvents(t)
	task := enqueueAndClaimTask(t, repo)
	router := newWorkerEventsRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/events", bytes.NewBufferString(`{"lease_id":"`+uuid.Must(uuid.NewRandom()).String()+`","event_seq":7,"phase":"running"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func TestWorkerEvents_Complete_SetsStatusCompleted(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepoWithEvents(t)
	task := enqueueAndClaimTask(t, repo)
	advanceTask(t, repo, task, "claimed", "preparing")
	advanceTask(t, repo, task, "preparing", "running")
	advanceTask(t, repo, task, "running", "exporting")
	advanceTask(t, repo, task, "exporting", "analyzing")
	advanceTask(t, repo, task, "analyzing", "uploading")
	router := newWorkerEventsRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/complete", bytes.NewBufferString(`{"lease_id":"`+task.LeaseID.String()+`","artifact_prefix":"backtests/`+task.ID.String()+`/"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
	}
	var status string
	if err := db.Raw(`SELECT status FROM worker_tasks WHERE id = ?`, task.ID).Row().Scan(&status); err != nil {
		t.Fatalf("select status error = %v", err)
	}
	if status != "completed" {
		t.Fatalf("status = %q, want completed", status)
	}
}

func TestWorkerEvents_Fail_PersistsErrorCode(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepoWithEvents(t)
	task := enqueueAndClaimTask(t, repo)
	router := newWorkerEventsRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/fail", bytes.NewBufferString(`{"lease_id":"`+task.LeaseID.String()+`","error_code":"UPSTREAM_ERROR","error_message":"boom"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
	}
	var code string
	if err := db.Raw(`SELECT last_error_code FROM worker_tasks WHERE id = ?`, task.ID).Row().Scan(&code); err != nil {
		t.Fatalf("select last_error_code error = %v", err)
	}
	if code != "UPSTREAM_ERROR" {
		t.Fatalf("last_error_code = %q, want UPSTREAM_ERROR", code)
	}
}

func TestWorkerEvents_Complete_OnAlreadyFailed_ReturnsConflict(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepoWithEvents(t)
	task := enqueueAndClaimTask(t, repo)
	if err := repo.FailTask(context.Background(), task.ID, *task.LeaseID, "UPSTREAM_ERROR", "boom"); err != nil {
		t.Fatalf("FailTask() error = %v", err)
	}
	router := newWorkerEventsRouter(t, repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/internal/v1/worker-tasks/"+task.ID.String()+"/complete", bytes.NewBufferString(`{"lease_id":"`+task.LeaseID.String()+`","artifact_prefix":"backtests/`+task.ID.String()+`/"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", "worker-secret")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func newTaskRepoWithEvents(t *testing.T) (*Repository, *gorm.DB) {
	t.Helper()
	repo, db := newTaskRepo(t)
	if err := db.Exec(`
		CREATE TABLE worker_events (
			task_id UUID NOT NULL REFERENCES worker_tasks(id),
			event_seq BIGINT NOT NULL,
			phase TEXT NOT NULL,
			progress_pct INTEGER,
			message TEXT,
			metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (task_id, event_seq)
		);
	`).Error; err != nil {
		t.Fatalf("create worker_events error = %v", err)
	}
	return repo, db
}

func enqueueAndClaimTask(t *testing.T, repo *Repository) *Task {
	t.Helper()
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"timerange":"20240101-20240401"}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "bt-1", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	return task
}

func advanceTask(t *testing.T, repo *Repository, task *Task, from, to string) {
	t.Helper()
	if err := repo.Transition(context.Background(), task.ID, *task.LeaseID, from, to); err != nil {
		t.Fatalf("Transition(%s->%s) error = %v", from, to, err)
	}
}

func newWorkerEventsRouter(t *testing.T, repo *Repository) *gin.Engine {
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

func parseWorkerEventBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
