//go:build integration

package backtests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestQualityGateEnqueue_EnqueueLookahead_CreatesWorkerTask(t *testing.T) {
	t.Parallel()

	repo := &fakeQualityGateRepo{tasks: map[uuid.UUID]*Task{}, gates: map[string]*QualityGate{}}
	completedTask := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}
	repo.tasks[completedTask.ID] = completedTask
	router := newQualityGateRouter(repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+completedTask.ID.String()+"/validations/lookahead", nil)
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	if len(repo.validationTasks) != 1 || repo.validationTasks[0].Type != "validation" {
		t.Fatalf("validationTasks = %+v", repo.validationTasks)
	}
}

func TestQualityGateEnqueue_EnqueueLookahead_CreatesGateRow(t *testing.T) {
	t.Parallel()

	repo := &fakeQualityGateRepo{tasks: map[uuid.UUID]*Task{}, gates: map[string]*QualityGate{}}
	completedTask := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}
	repo.tasks[completedTask.ID] = completedTask
	router := newQualityGateRouter(repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+completedTask.ID.String()+"/validations/lookahead", nil)
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)

	key := completedTask.ID.String() + ":lookahead"
	gate := repo.gates[key]
	if gate == nil || gate.GateType != "lookahead" || gate.Status != "pending" {
		t.Fatalf("gate = %+v", gate)
	}
}

func TestQualityGateEnqueue_EnqueueRecursive_BacktestNotCompleted_Returns409(t *testing.T) {
	t.Parallel()

	repo := &fakeQualityGateRepo{tasks: map[uuid.UUID]*Task{}, gates: map[string]*QualityGate{}}
	queuedTask := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "queued"}
	repo.tasks[queuedTask.ID] = queuedTask
	router := newQualityGateRouter(repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+queuedTask.ID.String()+"/validations/recursive", nil)
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func TestQualityGateEnqueue_ValidationsHandler_RequiresIdempotencyKey(t *testing.T) {
	t.Parallel()

	repo := &fakeQualityGateRepo{tasks: map[uuid.UUID]*Task{}, gates: map[string]*QualityGate{}}
	completedTask := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}
	repo.tasks[completedTask.ID] = completedTask
	router := newQualityGateRouter(repo)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+completedTask.ID.String()+"/validations/lookahead", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	body := parseQualityGateBody(t, recorder.Body.Bytes())
	if got := body["error"].(map[string]any)["code"]; got != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("error.code = %v, want IDEMPOTENCY_KEY_REQUIRED", got)
	}
}

func TestQualityGateEnqueue_Enqueue_DuplicateGateType_Returns200(t *testing.T) {
	t.Parallel()

	repo := &fakeQualityGateRepo{tasks: map[uuid.UUID]*Task{}, gates: map[string]*QualityGate{}}
	completedTask := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}
	repo.tasks[completedTask.ID] = completedTask
	router := newQualityGateRouter(repo)
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+completedTask.ID.String()+"/validations/lookahead", nil)
		req.Header.Set("Idempotency-Key", "idem-1")
		router.ServeHTTP(recorder, req)
		if got := recorder.Code; got != http.StatusOK {
			t.Fatalf("status = %d, want %d", got, http.StatusOK)
		}
	}
	if len(repo.validationTasks) != 1 || len(repo.gates) != 1 {
		t.Fatalf("validationTasks=%d gates=%d, want 1/1", len(repo.validationTasks), len(repo.gates))
	}
}

type fakeQualityGateRepo struct {
	tasks           map[uuid.UUID]*Task
	validationTasks []*Task
	gates           map[string]*QualityGate
	idem            map[string]*Task
}

func (f *fakeQualityGateRepo) GetTask(id uuid.UUID) *Task { return f.tasks[id] }
func (f *fakeQualityGateRepo) EnqueueValidation(idemKey string, taskID uuid.UUID, gateType string) (*Task, *QualityGate) {
	if f.idem == nil { f.idem = map[string]*Task{} }
	if task, ok := f.idem[idemKey]; ok { return task, f.gates[taskID.String()+":"+gateType] }
	task := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "validation", Status: "queued"}
	gate := &QualityGate{ID: uuid.Must(uuid.NewRandom()), BacktestTaskID: taskID, GateType: gateType, Status: "pending"}
	f.validationTasks = append(f.validationTasks, task)
	f.gates[taskID.String()+":"+gateType] = gate
	f.idem[idemKey] = task
	return task, gate
}

func (f *fakeQualityGateRepo) Evaluate(taskID uuid.UUID) (string, string, string, string, []QualityGate, bool) {
	task := f.tasks[taskID]
	if task == nil {
		return "", "", "", "", nil, false
	}
	return task.Status, "ready", "static", "publishable", nil, true
}

func (f *fakeQualityGateRepo) OverrideGate(uuid.UUID, uuid.UUID, string) error { return nil }

func newQualityGateRouter(repo *fakeQualityGateRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := NewValidationsHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/backtests/:id/validations/:gate", handler.Enqueue)
	return router
}

func parseQualityGateBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
