package backtests

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type ValidationPayload struct {
	BacktestTaskID uuid.UUID `json:"backtest_task_id"`
	GateType       string    `json:"gate_type"`
}

type validationRepo interface {
	Claim(ctx context.Context, typ, owner string, leaseTTL time.Duration) (*Task, error)
	Transition(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, from, to string) error
	CompleteTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, artifactPrefix string) error
	FailTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, errorCode, errorMessage string) error
}

type qualityGateUpdater interface {
	UpdateStatus(ctx context.Context, backtestTaskID uuid.UUID, gateType, status string) error
}

type ValidationWorker struct {
	repo   validationRepo
	gates  qualityGateUpdater
	execFn func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func NewValidationWorker(repo validationRepo, gates qualityGateUpdater, execFn func(ctx context.Context, name string, args ...string) ([]byte, error)) *ValidationWorker {
	return &ValidationWorker{repo: repo, gates: gates, execFn: execFn}
}

func (w *ValidationWorker) RunOnce(ctx context.Context) (bool, error) {
	task, err := w.repo.Claim(ctx, "validation", "validation-worker", 30*time.Second)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	var payload ValidationPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		return true, err
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "claimed", "preparing"); err != nil {
		return true, err
	}
	args := []string{payload.GateType + "-analysis"}
	output, err := w.execFn(ctx, "freqtrade", args...)
	if err != nil {
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "VALIDATION_FAILED", err.Error())
		return true, nil
	}
	status := computeGateStatus(payload.GateType, output)
	if err := w.gates.UpdateStatus(ctx, payload.BacktestTaskID, payload.GateType, status); err != nil {
		return true, err
	}
	if err := w.repo.CompleteTask(ctx, task.ID, *task.LeaseID, ""); err != nil {
		return true, err
	}
	return true, nil
}

func computeGateStatus(gateType string, output []byte) string {
	threshold := recursiveThreshold()
	if gateType == "lookahead" {
		var result struct {
			HasBias     bool    `json:"has_bias"`
			CoveragePct float64 `json:"coverage_pct"`
		}
		_ = json.Unmarshal(output, &result)
		if result.HasBias {
			return "failed"
		}
		if result.CoveragePct < 50 {
			return "unverified"
		}
		return "passed"
	}
	var result struct { MaxDeviation float64 `json:"max_deviation"` }
	_ = json.Unmarshal(output, &result)
	if result.MaxDeviation < threshold {
		return "passed"
	}
	return "failed"
}

func recursiveThreshold() float64 {
	if value := os.Getenv("HUB_RECURSIVE_THRESHOLD"); value != "" {
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			return parsed
		}
	}
	return 0.02
}
