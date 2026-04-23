package deployments

import (
	"context"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type publishDeps interface {
	EvaluatePublishability(taskID uuid.UUID) *backtests.Publishability
	GetBot(botID uuid.UUID) *bots.Bot
	LaunchManifestID(taskID uuid.UUID) uuid.UUID
	ReloadConfig(botID uuid.UUID) error
	ObserveDrift(botID uuid.UUID, launchManifestID uuid.UUID) string
	CreateDeployment(d Deployment) error
	AppendAudit(d Deployment, idemKey string)
	Idempotent(key string) (*Deployment, bool)
	SaveIdempotent(key string, d Deployment)
	ExistsDryRun(taskID uuid.UUID) bool
}

type Service struct{ deps publishDeps }

func NewService(deps publishDeps) *Service { return &Service{deps: deps} }

func (s *Service) PublishDryRun(_ context.Context, taskID, targetBotID, actorID uuid.UUID, idemKey string) (*Deployment, error) {
	if existing, ok := s.deps.Idempotent(idemKey); ok {
		return existing, nil
	}
	if result := s.deps.EvaluatePublishability(taskID); result == nil || result.Status != "publishable" {
		return nil, &httpx.APIError{Status: 409, Code: "BACKTEST_NOT_PUBLISHABLE", Message: "backtest not publishable"}
	}
	bot := s.deps.GetBot(targetBotID)
	if bot == nil {
		return nil, &httpx.APIError{Status: 404, Code: "BOT_NOT_FOUND", Message: "bot not found"}
	}
	if bot.Mode != "trade_dry" {
		return nil, &httpx.APIError{Status: 409, Code: "BOT_MODE_MISMATCH", Message: "bot mode mismatch"}
	}
	launchManifestID := s.deps.LaunchManifestID(taskID)
	if err := s.deps.ReloadConfig(targetBotID); err != nil {
		return nil, err
	}
	deployment := Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: taskID, TargetBotID: targetBotID, LaunchManifestID: launchManifestID, Mode: "dry_run", DriftStatus: s.deps.ObserveDrift(targetBotID, launchManifestID), CreatedBy: actorID}
	if err := s.deps.CreateDeployment(deployment); err != nil {
		return nil, err
	}
	s.deps.AppendAudit(deployment, idemKey)
	s.deps.SaveIdempotent(idemKey, deployment)
	return &deployment, nil
}
