//go:build integration

package data

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestDataSnapshot_Create_RequiresPairlistSnapshot(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	service := NewService(db, store, nil)
	_, err := service.CreateSnapshot(context.Background(), CreateSnapshotInput{Exchange: "binance", TradingMode: "spot", CandleTypes: []string{"spot"}, Timeframes: []string{"5m"}, Timerange: "20240101-20240401", DatadirRef: "data/demo", PairlistSnapshotID: uuid.Nil, StrategyStartupCandles: 200})
	if err == nil {
		t.Fatal("CreateSnapshot() error = nil, want error")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Code != "VALIDATION_ERROR" || apiErr.Details["field"] != "pairlist_snapshot_id" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
}

func TestDataSnapshot_Create_DefaultStatusPending(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	service := NewService(db, store, nil)
	pairlistID := seedPairlistSnapshot(t, db)
	snapshot, err := service.CreateSnapshot(context.Background(), CreateSnapshotInput{Exchange: "binance", TradingMode: "spot", CandleTypes: []string{"spot"}, Timeframes: []string{"5m"}, Timerange: "20240101-20240401", DatadirRef: "data/demo", PairlistSnapshotID: pairlistID, StrategyStartupCandles: 200})
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}
	if snapshot.Status != "pending" {
		t.Fatalf("status = %q, want pending", snapshot.Status)
	}
}

func TestDataSnapshot_UpdateStatus_IllegalTransitionRejected(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	service := NewService(db, store, nil)
	pairlistID := seedPairlistSnapshot(t, db)
	snapshot, err := service.CreateSnapshot(context.Background(), CreateSnapshotInput{Exchange: "binance", TradingMode: "spot", CandleTypes: []string{"spot"}, Timeframes: []string{"5m"}, Timerange: "20240101-20240401", DatadirRef: "data/demo", PairlistSnapshotID: pairlistID, StrategyStartupCandles: 200})
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}
	if err := service.UpdateSnapshotStatus(context.Background(), snapshot.ID, "preparing"); err != nil {
		t.Fatalf("UpdateSnapshotStatus(preparing) error = %v", err)
	}
	if err := service.UpdateSnapshotStatus(context.Background(), snapshot.ID, "ready"); err != nil {
		t.Fatalf("UpdateSnapshotStatus(ready) error = %v", err)
	}
	err = service.UpdateSnapshotStatus(context.Background(), snapshot.ID, "preparing")
	if err != ErrIllegalTransition {
		t.Fatalf("UpdateSnapshotStatus(illegal) error = %v, want %v", err, ErrIllegalTransition)
	}
}

func seedPairlistSnapshot(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewRandom())
	if err := db.Exec(`INSERT INTO pairlist_snapshots (id, source_type, sha256, pairlist_ref, pair_count) VALUES (?, 'static', ?, 'pairlists/demo.json', 2)`, id, []byte("abc")).Error; err != nil {
		t.Fatalf("insert pairlist snapshot error = %v", err)
	}
	return id
}

func ensureDataSnapshotsTable(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Exec(`
		CREATE TABLE data_snapshots (
			id UUID PRIMARY KEY,
			exchange TEXT NOT NULL,
			trading_mode TEXT NOT NULL CHECK (trading_mode IN ('spot','futures')),
			candle_types JSONB NOT NULL,
			timeframes JSONB NOT NULL,
			pairlist_snapshot_id UUID NOT NULL REFERENCES pairlist_snapshots(id),
			timerange TEXT NOT NULL,
			datadir_ref TEXT NOT NULL,
			startup_buffer_candles INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','preparing','ready','failed')),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_data_snapshots_status ON data_snapshots(status);
	`).Error; err != nil {
		t.Fatalf("create data_snapshots table error = %v", err)
	}
}
