//go:build integration

package deployments

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestPublishDryRun_NotPublishable_Returns409(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeDeps{publishability: &backtests.Publishability{Status: "not_publishable", Reason: "quality_gate_failed"}})
	_, err := svc.PublishDryRun(context.Background(), uuid.Must(uuid.NewRandom()), uuid.Must(uuid.NewRandom()), uuid.Must(uuid.NewRandom()), "idem-1")
	if err == nil {
		t.Fatal("PublishDryRun() error = nil, want error")
	}
	apiErr := err.(*httpx.APIError)
	if apiErr.Code != "BACKTEST_NOT_PUBLISHABLE" {
		t.Fatalf("error.code = %q, want BACKTEST_NOT_PUBLISHABLE", apiErr.Code)
	}
}

func TestPublishDryRun_WrongBotMode_Returns409(t *testing.T) {
	t.Parallel()

	deps := &fakeDeps{publishability: &backtests.Publishability{Status: "publishable"}, bot: &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: "trade_live"}, launchManifestID: uuid.Must(uuid.NewRandom())}
	svc := NewService(deps)
	_, err := svc.PublishDryRun(context.Background(), uuid.Must(uuid.NewRandom()), deps.bot.ID, uuid.Must(uuid.NewRandom()), "idem-1")
	if err == nil {
		t.Fatal("PublishDryRun() error = nil, want error")
	}
	apiErr := err.(*httpx.APIError)
	if apiErr.Code != "BOT_MODE_MISMATCH" {
		t.Fatalf("error.code = %q, want BOT_MODE_MISMATCH", apiErr.Code)
	}
}

func TestPublishDryRun_CreatesDeploymentAndAudit(t *testing.T) {
	t.Parallel()

	deps := &fakeDeps{publishability: &backtests.Publishability{Status: "publishable"}, bot: &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: "trade_dry"}, launchManifestID: uuid.Must(uuid.NewRandom()), driftStatus: "no_drift"}
	svc := NewService(deps)
	deployment, err := svc.PublishDryRun(context.Background(), uuid.Must(uuid.NewRandom()), deps.bot.ID, uuid.Must(uuid.NewRandom()), "idem-1")
	if err != nil {
		t.Fatalf("PublishDryRun() error = %v", err)
	}
	if len(deps.created) != 1 || deps.auditCount != 1 {
		t.Fatalf("created=%d audit=%d, want 1/1", len(deps.created), deps.auditCount)
	}
	if deployment.ID == uuid.Nil {
		t.Fatal("deployment.ID is nil")
	}
}

func TestPublishDryRun_PersistsDriftStatus(t *testing.T) {
	t.Parallel()

	deps := &fakeDeps{publishability: &backtests.Publishability{Status: "publishable"}, bot: &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: "trade_dry"}, launchManifestID: uuid.Must(uuid.NewRandom()), driftStatus: "drift"}
	svc := NewService(deps)
	deployment, err := svc.PublishDryRun(context.Background(), uuid.Must(uuid.NewRandom()), deps.bot.ID, uuid.Must(uuid.NewRandom()), "idem-1")
	if err != nil {
		t.Fatalf("PublishDryRun() error = %v", err)
	}
	if deployment.DriftStatus != "drift" {
		t.Fatalf("deployment.DriftStatus = %q, want drift", deployment.DriftStatus)
	}
}

func TestPublishDryRun_IdempotentBySameKey(t *testing.T) {
	t.Parallel()

	deps := &fakeDeps{publishability: &backtests.Publishability{Status: "publishable"}, bot: &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: "trade_dry"}, launchManifestID: uuid.Must(uuid.NewRandom()), driftStatus: "no_drift"}
	svc := NewService(deps)
	taskID := uuid.Must(uuid.NewRandom())
	actorID := uuid.Must(uuid.NewRandom())
	first, err := svc.PublishDryRun(context.Background(), taskID, deps.bot.ID, actorID, "idem-1")
	if err != nil {
		t.Fatalf("PublishDryRun(first) error = %v", err)
	}
	second, err := svc.PublishDryRun(context.Background(), taskID, deps.bot.ID, actorID, "idem-1")
	if err != nil {
		t.Fatalf("PublishDryRun(second) error = %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("deployment ids differ: %s != %s", first.ID, second.ID)
	}
	if len(deps.created) != 1 {
		t.Fatalf("created deployments = %d, want 1", len(deps.created))
	}
}

type fakeDeps struct {
	publishability   *backtests.Publishability
	bot              *bots.Bot
	launchManifestID uuid.UUID
	driftStatus      string
	created          []Deployment
	auditCount       int
	byIdem           map[string]Deployment
}

func (f *fakeDeps) EvaluatePublishability(uuid.UUID) *backtests.Publishability {
	return f.publishability
}
func (f *fakeDeps) GetBot(uuid.UUID) *bots.Bot               { return f.bot }
func (f *fakeDeps) LaunchManifestID(uuid.UUID) uuid.UUID     { return f.launchManifestID }
func (f *fakeDeps) ReloadConfig(uuid.UUID) error             { return nil }
func (f *fakeDeps) ObserveDrift(uuid.UUID, uuid.UUID) string { return f.driftStatus }
func (f *fakeDeps) CreateDeployment(d Deployment) error      { f.created = append(f.created, d); return nil }
func (f *fakeDeps) AppendAudit(Deployment, string)           { f.auditCount++ }
func (f *fakeDeps) Idempotent(key string) (*Deployment, bool) {
	if f.byIdem == nil {
		f.byIdem = map[string]Deployment{}
	}
	d, ok := f.byIdem[key]
	if !ok {
		return nil, false
	}
	return &d, true
}
func (f *fakeDeps) SaveIdempotent(key string, d Deployment) {
	if f.byIdem == nil {
		f.byIdem = map[string]Deployment{}
	}
	f.byIdem[key] = d
}
func (f *fakeDeps) ExistsDryRun(uuid.UUID) bool { return false }
