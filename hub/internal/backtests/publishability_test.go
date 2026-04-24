//go:build integration

package backtests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/control/audit"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestPublishability_AllGreen_Publishable(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "ready", "static", "publishable", []QualityGate{{GateType: "lookahead", Status: "passed"}})
	service := NewPublishabilityService(repo, &fakeAuditLog{})
	result, err := service.EvaluatePublishability(nil, taskID)
	if err != nil {
		t.Fatalf("EvaluatePublishability() error = %v", err)
	}
	if result.Status != "publishable" {
		t.Fatalf("status = %q, want publishable", result.Status)
	}
}

func TestPublishability_DataNotReady_BlocksEvenIfGatePassed(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "preparing", "static", "publishable", []QualityGate{{GateType: "lookahead", Status: "passed"}})
	service := NewPublishabilityService(repo, &fakeAuditLog{})
	result, err := service.EvaluatePublishability(nil, taskID)
	if err != nil {
		t.Fatalf("EvaluatePublishability() error = %v", err)
	}
	if result.Reason != "data_not_ready" {
		t.Fatalf("reason = %q, want data_not_ready", result.Reason)
	}
}

func TestPublishability_DynamicPairlist_Blocks(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "ready", "dynamic_resolved", "publishable", []QualityGate{{GateType: "lookahead", Status: "passed"}})
	service := NewPublishabilityService(repo, &fakeAuditLog{})
	result, err := service.EvaluatePublishability(nil, taskID)
	if err != nil {
		t.Fatalf("EvaluatePublishability() error = %v", err)
	}
	if result.Reason != "dynamic_pairlist_not_frozen" {
		t.Fatalf("reason = %q, want dynamic_pairlist_not_frozen", result.Reason)
	}
}

func TestPublishability_FailedGate_Blocks(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "ready", "static", "publishable", []QualityGate{{GateType: "lookahead", Status: "failed"}})
	service := NewPublishabilityService(repo, &fakeAuditLog{})
	result, err := service.EvaluatePublishability(nil, taskID)
	if err != nil {
		t.Fatalf("EvaluatePublishability() error = %v", err)
	}
	if result.Reason != "quality_gate_failed" {
		t.Fatalf("reason = %q, want quality_gate_failed", result.Reason)
	}
}

func TestPublishability_GrantOverride_WritesAuditAndApprover(t *testing.T) {
	t.Parallel()

	audit := &fakeAuditLog{}
	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "ready", "static", "publishable", []QualityGate{{ID: uuid.Must(uuid.NewRandom()), GateType: "lookahead", Status: "failed"}})
	gateID := repo.gatesByTask[taskID][0].ID
	approver := uuid.Must(uuid.NewRandom())
	service := NewPublishabilityService(repo, audit)

	if err := service.GrantManualOverride(context.Background(), gateID, approver, "reviewed and accepted"); err != nil {
		t.Fatalf("GrantManualOverride() error = %v", err)
	}
	if audit.count != 1 {
		t.Fatalf("audit count = %d, want 1", audit.count)
	}
	if audit.lastEv.Action != "quality_gate.override_granted" {
		t.Fatalf("audit action = %q, want quality_gate.override_granted", audit.lastEv.Action)
	}
	if audit.lastEv.ActorID != approver.String() {
		t.Fatalf("audit actor = %q, want %q", audit.lastEv.ActorID, approver.String())
	}
	if audit.lastEv.TargetID != gateID.String() {
		t.Fatalf("audit target = %q, want %q", audit.lastEv.TargetID, gateID.String())
	}
	if repo.gatesByTask[taskID][0].OverrideBy == nil {
		t.Fatal("override_by is nil")
	}
	result, err := service.EvaluatePublishability(nil, taskID)
	if err != nil {
		t.Fatalf("EvaluatePublishability() error = %v", err)
	}
	if result.Status != "publishable" {
		t.Fatalf("status = %q, want publishable", result.Status)
	}
}

func TestPublishability_GrantOverride_RequiresReason(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	service := NewPublishabilityService(repo, &fakeAuditLog{})
	err := service.GrantManualOverride(context.Background(), uuid.Must(uuid.NewRandom()), uuid.Must(uuid.NewRandom()), "")
	if err == nil {
		t.Fatal("GrantManualOverride() error = nil, want error")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok || apiErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("error = %#v, want VALIDATION_ERROR", err)
	}
}

