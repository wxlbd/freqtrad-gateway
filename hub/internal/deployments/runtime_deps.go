package deployments

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/control/audit"
	"github.com/freqtrade/hub/internal/control/idempotency"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/runtimeconfig"
)

const publishIdempotencyScope = "POST:/api/hub/v1/backtests/publish"

type runtimeDeps struct {
	db             *gorm.DB
	repo           *Repository
	publishability *backtests.PublishabilityService
	botService     *bots.Service
	sessionStore   *bots.SessionStore
	store          objectstore.Client
	idem           *idempotency.Store
	audit          *audit.Service
}

func NewRuntimeDeps(
	db *gorm.DB,
	repo *Repository,
	publishability *backtests.PublishabilityService,
	botService *bots.Service,
	sessionStore *bots.SessionStore,
	store objectstore.Client,
	idem *idempotency.Store,
	auditService *audit.Service,
) *runtimeDeps {
	return &runtimeDeps{
		db:             db,
		repo:           repo,
		publishability: publishability,
		botService:     botService,
		sessionStore:   sessionStore,
		store:          store,
		idem:           idem,
		audit:          auditService,
	}
}

func (d *runtimeDeps) EvaluatePublishability(taskID uuid.UUID) *backtests.Publishability {
	result, err := d.publishability.EvaluatePublishability(context.Background(), taskID)
	if err != nil {
		return nil
	}
	return result
}

func (d *runtimeDeps) GetBot(botID uuid.UUID) *bots.Bot {
	bot, err := d.botService.Get(context.Background(), botID)
	if err != nil {
		return nil
	}
	return bot
}

func (d *runtimeDeps) LaunchManifestID(taskID uuid.UUID) uuid.UUID {
	var raw string
	if err := d.db.Raw(`SELECT payload ->> 'launch_manifest_id' FROM worker_tasks WHERE id = ?`, taskID).Row().Scan(&raw); err != nil {
		return uuid.Nil
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return parsed
}

func (d *runtimeDeps) ReloadConfig(botID uuid.UUID) error {
	client, err := d.clientForBot(context.Background(), botID)
	if err != nil {
		return err
	}
	return client.ReloadConfig(context.Background(), botID)
}

func (d *runtimeDeps) ObserveDrift(botID uuid.UUID, launchManifestID uuid.UUID) string {
	service := runtimeconfig.NewDriftService(d.db, d.store, func(ctx context.Context, id uuid.UUID) (map[string]any, error) {
		client, err := d.clientForBot(ctx, id)
		if err != nil {
			return nil, err
		}
		return client.ShowConfigMap(ctx, id)
	})
	report, err := service.Observe(context.Background(), botID, launchManifestID)
	if err != nil {
		return "error"
	}
	return report.Status
}

func (d *runtimeDeps) CreateDeployment(item Deployment) error {
	return d.repo.Create(context.Background(), item)
}

func (d *runtimeDeps) AppendAudit(item Deployment, idemKey string) {
	if d.audit == nil {
		return
	}
	result, _ := json.Marshal(item)
	_, _ = d.audit.Append(context.Background(), audit.Event{
		ActorID:        item.CreatedBy.String(),
		TargetID:       item.ID.String(),
		Action:         actionForMode(item.Mode),
		TargetType:     "deployment",
		IdempotencyKey: idemKey,
		ResultJSON:     result,
	})
}

func (d *runtimeDeps) Idempotent(key string) (*Deployment, bool) {
	if d.idem == nil {
		return nil, false
	}
	record, err := d.idem.Get(context.Background(), publishIdempotencyScope, key)
	if err != nil || record == nil {
		return nil, false
	}
	var item Deployment
	if err := json.Unmarshal(record.ResponseBody, &item); err != nil {
		return nil, false
	}
	return &item, true
}

func (d *runtimeDeps) SaveIdempotent(key string, item Deployment) {
	if d.idem == nil {
		return
	}
	body, err := json.Marshal(item)
	if err != nil {
		return
	}
	hash := sha256.Sum256(body)
	resourceID := item.ID
	_ = d.idem.Save(context.Background(), idempotency.Record{
		Scope:          publishIdempotencyScope,
		IdempotencyKey: key,
		RequestHash:    hash[:],
		ResponseStatus: 200,
		ResponseBody:   body,
		ResourceID:     &resourceID,
	})
}

func (d *runtimeDeps) ExistsDryRun(taskID uuid.UUID) bool {
	exists, err := d.repo.ExistsDryRun(context.Background(), taskID)
	return err == nil && exists
}

func (d *runtimeDeps) clientForBot(ctx context.Context, botID uuid.UUID) (*bots.FreqtradeClient, error) {
	bot, err := d.botService.Get(ctx, botID)
	if err != nil {
		return nil, err
	}
	return bots.NewFreqtradeClient(bot.BaseURL, d.sessionStore, nil), nil
}

func actionForMode(mode string) string {
	if mode == "live" {
		return "deployment.publish_live"
	}
	return "deployment.publish_dry_run"
}
