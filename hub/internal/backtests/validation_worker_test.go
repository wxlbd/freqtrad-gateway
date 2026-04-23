//go:build integration

package backtests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestQualityGateExec_Lookahead_HasBias_MarksFailed(t *testing.T) {
	t.Parallel()

	repo, gates := newValidationDeps(t, ValidationPayload{BacktestTaskID: uuid.Must(uuid.NewRandom()), GateType: "lookahead"})
	worker := NewValidationWorker(repo, gates, func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"has_bias":true,"coverage_pct":72}`), nil
	})

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if gates.gate.Status != "failed" {
		t.Fatalf("gate.status = %q, want failed", gates.gate.Status)
	}
}

func TestQualityGateExec_Lookahead_CoverageBelow50_MarksUnverified(t *testing.T) {
	t.Parallel()

	repo, gates := newValidationDeps(t, ValidationPayload{BacktestTaskID: uuid.Must(uuid.NewRandom()), GateType: "lookahead"})
	worker := NewValidationWorker(repo, gates, func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"has_bias":false,"coverage_pct":30}`), nil
	})
	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if gates.gate.Status != "unverified" {
		t.Fatalf("gate.status = %q, want unverified", gates.gate.Status)
	}
}

func TestQualityGateExec_Lookahead_Normal_MarksPassed(t *testing.T) {
	t.Parallel()

	repo, gates := newValidationDeps(t, ValidationPayload{BacktestTaskID: uuid.Must(uuid.NewRandom()), GateType: "lookahead"})
	worker := NewValidationWorker(repo, gates, func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"has_bias":false,"coverage_pct":80}`), nil
	})
	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if gates.gate.Status != "passed" {
		t.Fatalf("gate.status = %q, want passed", gates.gate.Status)
	}
}

func TestQualityGateExec_Recursive_OverThreshold_MarksFailed(t *testing.T) {
	t.Parallel()

	repo, gates := newValidationDeps(t, ValidationPayload{BacktestTaskID: uuid.Must(uuid.NewRandom()), GateType: "recursive"})
	worker := NewValidationWorker(repo, gates, func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"max_deviation":0.05}`), nil
	})
	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if gates.gate.Status != "failed" {
		t.Fatalf("gate.status = %q, want failed", gates.gate.Status)
	}
}

func TestQualityGateExec_Recursive_BelowThreshold_MarksPassed(t *testing.T) {
	t.Parallel()

	repo, gates := newValidationDeps(t, ValidationPayload{BacktestTaskID: uuid.Must(uuid.NewRandom()), GateType: "recursive"})
	worker := NewValidationWorker(repo, gates, func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`{"max_deviation":0.01}`), nil
	})
	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if gates.gate.Status != "passed" {
		t.Fatalf("gate.status = %q, want passed", gates.gate.Status)
	}
}

type fakeValidationRepo struct {
	claimTask       *Task
	completedTaskID *uuid.UUID
	failedTaskID    *uuid.UUID
	failedErrorCode string
}

func (f *fakeValidationRepo) Claim(context.Context, string, string, time.Duration) (*Task, error) { return f.claimTask, nil }
func (f *fakeValidationRepo) Transition(context.Context, uuid.UUID, uuid.UUID, string, string) error { return nil }
func (f *fakeValidationRepo) CompleteTask(_ context.Context, id uuid.UUID, _ uuid.UUID, _ string) error { f.completedTaskID = &id; return nil }
func (f *fakeValidationRepo) FailTask(_ context.Context, id uuid.UUID, _ uuid.UUID, code, _ string) error {
	f.failedTaskID = &id
	f.failedErrorCode = code
	return nil
}
func (f *fakeValidationRepo) ReleaseTask(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (f *fakeValidationRepo) AddEvent(context.Context, uuid.UUID, uuid.UUID, int64, string, *int, string, []byte) error {
	return nil
}

type fakeQualityGateStore struct{ gate *QualityGate }

func (f *fakeQualityGateStore) UpdateStatus(_ context.Context, backtestTaskID uuid.UUID, gateType, status string) error {
	if f.gate.BacktestTaskID != backtestTaskID || f.gate.GateType != gateType {
		return errors.New("gate mismatch")
	}
	f.gate.Status = status
	return nil
}

func newValidationDeps(t *testing.T, payload ValidationPayload) (*fakeValidationRepo, *fakeQualityGateStore) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	leaseID := uuid.Must(uuid.NewRandom())
	return &fakeValidationRepo{claimTask: &Task{ID: uuid.Must(uuid.NewRandom()), Type: "validation", Payload: raw, Status: "claimed", LeaseID: &leaseID}}, &fakeQualityGateStore{gate: &QualityGate{ID: uuid.Must(uuid.NewRandom()), BacktestTaskID: payload.BacktestTaskID, GateType: payload.GateType, Status: "pending"}}
}
