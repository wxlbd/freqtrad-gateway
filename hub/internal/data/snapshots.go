package data

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

var ErrIllegalTransition = errors.New("illegal transition")

type DataSnapshot struct {
	ID                   uuid.UUID `json:"id"`
	Exchange             string    `json:"exchange"`
	TradingMode          string    `json:"trading_mode"`
	CandleTypes          []string  `json:"candle_types"`
	Timeframes           []string  `json:"timeframes"`
	Timerange            string    `json:"timerange"`
	DatadirRef           string    `json:"datadir_ref"`
	PairlistSnapshotID   uuid.UUID `json:"pairlist_snapshot_id"`
	StartupBufferCandles int       `json:"startup_buffer_candles"`
	Status               string    `json:"status"`
	CreatedAt            time.Time `json:"created_at"`
}

type CreateSnapshotInput struct {
	Exchange               string
	TradingMode            string
	CandleTypes            []string
	Timeframes             []string
	Timerange              string
	DatadirRef             string
	PairlistSnapshotID     uuid.UUID
	StrategyStartupCandles int
}

type dataSnapshotModel struct {
	ID                   uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	Exchange             string         `gorm:"column:exchange"`
	TradingMode          string         `gorm:"column:trading_mode"`
	CandleTypes          datatypes.JSON `gorm:"column:candle_types"`
	Timeframes           datatypes.JSON `gorm:"column:timeframes"`
	PairlistSnapshotID   uuid.UUID      `gorm:"column:pairlist_snapshot_id;type:uuid"`
	Timerange            string         `gorm:"column:timerange"`
	DatadirRef           string         `gorm:"column:datadir_ref"`
	StartupBufferCandles int            `gorm:"column:startup_buffer_candles"`
	Status               string         `gorm:"column:status"`
	CreatedAt            time.Time      `gorm:"column:created_at"`
}

func (dataSnapshotModel) TableName() string { return "data_snapshots" }

func (s *Service) CreateSnapshot(ctx context.Context, in CreateSnapshotInput) (*DataSnapshot, error) {
	if in.PairlistSnapshotID == uuid.Nil {
		return nil, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "pairlist_snapshot_id is required", Details: map[string]any{"field": "pairlist_snapshot_id"}}
	}
	candleTypes, err := json.Marshal(in.CandleTypes)
	if err != nil {
		return nil, err
	}
	timeframes, err := json.Marshal(in.Timeframes)
	if err != nil {
		return nil, err
	}
	model := dataSnapshotModel{
		ID:                   uuid.Must(uuid.NewRandom()),
		Exchange:             in.Exchange,
		TradingMode:          in.TradingMode,
		CandleTypes:          candleTypes,
		Timeframes:           timeframes,
		PairlistSnapshotID:   in.PairlistSnapshotID,
		Timerange:            in.Timerange,
		DatadirRef:           in.DatadirRef,
		StartupBufferCandles: ComputeStartupBuffer(in.StrategyStartupCandles, in.Timeframes),
		Status:               "pending",
	}
	if err := s.db.WithContext(ctx).Create(&model).Error; err != nil {
		return nil, err
	}
	return mapDataSnapshot(model)
}

func (s *Service) UpdateSnapshotStatus(ctx context.Context, id uuid.UUID, next string) error {
	var model dataSnapshotModel
	if err := s.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if !isLegalTransition(model.Status, next) {
		return ErrIllegalTransition
	}
	return s.db.WithContext(ctx).Model(&model).Update("status", next).Error
}

func (s *Service) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	return s.db.WithContext(ctx).Model(&dataSnapshotModel{}).Where("id = ?", id).Update("status", status).Error
}

func (s *Service) ListSnapshots(ctx context.Context, status string) ([]*DataSnapshot, error) {
	query := s.db.WithContext(ctx).Model(&dataSnapshotModel{}).Order("created_at ASC")
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var models []dataSnapshotModel
	if err := query.Find(&models).Error; err != nil {
		return nil, err
	}
	items := make([]*DataSnapshot, 0, len(models))
	for _, model := range models {
		item, err := mapDataSnapshot(model)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) GetSnapshot(ctx context.Context, id uuid.UUID) (*DataSnapshot, error) {
	var model dataSnapshotModel
	if err := s.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "data snapshot not found"}
		}
		return nil, err
	}
	return mapDataSnapshot(model)
}

func (s *Service) GetPairlistSnapshot(ctx context.Context, id uuid.UUID) (*Snapshot, []string, error) {
	var model snapshotModel
	if err := s.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "pairlist snapshot not found"}
		}
		return nil, nil, err
	}
	reader, err := s.store.Get(ctx, model.PairlistRef)
	if err != nil {
		return nil, nil, err
	}
	defer reader.Close()
	var pairs []string
	if err := json.NewDecoder(reader).Decode(&pairs); err != nil {
		return nil, nil, err
	}
	sort.Strings(pairs)
	return mapSnapshot(model), pairs, nil
}

func isLegalTransition(current, next string) bool {
	switch current {
	case "pending":
		return next == "preparing"
	case "preparing":
		return next == "ready" || next == "failed"
	default:
		return false
	}
}

func mapDataSnapshot(model dataSnapshotModel) (*DataSnapshot, error) {
	var candleTypes []string
	var timeframes []string
	if err := json.Unmarshal(model.CandleTypes, &candleTypes); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(model.Timeframes, &timeframes); err != nil {
		return nil, err
	}
	return &DataSnapshot{
		ID:                   model.ID,
		Exchange:             model.Exchange,
		TradingMode:          model.TradingMode,
		CandleTypes:          candleTypes,
		Timeframes:           timeframes,
		Timerange:            model.Timerange,
		DatadirRef:           model.DatadirRef,
		PairlistSnapshotID:   model.PairlistSnapshotID,
		StartupBufferCandles: model.StartupBufferCandles,
		Status:               model.Status,
		CreatedAt:            model.CreatedAt,
	}, nil
}
