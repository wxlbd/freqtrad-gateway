package backtests

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/control/audit"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Publishability struct {
	Status string         `json:"status"`
	Reason string         `json:"reason"`
	Detail map[string]any `json:"detail,omitempty"`
}

// AuditAppender 抽象审计链写入接口；`*audit.Service` 天然满足。
// 用窄接口隔离测试与编排层，避免强依赖 audit 包的完整 API。
type AuditAppender interface {
	Append(ctx context.Context, ev audit.Event) ([]byte, error)
}

type PublishabilityService struct {
	repo  ValidationQueue
	audit AuditAppender
}

func NewPublishabilityService(repo ValidationQueue, auditSvc AuditAppender) *PublishabilityService {
	return &PublishabilityService{repo: repo, audit: auditSvc}
}

func (s *PublishabilityService) EvaluatePublishability(_ context.Context, taskID uuid.UUID) (*Publishability, error) {
	taskStatus, dataStatus, pairlistSource, mode, gates, ok := s.repo.Evaluate(taskID)
	if !ok {
		return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "backtest task not found"}
	}
	if taskStatus != "completed" {
		return &Publishability{Status: "not_publishable", Reason: "task_not_completed"}, nil
	}
	if dataStatus != "ready" {
		return &Publishability{Status: "not_publishable", Reason: "data_not_ready"}, nil
	}
	if pairlistSource != "static" {
		return &Publishability{Status: "not_publishable", Reason: "dynamic_pairlist_not_frozen"}, nil
	}
	if mode != "publishable" {
		return &Publishability{Status: "not_publishable", Reason: "not_publishable_mode"}, nil
	}
	for _, gate := range gates {
		if gate.Status == "failed" && gate.OverrideBy == nil {
			return &Publishability{Status: "not_publishable", Reason: "quality_gate_failed"}, nil
		}
		if gate.Status == "unverified" && gate.OverrideBy == nil {
			return &Publishability{Status: "not_publishable", Reason: "quality_gate_unverified"}, nil
		}
	}
	return &Publishability{Status: "publishable"}, nil
}

func (s *PublishabilityService) GrantManualOverride(ctx context.Context, gateID uuid.UUID, approver uuid.UUID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "override reason required"}
	}
	if err := s.repo.OverrideGate(gateID, approver, reason); err != nil {
		return err
	}
	if s.audit != nil {
		requestJSON, _ := json.Marshal(map[string]any{"gate_id": gateID, "reason": reason})
		resultJSON, _ := json.Marshal(map[string]any{"status": "override_granted"})
		if _, err := s.audit.Append(ctx, audit.Event{
			ActorID:     approver.String(),
			TargetID:    gateID.String(),
			Action:      "quality_gate.override_granted",
			TargetType:  "quality_gate",
			RequestJSON: requestJSON,
			ResultJSON:  resultJSON,
		}); err != nil {
			return err
		}
	}
	return nil
}
