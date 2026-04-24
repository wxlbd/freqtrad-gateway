package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/objectstore"
)

type Snapshot struct {
	ID         uuid.UUID `json:"id"`
	SourceType string    `json:"source_type"`
	SHA256     []byte    `json:"-"`
	Ref        string    `json:"pairlist_ref"`
	PairCount  int       `json:"pair_count"`
	CreatedAt  time.Time `json:"created_at"`
}

type ResolvedFetcher func(ctx context.Context, botID uuid.UUID) ([]string, error)

type Service struct {
	db      *gorm.DB
	store   objectstore.Client
	fetcher ResolvedFetcher
}

type snapshotModel struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	SourceType  string    `gorm:"column:source_type"`
	SHA256      []byte    `gorm:"column:sha256"`
	PairlistRef string    `gorm:"column:pairlist_ref"`
	PairCount   int       `gorm:"column:pair_count"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (snapshotModel) TableName() string { return "pairlist_snapshots" }

func NewService(db *gorm.DB, store objectstore.Client, fetcher ResolvedFetcher) *Service {
	return &Service{db: db, store: store, fetcher: fetcher}
}

func (s *Service) FreezeStatic(ctx context.Context, pairs []string) (*Snapshot, error) {
	return s.freeze(ctx, "static", pairs)
}

func (s *Service) FreezeResolved(ctx context.Context, botID uuid.UUID) (*Snapshot, error) {
	if s.fetcher == nil {
		return nil, fmt.Errorf("resolved pairlist fetcher not configured")
	}
	pairs, err := s.fetcher(ctx, botID)
	if err != nil {
		return nil, err
	}
	return s.freeze(ctx, "dynamic_resolved", pairs)
}

func (s *Service) freeze(ctx context.Context, sourceType string, pairs []string) (*Snapshot, error) {
	normalized := normalizePairs(pairs)
	raw := marshalPairlist(normalized)
	sum := sha256.Sum256(raw)
	var existing snapshotModel
	err := s.db.WithContext(ctx).Where("sha256 = ?", sum[:]).Take(&existing).Error
	if err == nil {
		return mapSnapshot(existing), nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	ref := fmt.Sprintf("pairlists/%x.json", sum)
	if err := s.store.Put(ctx, ref, bytes.NewReader(raw), int64(len(raw)), "application/json"); err != nil {
		return nil, err
	}
	model := snapshotModel{ID: uuid.Must(uuid.NewRandom()), SourceType: sourceType, SHA256: sum[:], PairlistRef: ref, PairCount: len(normalized)}
	if err := s.db.WithContext(ctx).Create(&model).Error; err != nil {
		return nil, err
	}
	return mapSnapshot(model), nil
}

func mapSnapshot(model snapshotModel) *Snapshot {
	return &Snapshot{
		ID:         model.ID,
		SourceType: model.SourceType,
		SHA256:     model.SHA256,
		Ref:        model.PairlistRef,
		PairCount:  model.PairCount,
		CreatedAt:  model.CreatedAt,
	}
}

func normalizePairs(pairs []string) []string {
	seen := make(map[string]struct{})
	items := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		if _, ok := seen[pair]; ok {
			continue
		}
		seen[pair] = struct{}{}
		items = append(items, pair)
	}
	sort.Strings(items)
	return items
}

func marshalPairlist(pairs []string) []byte {
	raw, _ := json.Marshal(pairs)
	return raw
}
