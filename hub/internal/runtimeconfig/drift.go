package runtimeconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type DriftField struct {
	Path     string          `json:"path"`
	Desired  json.RawMessage `json:"desired"`
	Observed json.RawMessage `json:"observed"`
}

type DriftReport struct {
	Status string       `json:"status"`
	Fields []DriftField `json:"fields"`
}

type ShowConfigFetcher func(ctx context.Context, botID uuid.UUID) (map[string]any, error)

type botRuntimeSnapshotModel struct {
	ID                uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	BotID             uuid.UUID      `gorm:"column:bot_id;type:uuid"`
	LaunchManifestID  uuid.UUID      `gorm:"column:launch_manifest_id;type:uuid"`
	ObservedConfigRef string       `gorm:"column:observed_config_ref"`
	DriftStatus      string         `gorm:"column:drift_status"`
	DriftFields      datatypes.JSON `gorm:"column:drift_fields"`
}

func (botRuntimeSnapshotModel) TableName() string { return "bot_runtime_snapshots" }

func NewDriftService(db *gorm.DB, store objectstore.Client, fetcher ShowConfigFetcher) *Service {
	return &Service{db: db, store: store, showConfigFetcher: fetcher}
}

func ComputeDrift(desired, observed map[string]any) DriftReport {
	paths := make([]string, 0, len(AllowedPaths))
	for path := range AllowedPaths {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	fields := make([]DriftField, 0)
	for _, path := range paths {
		desiredValue := normalizeForPath(path, lookupPath(desired, path))
		observedValue := normalizeForPath(path, lookupPath(observed, path))
		desiredJSON := marshalJSON(desiredValue)
		observedJSON := marshalJSON(observedValue)
		if bytes.Equal(desiredJSON, observedJSON) {
			continue
		}
		fields = append(fields, DriftField{Path: path, Desired: desiredJSON, Observed: observedJSON})
	}
	if len(fields) == 0 {
		return DriftReport{Status: "no_drift", Fields: []DriftField{}}
	}
	return DriftReport{Status: "drift", Fields: fields}
}

func (s *Service) Observe(ctx context.Context, botID, launchManifestID uuid.UUID) (*DriftReport, error) {
	if s.db == nil || s.store == nil || s.showConfigFetcher == nil {
		return nil, fmt.Errorf("drift service not configured")
	}
	var manifest manifestModel
	if err := s.db.WithContext(ctx).Take(&manifest, "id = ?", launchManifestID).Error; err != nil {
		return nil, err
	}
	desiredRaw, err := s.readConfig(ctx, manifest.ConfigRef)
	if err != nil {
		return nil, err
	}
	var desired map[string]any
	if err := json.Unmarshal(desiredRaw, &desired); err != nil {
		return nil, err
	}
	observed, err := s.showConfigFetcher(ctx, botID)
	if err != nil {
		return nil, err
	}
	observedRaw := marshalJSON(observed)
	snapshot, err := s.SaveConfig(ctx, observedRaw)
	if err != nil {
		return nil, err
	}
	report := ComputeDrift(desired, observed)
	fieldsRaw, _ := json.Marshal(report.Fields)
	if err := s.db.WithContext(ctx).Create(&botRuntimeSnapshotModel{
		ID:                uuid.Must(uuid.NewRandom()),
		BotID:             botID,
		LaunchManifestID:  launchManifestID,
		ObservedConfigRef: snapshot.S3Key,
		DriftStatus:       report.Status,
		DriftFields:       fieldsRaw,
	}).Error; err != nil {
		return nil, err
	}
	return &report, nil
}

func (s *Service) readConfig(ctx context.Context, key string) ([]byte, error) {
	reader, err := s.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func lookupPath(root map[string]any, path string) any {
	parts := strings.Split(path, ".")
	var current any = root
	for _, part := range parts {
		asMap, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = asMap[part]
	}
	return current
}

func normalizeForPath(path string, value any) any {
	switch path {
	case "exchange.pair_whitelist", "exchange.pair_blacklist":
		items, ok := value.([]any)
		if !ok {
			return value
		}
		stringsList := make([]string, 0, len(items))
		for _, item := range items {
			if str, ok := item.(string); ok {
				stringsList = append(stringsList, str)
			}
		}
		sort.Strings(stringsList)
		result := make([]any, 0, len(stringsList))
		for _, item := range stringsList {
			result = append(result, item)
		}
		return result
	default:
		return value
	}
}
