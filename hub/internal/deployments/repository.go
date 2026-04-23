package deployments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Deployment struct {
	ID               uuid.UUID
	SourceTaskID     uuid.UUID
	TargetBotID      uuid.UUID
	LaunchManifestID uuid.UUID
	Mode             string
	DriftStatus      string
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
}

type DeploymentDetail struct {
	Deployment
	ConfigRef              string
	DataSnapshotID         *uuid.UUID
	PairlistSnapshotID     *uuid.UUID
	ImageDigest            string
	TargetFreqtradeVersion string
}

type deploymentModel struct {
	ID               uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	SourceTaskID     uuid.UUID `gorm:"column:source_task_id;type:uuid"`
	TargetBotID      uuid.UUID `gorm:"column:target_bot_id;type:uuid"`
	LaunchManifestID uuid.UUID `gorm:"column:launch_manifest_id;type:uuid"`
	Mode             string    `gorm:"column:mode"`
	DriftStatus      string    `gorm:"column:drift_status"`
	CreatedBy        uuid.UUID `gorm:"column:created_by;type:uuid"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (deploymentModel) TableName() string { return "deployments" }

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, d Deployment) error {
	model := deploymentModel{ID: d.ID, SourceTaskID: d.SourceTaskID, TargetBotID: d.TargetBotID, LaunchManifestID: d.LaunchManifestID, Mode: d.Mode, CreatedBy: d.CreatedBy}
	if d.DriftStatus == "" {
		return r.db.WithContext(ctx).Omit("drift_status").Create(&model).Error
	}
	model.DriftStatus = d.DriftStatus
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r *Repository) ListByBot(ctx context.Context, botID uuid.UUID, mode string, limit int) ([]Deployment, error) {
	return r.List(ctx, &botID, mode, limit)
}

func (r *Repository) List(ctx context.Context, botID *uuid.UUID, mode string, limit int) ([]Deployment, error) {
	query := r.db.WithContext(ctx).Order("created_at DESC")
	if botID != nil {
		query = query.Where("target_bot_id = ?", *botID)
	}
	if mode != "" {
		query = query.Where("mode = ?", mode)
	}
	if limit > 0 {
		query = query.Limit(limit)
	}
	var models []deploymentModel
	if err := query.Find(&models).Error; err != nil {
		return nil, err
	}
	items := make([]Deployment, 0, len(models))
	for _, model := range models {
		items = append(items, Deployment{ID: model.ID, SourceTaskID: model.SourceTaskID, TargetBotID: model.TargetBotID, LaunchManifestID: model.LaunchManifestID, Mode: model.Mode, DriftStatus: model.DriftStatus, CreatedBy: model.CreatedBy, CreatedAt: model.CreatedAt})
	}
	return items, nil
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (*Deployment, error) {
	var model deploymentModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "deployment not found"}
		}
		return nil, err
	}
	return &Deployment{
		ID:               model.ID,
		SourceTaskID:     model.SourceTaskID,
		TargetBotID:      model.TargetBotID,
		LaunchManifestID: model.LaunchManifestID,
		Mode:             model.Mode,
		DriftStatus:      model.DriftStatus,
		CreatedBy:        model.CreatedBy,
		CreatedAt:        model.CreatedAt,
	}, nil
}

func (r *Repository) GetDetail(ctx context.Context, id uuid.UUID) (*DeploymentDetail, error) {
	type detailRow struct {
		ID                     uuid.UUID  `gorm:"column:id"`
		SourceTaskID           uuid.UUID  `gorm:"column:source_task_id"`
		TargetBotID            uuid.UUID  `gorm:"column:target_bot_id"`
		LaunchManifestID       uuid.UUID  `gorm:"column:launch_manifest_id"`
		Mode                   string     `gorm:"column:mode"`
		DriftStatus            string     `gorm:"column:drift_status"`
		CreatedBy              uuid.UUID  `gorm:"column:created_by"`
		CreatedAt              time.Time  `gorm:"column:created_at"`
		ConfigRef              string     `gorm:"column:config_ref"`
		DataSnapshotID         *uuid.UUID `gorm:"column:data_snapshot_id"`
		PairlistSnapshotID     *uuid.UUID `gorm:"column:pairlist_snapshot_id"`
		ImageDigest            string     `gorm:"column:image_digest"`
		TargetFreqtradeVersion string     `gorm:"column:target_freqtrade_version"`
	}

	var row detailRow
	err := r.db.WithContext(ctx).
		Table("deployments AS d").
		Select(`
			d.id,
			d.source_task_id,
			d.target_bot_id,
			d.launch_manifest_id,
			d.mode,
			d.drift_status,
			d.created_by,
			d.created_at,
			lm.config_ref,
			lm.data_snapshot_id,
			lm.pairlist_snapshot_id,
			lm.image_digest,
			lm.target_freqtrade_version
		`).
		Joins("JOIN launch_manifests AS lm ON lm.id = d.launch_manifest_id").
		Where("d.id = ?", id).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "deployment not found"}
		}
		return nil, err
	}

	return &DeploymentDetail{
		Deployment: Deployment{
			ID:               row.ID,
			SourceTaskID:     row.SourceTaskID,
			TargetBotID:      row.TargetBotID,
			LaunchManifestID: row.LaunchManifestID,
			Mode:             row.Mode,
			DriftStatus:      row.DriftStatus,
			CreatedBy:        row.CreatedBy,
			CreatedAt:        row.CreatedAt,
		},
		ConfigRef:              row.ConfigRef,
		DataSnapshotID:         row.DataSnapshotID,
		PairlistSnapshotID:     row.PairlistSnapshotID,
		ImageDigest:            row.ImageDigest,
		TargetFreqtradeVersion: row.TargetFreqtradeVersion,
	}, nil
}

func (r *Repository) UpdateDrift(ctx context.Context, id uuid.UUID, status string) error {
	return r.db.WithContext(ctx).Model(&deploymentModel{}).Where("id = ?", id).Update("drift_status", status).Error
}

func (r *Repository) ExistsDryRun(ctx context.Context, sourceTaskID uuid.UUID) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&deploymentModel{}).Where("source_task_id = ? AND mode = ?", sourceTaskID, "dry_run").Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
