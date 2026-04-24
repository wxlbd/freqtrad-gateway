//go:build integration

package backtests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestBacktestHandler_CreateReturns201(t *testing.T) {
	t.Parallel()

	repo := &fakeBacktestHandlerRepo{dataStatuses: map[uuid.UUID]string{uuid.Must(uuid.NewRandom()): "ready"}}
	var dataSnapshotID uuid.UUID
	for id := range repo.dataStatuses {
		dataSnapshotID = id
	}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/backtests", handler.Create)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests", bytes.NewBufferString(`{"launch_manifest_id":"`+uuid.Must(uuid.NewRandom()).String()+`","data_snapshot_id":"`+dataSnapshotID.String()+`","strategy_ref":"s3://strategy"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusCreated {
		t.Fatalf("status = %d, want %d", got, http.StatusCreated)
	}
	body := parseBacktestBody(t, recorder.Body.Bytes())
	if got := body["data"].(map[string]any)["status"]; got != "queued" {
		t.Fatalf("data.status = %v, want queued", got)
	}
}

func TestBacktestHandler_CreateRejectsWhenDataNotReady(t *testing.T) {
	t.Parallel()

	repo := &fakeBacktestHandlerRepo{dataStatuses: map[uuid.UUID]string{uuid.Must(uuid.NewRandom()): "preparing"}}
	var dataSnapshotID uuid.UUID
	for id := range repo.dataStatuses {
		dataSnapshotID = id
	}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/backtests", handler.Create)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests", bytes.NewBufferString(`{"launch_manifest_id":"`+uuid.Must(uuid.NewRandom()).String()+`","data_snapshot_id":"`+dataSnapshotID.String()+`","strategy_ref":"s3://strategy"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func TestBacktestHandler_ListFilterByStatus(t *testing.T) {
	t.Parallel()

	repo := &fakeBacktestHandlerRepo{tasks: []*Task{{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}, {ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "completed"}, {ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "queued"}}}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/backtests", handler.List)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/backtests?status=completed", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseBacktestBody(t, recorder.Body.Bytes())
	items := body["data"].([]any)
	if len(items) != 2 {
		t.Fatalf("len(data) = %d, want 2", len(items))
	}
}

func TestBacktestHandler_GetDetailIncludesMetrics(t *testing.T) {
	t.Parallel()

	taskID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestHandlerRepo{detailTask: &Task{ID: taskID, Type: "backtest", Status: "completed"}, detailResult: &BacktestResult{TaskID: taskID, Metrics: map[string]any{"total_profit": 12.34}}}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/backtests/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/backtests/"+taskID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseBacktestBody(t, recorder.Body.Bytes())
	result := body["data"].(map[string]any)["result"].(map[string]any)
	metrics := result["metrics"].(map[string]any)
	if got := metrics["total_profit"]; got == nil {
		t.Fatalf("metrics.total_profit = %v, want non-nil", got)
	}
}

func TestHandlerGet_IncludesEventsAndArtifactPrefix(t *testing.T) {
	t.Parallel()

	taskID := uuid.Must(uuid.NewRandom())
	dataSnapshotID := uuid.Must(uuid.NewRandom())
	launchManifestID := uuid.Must(uuid.NewRandom())
	payload, err := json.Marshal(BacktestPayload{
		LaunchManifestID: launchManifestID,
		DataSnapshotID:   dataSnapshotID,
		StrategyRef:      "s3://strategies/sample.py",
	})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	repo := &fakeBacktestHandlerRepo{
		detailTask: &Task{ID: taskID, Type: "backtest", Status: "completed", Payload: payload},
		detailResult: &BacktestResult{
			TaskID:         taskID,
			AnalysisPrefix: "backtests/" + taskID.String() + "/analysis",
			Metrics:        map[string]any{"total_profit": 12.34},
		},
		detailEvents: []TaskEvent{{EventSeq: 1, Phase: "running", ProgressPct: ptrInt(50), Message: "half"}},
	}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/backtests/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/backtests/"+taskID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`"launch_manifest_id"`, `"data_snapshot_id"`, `"strategy_ref"`, `"events"`, `"artifact_prefix"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("body missing %s: %s", expected, body)
		}
	}
}

func TestBacktestHandler_GetNotFound_Returns404(t *testing.T) {
	t.Parallel()

	repo := &fakeBacktestHandlerRepo{}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/backtests/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/backtests/"+uuid.Must(uuid.NewRandom()).String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", got, http.StatusNotFound)
	}
}

func TestBacktestHandler_CreateIdempotent(t *testing.T) {
	t.Parallel()

	repo := &fakeBacktestHandlerRepo{dataStatuses: map[uuid.UUID]string{uuid.Must(uuid.NewRandom()): "ready"}}
	var dataSnapshotID uuid.UUID
	for id := range repo.dataStatuses {
		dataSnapshotID = id
	}
	handler := NewHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/backtests", handler.Create)

	body := `{"launch_manifest_id":"` + uuid.Must(uuid.NewRandom()).String() + `","data_snapshot_id":"` + dataSnapshotID.String() + `","strategy_ref":"s3://strategy"}`
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "idem-1")
		router.ServeHTTP(recorder, req)
	}
	if len(repo.tasks) != 1 {
		t.Fatalf("task rows = %d, want 1", len(repo.tasks))
	}
}

type fakeBacktestHandlerRepo struct {
	tasks        []*Task
	dataStatuses map[uuid.UUID]string
	detailTask   *Task
	detailResult *BacktestResult
	detailEvents []TaskEvent
	idempotent   map[string]*Task
}

func (f *fakeBacktestHandlerRepo) CreateTask(idempotencyKey string, _ uuid.UUID, dataSnapshotID uuid.UUID, _ string) (*Task, error) {
	if f.idempotent == nil {
		f.idempotent = map[string]*Task{}
	}
	if existing, ok := f.idempotent[idempotencyKey]; ok {
		return existing, nil
	}
	task := &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Status: "queued"}
	f.tasks = append(f.tasks, task)
	f.idempotent[idempotencyKey] = task
	return task, nil
}

func (f *fakeBacktestHandlerRepo) DataSnapshotStatus(id uuid.UUID) string { return f.dataStatuses[id] }
func (f *fakeBacktestHandlerRepo) ListTasks(status string) []*Task {
	items := make([]*Task, 0)
	for _, task := range f.tasks {
		if status == "" || task.Status == status {
			items = append(items, task)
		}
	}
	return items
}
func (f *fakeBacktestHandlerRepo) GetTaskDetail(id uuid.UUID) (*Task, *BacktestResult, []TaskEvent, error) {
	if f.detailTask != nil && f.detailTask.ID == id {
		return f.detailTask, f.detailResult, f.detailEvents, nil
	}
	return nil, nil, nil, nil
}

func parseBacktestBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}

func ptrInt(value int) *int { return &value }
