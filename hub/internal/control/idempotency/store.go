package idempotency

import (
	"context"
	"time"

	"github.com/google/uuid"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"gorm.io/gorm"
)

const defaultTTL = 24 * time.Hour

type Option func(*Store)

type Record struct {
	Scope          string     `gorm:"column:scope;primaryKey"`
	IdempotencyKey string     `gorm:"column:idem_key;primaryKey"`
	RequestHash    []byte     `gorm:"column:request_hash"`
	ResponseStatus int        `gorm:"column:response_status"`
	ResponseBody   []byte     `gorm:"column:response_body"`
	ResourceID     *uuid.UUID `gorm:"column:resource_id"`
	ExpiresAt      time.Time  `gorm:"column:expires_at"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
}

func (Record) TableName() string {
	return "idempotency_keys"
}

type Store struct {
	db    *gorm.DB
	clock platformclock.Clock
	ttl   time.Duration
}

func WithTTL(ttl time.Duration) Option {
	return func(store *Store) {
		store.ttl = ttl
	}
}

func NewStore(db *gorm.DB, clk platformclock.Clock, opts ...Option) *Store {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	store := &Store{db: db, clock: clk, ttl: defaultTTL}
	for _, opt := range opts {
		opt(store)
	}
	return store
}

func (s *Store) Get(ctx context.Context, scope, key string) (*Record, error) {
	var record Record
	if err := s.db.WithContext(ctx).Where("scope = ? AND idem_key = ?", scope, key).Take(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	if !record.ExpiresAt.After(s.clock.Now()) {
		return nil, nil
	}
	return &record, nil
}

func (s *Store) Save(ctx context.Context, record Record) error {
	if record.ExpiresAt.IsZero() {
		record.ExpiresAt = s.clock.Now().Add(s.ttl)
	}
	return s.db.WithContext(ctx).Create(&record).Error
}

func (s *Store) GC(ctx context.Context) error {
	return s.db.WithContext(ctx).Where("expires_at <= ?", s.clock.Now()).Delete(&Record{}).Error
}
