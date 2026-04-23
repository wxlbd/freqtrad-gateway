package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/objectstore"
)

const offloadThreshold = 8 * 1024

type Event struct {
	ActorID        string
	TargetID       string
	Action         string
	TargetType     string
	IdempotencyKey string
	RequestJSON    []byte
	ResultJSON     []byte
	BeforeJSON     []byte
	AfterJSON      []byte
}

type Service struct {
	db    *gorm.DB
	store objectstore.Client
	clock platformclock.Clock
}

type auditLog struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ActorID        *uuid.UUID `gorm:"column:actor_id;type:uuid"`
	Action         string     `gorm:"column:action"`
	TargetType     string     `gorm:"column:target_type"`
	TargetID       string     `gorm:"column:target_id"`
	IdempotencyKey string     `gorm:"column:idempotency_key"`
	RequestHash    []byte     `gorm:"column:request_hash"`
	ResultHash     []byte     `gorm:"column:result_hash"`
	PrevHash       []byte     `gorm:"column:prev_hash"`
	EntryHash      []byte     `gorm:"column:entry_hash"`
	BeforeRef      string     `gorm:"column:before_ref"`
	AfterRef       string     `gorm:"column:after_ref"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
}

func (auditLog) TableName() string {
	return "audit_logs"
}

func NewService(db *gorm.DB, store objectstore.Client, clk platformclock.Clock) *Service {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	return &Service{db: db, store: store, clock: clk}
}

func (s *Service) Append(ctx context.Context, ev Event) ([]byte, error) {
	auditID := uuid.Must(uuid.NewRandom())
	now := s.clock.Now()

	beforeRef, err := s.offloadJSON(ctx, auditID, now, ev.BeforeJSON, "before")
	if err != nil {
		return nil, err
	}
	afterRef, err := s.offloadJSON(ctx, auditID, now, ev.AfterJSON, "after")
	if err != nil {
		return nil, err
	}

	requestHash := hashBytes(ev.RequestJSON)
	resultHash := hashBytes(ev.ResultJSON)
	actorID, err := parseActorID(ev.ActorID)
	if err != nil {
		return nil, err
	}

	var entryHash []byte
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		prevHash, err := latestEntryHash(ctx, tx)
		if err != nil {
			return err
		}

		entryHash = computeEntryHash(prevHash, requestHash, resultHash, ev.Action, ev.TargetID)
		return tx.Create(&auditLog{
			ID:             auditID,
			ActorID:        actorID,
			Action:         ev.Action,
			TargetType:     ev.TargetType,
			TargetID:       ev.TargetID,
			IdempotencyKey: ev.IdempotencyKey,
			RequestHash:    requestHash,
			ResultHash:     resultHash,
			PrevHash:       prevHash,
			EntryHash:      entryHash,
			BeforeRef:      beforeRef,
			AfterRef:       afterRef,
		}).Error
	})
	if err != nil {
		return nil, err
	}

	return entryHash, nil
}

func (s *Service) Verify(ctx context.Context) (int, error) {
	var rows []auditLog
	if err := s.db.WithContext(ctx).Order("created_at ASC").Find(&rows).Error; err != nil {
		return 0, err
	}

	prevHash := zeroHash()
	for idx, row := range rows {
		expected := computeEntryHash(prevHash, row.RequestHash, row.ResultHash, row.Action, row.TargetID)
		if !bytes.Equal(expected, row.EntryHash) {
			return idx + 1, nil
		}
		prevHash = row.EntryHash
	}

	return 0, nil
}

func latestEntryHash(ctx context.Context, tx *gorm.DB) ([]byte, error) {
	var row auditLog
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Order("created_at DESC").Take(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return zeroHash(), nil
		}
		return nil, err
	}
	return row.EntryHash, nil
}

func (s *Service) offloadJSON(ctx context.Context, auditID uuid.UUID, ts time.Time, payload []byte, suffix string) (string, error) {
	if len(payload) <= offloadThreshold || s.store == nil {
		return "", nil
	}

	key := fmt.Sprintf("audit/%04d/%02d/%s.%s.json", ts.Year(), int(ts.Month()), auditID.String(), suffix)
	if err := s.store.Put(ctx, key, bytes.NewReader(payload), int64(len(payload)), "application/json"); err != nil {
		return "", err
	}
	return key, nil
}

func parseActorID(value string) (*uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func hashBytes(payload []byte) []byte {
	sum := sha256.Sum256(payload)
	return sum[:]
}

func zeroHash() []byte {
	return make([]byte, sha256.Size)
}

func computeEntryHash(prevHash, requestHash, resultHash []byte, action, targetID string) []byte {
	hash := sha256.New()
	_, _ = hash.Write(prevHash)
	_, _ = hash.Write(requestHash)
	_, _ = hash.Write(resultHash)
	_, _ = hash.Write([]byte(action))
	_, _ = hash.Write([]byte(targetID))
	return hash.Sum(nil)
}
