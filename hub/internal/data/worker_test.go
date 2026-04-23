//go:build integration

package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/backtests"
)

func TestDataWorker_RunOnce_MarksSnapshotReadyOnSuccess(t *testing.T) {
	t.Parallel()

	snapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeTaskRepo{claimTask: &backtests.Task{ID: uuid.Must(uuid.NewRandom()), Type: "data_sync", Payload: mustJSON(t, DataSyncPayload{DataSnapshotID: snapshotID, Exchange: "binance", TradingMode: "spot", Timeframes: []string{"5m"}, Pairs: []string{"BTC/USDT"}, Timerange: "20240101-20240401", DatadirRef: "binance/spot"}), Status: "claimed", LeaseID: ptrUUID(uuid.Must(uuid.NewRandom()))}}
	store := &fakeSnapshotStore{statusByID: map[uuid.UUID]string{snapshotID: "pending"}}
	var captured []string
	worker := NewWorker(repo, store, func(_ context.Context, _ string, args ...string) error {
		captured = append([]string{}, args...)
		return nil
	})

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if got := store.statusByID[snapshotID]; got != "ready" {
		t.Fatalf("snapshot status = %q, want ready", got)
	}
	if repo.completedTaskID == nil || *repo.completedTaskID != repo.claimTask.ID {
		t.Fatalf("completedTaskID = %v, want %s", repo.completedTaskID, repo.claimTask.ID)
	}
	if !containsSequence(captured, []string{"--datadir", "/freqtrade/user_data/data/binance/spot"}) {
		t.Fatalf("args = %v, want resolved --datadir", captured)
	}
}

func TestDataWorker_RunOnce_DataSyncFails_SnapshotStaysPendingOrFailed(t *testing.T) {
	t.Parallel()

	snapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeTaskRepo{claimTask: &backtests.Task{ID: uuid.Must(uuid.NewRandom()), Type: "data_sync", Payload: mustJSON(t, DataSyncPayload{DataSnapshotID: snapshotID, Exchange: "binance", TradingMode: "spot", Timeframes: []string{"5m"}, Pairs: []string{"BTC/USDT"}, Timerange: "20240101-20240401", DatadirRef: "binance/spot"}), Status: "claimed", LeaseID: ptrUUID(uuid.Must(uuid.NewRandom()))}}
	store := &fakeSnapshotStore{statusByID: map[uuid.UUID]string{snapshotID: "pending"}}
	worker := NewWorker(repo, store, func(context.Context, string, ...string) error { return errors.New("exit 1") })

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if repo.failedTaskID == nil || *repo.failedTaskID != repo.claimTask.ID {
		t.Fatalf("failedTaskID = %v, want %s", repo.failedTaskID, repo.claimTask.ID)
	}
	if repo.failedErrorCode != "DATA_SYNC_FAILED" {
		t.Fatalf("failedErrorCode = %q, want DATA_SYNC_FAILED", repo.failedErrorCode)
	}
	if got := store.statusByID[snapshotID]; got != "pending" && got != "failed" {
		t.Fatalf("snapshot status = %q, want pending or failed", got)
	}
}

func TestDataWorker_RunOnce_InvalidDatadirRefFailsTask(t *testing.T) {
	t.Parallel()

	snapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeTaskRepo{claimTask: &backtests.Task{ID: uuid.Must(uuid.NewRandom()), Type: "data_sync", Payload: mustJSON(t, DataSyncPayload{DataSnapshotID: snapshotID, Exchange: "binance", TradingMode: "spot", Timeframes: []string{"5m"}, Pairs: []string{"BTC/USDT"}, Timerange: "20240101-20240401", DatadirRef: "../escape"}), Status: "claimed", LeaseID: ptrUUID(uuid.Must(uuid.NewRandom()))}}
	store := &fakeSnapshotStore{statusByID: map[uuid.UUID]string{snapshotID: "pending"}}
	worker := NewWorker(repo, store, func(context.Context, string, ...string) error { return nil })

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if repo.failedErrorCode != "DATA_SYNC_INVALID_DATADIR" {
		t.Fatalf("failedErrorCode = %q, want DATA_SYNC_INVALID_DATADIR", repo.failedErrorCode)
	}
	if repo.failedErrorMessage == "" || !strings.Contains(repo.failedErrorMessage, "datadir") {
		t.Fatalf("failedErrorMessage = %q, want datadir validation message", repo.failedErrorMessage)
	}
}

func TestDataWorker_RunOnce_IgnoresBacktestTasks(t *testing.T) {
	t.Parallel()

	repo := &fakeTaskRepo{}
	worker := NewWorker(repo, &fakeSnapshotStore{statusByID: map[uuid.UUID]string{}}, func(context.Context, string, ...string) error { return nil })

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if claimed {
		t.Fatal("claimed = true, want false")
	}
}

type fakeTaskRepo struct {
	claimTask          *backtests.Task
	completedTaskID    *uuid.UUID
	failedTaskID       *uuid.UUID
	failedErrorCode    string
	failedErrorMessage string
	releasedTaskID     *uuid.UUID
}

func (f *fakeTaskRepo) Claim(context.Context, string, string, time.Duration) (*backtests.Task, error) {
	return f.claimTask, nil
}
func (f *fakeTaskRepo) Transition(context.Context, uuid.UUID, uuid.UUID, string, string) error {
	return nil
}
func (f *fakeTaskRepo) CompleteTask(_ context.Context, id uuid.UUID, _ uuid.UUID, _ string) error {
	f.completedTaskID = &id
	return nil
}
func (f *fakeTaskRepo) FailTask(_ context.Context, id uuid.UUID, _ uuid.UUID, code, message string) error {
	f.failedTaskID = &id
	f.failedErrorCode = code
	f.failedErrorMessage = message
	return nil
}
func (f *fakeTaskRepo) ReleaseTask(_ context.Context, id uuid.UUID, _ uuid.UUID) error {
	f.releasedTaskID = &id
	return nil
}

type fakeSnapshotStore struct {
	statusByID map[uuid.UUID]string
}

func (f *fakeSnapshotStore) UpdateStatus(_ context.Context, id uuid.UUID, status string) error {
	f.statusByID[id] = status
	return nil
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return raw
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }

func containsSequence(args []string, target []string) bool {
	for i := 0; i <= len(args)-len(target); i++ {
		matched := true
		for j := range target {
			if args[i+j] != target[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
