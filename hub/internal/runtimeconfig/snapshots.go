package runtimeconfig

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Snapshot struct {
	ID     uuid.UUID
	SHA256 []byte
	S3Key  string
}

type Manifest struct {
	ID                     uuid.UUID
	StrategyRevisionID     *uuid.UUID
	DataSnapshotID         *uuid.UUID
	PairlistSnapshotID     *uuid.UUID
	ConfigRef              string
	ConfigFiles            []string
	CLIArgs                []string
	EnvOverridesRef        string
	ImageDigest            string
	TargetFreqtradeVersion string
	CreatedAt              time.Time
}

type snapshotModel struct {
	ID        uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	SHA256    []byte    `gorm:"column:sha256"`
	S3Key     string    `gorm:"column:s3_key"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (snapshotModel) TableName() string { return "config_snapshots" }

type manifestModel struct {
	ID                     uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	StrategyRevisionID     *uuid.UUID     `gorm:"column:strategy_revision_id;type:uuid"`
	ConfigRef              string         `gorm:"column:config_ref"`
	DataSnapshotID         *uuid.UUID     `gorm:"column:data_snapshot_id;type:uuid"`
	PairlistSnapshotID     *uuid.UUID     `gorm:"column:pairlist_snapshot_id;type:uuid"`
	ConfigFiles            datatypes.JSON `gorm:"column:config_files"`
	CLIArgs                datatypes.JSON `gorm:"column:cli_args"`
	EnvOverridesRef        string         `gorm:"column:env_overrides_ref"`
	ImageDigest            string         `gorm:"column:image_digest"`
	TargetFreqtradeVersion string         `gorm:"column:target_freqtrade_version"`
	CreatedAt              time.Time      `gorm:"column:created_at"`
}

func (manifestModel) TableName() string { return "launch_manifests" }

func (s *Service) SaveConfig(ctx context.Context, raw []byte) (*Snapshot, error) {
	if s.db == nil || s.store == nil {
		return nil, fmt.Errorf("snapshot service not configured")
	}
	sum := sha256.Sum256(raw)
	var existing snapshotModel
	err := s.db.WithContext(ctx).Where("sha256 = ?", sum[:]).Take(&existing).Error
	if err == nil {
		return &Snapshot{ID: existing.ID, SHA256: existing.SHA256, S3Key: existing.S3Key}, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	s3Key := fmt.Sprintf("configs/%x.json", sum)
	if err := s.store.Put(ctx, s3Key, bytes.NewReader(raw), int64(len(raw)), "application/json"); err != nil {
		return nil, err
	}
	model := snapshotModel{ID: uuid.Must(uuid.NewRandom()), SHA256: sum[:], S3Key: s3Key}
	if err := s.db.WithContext(ctx).Create(&model).Error; err != nil {
		return nil, err
	}
	return &Snapshot{ID: model.ID, SHA256: model.SHA256, S3Key: model.S3Key}, nil
}

func (s *Service) CreateManifest(ctx context.Context, manifest Manifest) (*Manifest, error) {
	if s.db == nil {
		return nil, fmt.Errorf("snapshot service not configured")
	}
	if manifest.ID == uuid.Nil {
		manifest.ID = uuid.Must(uuid.NewRandom())
	}
	configFiles, _ := json.Marshal(manifest.ConfigFiles)
	cliArgs, _ := json.Marshal(manifest.CLIArgs)
	model := manifestModel{
		ID:                     manifest.ID,
		StrategyRevisionID:     manifest.StrategyRevisionID,
		ConfigRef:              manifest.ConfigRef,
		DataSnapshotID:         manifest.DataSnapshotID,
		PairlistSnapshotID:     manifest.PairlistSnapshotID,
		ConfigFiles:            configFiles,
		CLIArgs:                cliArgs,
		EnvOverridesRef:        manifest.EnvOverridesRef,
		ImageDigest:            manifest.ImageDigest,
		TargetFreqtradeVersion: manifest.TargetFreqtradeVersion,
	}
	if err := s.db.WithContext(ctx).Create(&model).Error; err != nil {
		return nil, err
	}
	manifest.CreatedAt = model.CreatedAt
	return &manifest, nil
}

func (s *Service) GetManifest(ctx context.Context, id uuid.UUID) (*Manifest, error) {
	var model manifestModel
	if err := s.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "launch manifest not found"}
		}
		return nil, err
	}
	var configFiles []string
	var cliArgs []string
	_ = json.Unmarshal(model.ConfigFiles, &configFiles)
	_ = json.Unmarshal(model.CLIArgs, &cliArgs)
	return &Manifest{
		ID:                     model.ID,
		StrategyRevisionID:     model.StrategyRevisionID,
		DataSnapshotID:         model.DataSnapshotID,
		PairlistSnapshotID:     model.PairlistSnapshotID,
		ConfigRef:              model.ConfigRef,
		ConfigFiles:            configFiles,
		CLIArgs:                cliArgs,
		EnvOverridesRef:        model.EnvOverridesRef,
		ImageDigest:            model.ImageDigest,
		TargetFreqtradeVersion: model.TargetFreqtradeVersion,
		CreatedAt:              model.CreatedAt,
	}, nil
}