func TestPublishability_Handler_ReturnsPublishabilityAndGates(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID := seedPublishabilityTask(repo, "completed", "ready", "static", "publishable", []QualityGate{{GateType: "lookahead", Status: "failed"}})
	handler := NewValidationsHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/backtests/:id/validations", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/backtests/"+taskID.String()+"/validations", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parsePublishabilityBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	if data["publishability"].(map[string]any)["reason"] != "quality_gate_failed" {
		t.Fatalf("publishability = %v", data["publishability"])
	}
}

func TestValidationsHandlerOverride_EmptyReason_Returns400(t *testing.T) {
	t.Parallel()

	repo := newPublishabilityRepo()
	taskID, gateID := seedFailedGate(repo)
	handler := NewValidationsHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/backtests/:id/validations/:gate/override", func(c *gin.Context) {
		c.Set("role", "admin")
		c.Set("actor_id", uuid.Must(uuid.NewRandom()).String())
		handler.Override(c)
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+taskID.String()+"/validations/"+gateID.String()+"/override", bytes.NewBufferString(`{"reason":""}`))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("VALIDATION_ERROR")) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

type fakePublishabilityRepo struct {
	tasks          map[uuid.UUID]*Task
	dataStatus     map[uuid.UUID]string
	pairlistSource map[uuid.UUID]string
	reproMode      map[uuid.UUID]string
	gatesByTask    map[uuid.UUID][]QualityGate
	gateIndex      map[uuid.UUID]uuid.UUID
}

func newPublishabilityRepo() *fakePublishabilityRepo {
	return &fakePublishabilityRepo{
		tasks:          map[uuid.UUID]*Task{},
		dataStatus:     map[uuid.UUID]string{},
		pairlistSource: map[uuid.UUID]string{},
		reproMode:      map[uuid.UUID]string{},
		gatesByTask:    map[uuid.UUID][]QualityGate{},
		gateIndex:      map[uuid.UUID]uuid.UUID{},
	}
}

func seedPublishabilityTask(repo *fakePublishabilityRepo, taskStatus, dataStatus, pairlistSource, mode string, gates []QualityGate) uuid.UUID {
	taskID := uuid.Must(uuid.NewRandom())
	repo.tasks[taskID] = &Task{ID: taskID, Type: "backtest", Status: taskStatus}
	repo.dataStatus[taskID] = dataStatus
	repo.pairlistSource[taskID] = pairlistSource
	repo.reproMode[taskID] = mode
	for i := range gates {
		if gates[i].ID == uuid.Nil {
			gates[i].ID = uuid.Must(uuid.NewRandom())
		}
		repo.gateIndex[gates[i].ID] = taskID
	}
	repo.gatesByTask[taskID] = gates
	return taskID
}

func seedFailedGate(repo *fakePublishabilityRepo) (uuid.UUID, uuid.UUID) {
	gateID := uuid.Must(uuid.NewRandom())
	taskID := seedPublishabilityTask(repo, "completed", "ready", "static", "publishable", []QualityGate{{ID: gateID, GateType: "lookahead", Status: "failed"}})
	return taskID, gateID
}

func (f *fakePublishabilityRepo) GetTask(id uuid.UUID) *Task { return f.tasks[id] }
func (f *fakePublishabilityRepo) EnqueueValidation(string, uuid.UUID, string) (*Task, *QualityGate) {
	return nil, nil
}
func (f *fakePublishabilityRepo) Evaluate(taskID uuid.UUID) (string, string, string, string, []QualityGate, bool) {
	task := f.tasks[taskID]
	if task == nil {
		return "", "", "", "", nil, false
	}
	return task.Status, f.dataStatus[taskID], f.pairlistSource[taskID], f.reproMode[taskID], f.gatesByTask[taskID], true
}
func (f *fakePublishabilityRepo) OverrideGate(gateID uuid.UUID, approver uuid.UUID, reason string) error {
	taskID := f.gateIndex[gateID]
	gates := f.gatesByTask[taskID]
	for i := range gates {
		if gates[i].ID == gateID {
			gates[i].OverrideBy = &approver
			gates[i].OverrideReason = reason
			f.gatesByTask[taskID] = gates
			return nil
		}
	}
	return nil
}

type fakeAuditLog struct {
	count  int
	lastEv audit.Event
}

func (f *fakeAuditLog) Append(_ context.Context, ev audit.Event) ([]byte, error) {
	f.count++
	f.lastEv = ev
	return []byte("fake-entry-hash"), nil
}

func parsePublishabilityBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
