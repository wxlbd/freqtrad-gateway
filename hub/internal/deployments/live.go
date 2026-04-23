package deployments

import (
	"context"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

// PublishLive 执行 live 发布编排，严格按任务 28 的前置校验顺序：
//  1. 幂等命中直接返回
//  2. confirm phrase 校验
//  3. publishability 为 publishable
//  4. 目标 bot 模式为 trade_live
//  5. 存在 dry-run 历史
//  6. 调用上游 reload-config、写 deployment 与审计链
func (s *Service) PublishLive(_ context.Context, taskID, targetBotID, actorID uuid.UUID, idemKey, confirmPhrase string) (*Deployment, error) {
	if existing, ok := s.deps.Idempotent(idemKey); ok {
		return existing, nil
	}
	if confirmPhrase != "PUBLISH LIVE" {
		return nil, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "invalid confirm phrase"}
	}
	if result := s.deps.EvaluatePublishability(taskID); result == nil || result.Status != "publishable" {
		return nil, &httpx.APIError{Status: 409, Code: "BACKTEST_NOT_PUBLISHABLE", Message: "backtest not publishable"}
	}
	bot := s.deps.GetBot(targetBotID)
	if bot == nil {
		return nil, &httpx.APIError{Status: 404, Code: "BOT_NOT_FOUND", Message: "bot not found"}
	}
	if bot.Mode != "trade_live" {
		return nil, &httpx.APIError{Status: 409, Code: "BOT_MODE_MISMATCH", Message: "bot mode mismatch"}
	}
	if !s.deps.ExistsDryRun(taskID) {
		return nil, &httpx.APIError{Status: 409, Code: "LIVE_REQUIRES_DRY_RUN_HISTORY", Message: "live publish requires dry-run history"}
	}
	launchManifestID := s.deps.LaunchManifestID(taskID)
	if err := s.deps.ReloadConfig(targetBotID); err != nil {
		return nil, err
	}
	deployment := Deployment{
		ID:               uuid.Must(uuid.NewRandom()),
		SourceTaskID:     taskID,
		TargetBotID:      targetBotID,
		LaunchManifestID: launchManifestID,
		Mode:             "live",
		DriftStatus:      s.deps.ObserveDrift(targetBotID, launchManifestID),
		CreatedBy:        actorID,
	}
	if err := s.deps.CreateDeployment(deployment); err != nil {
		return nil, err
	}
	s.deps.AppendAudit(deployment, idemKey)
	s.deps.SaveIdempotent(idemKey, deployment)
	return &deployment, nil
}
