package backtests

import "github.com/google/uuid"

type QualityGate struct {
	ID             uuid.UUID
	BacktestTaskID uuid.UUID
	GateType       string
	Status         string
	CoveragePct    float64
	OverrideBy     *uuid.UUID
	OverrideReason string
}

type ValidationQueue interface {
	GetTask(id uuid.UUID) *Task
	EnqueueValidation(idemKey string, taskID uuid.UUID, gateType string) (*Task, *QualityGate)
	Evaluate(taskID uuid.UUID) (taskStatus, dataStatus, pairlistSource, reproducibilityMode string, gates []QualityGate, ok bool)
	OverrideGate(gateID uuid.UUID, approver uuid.UUID, reason string) error
}
