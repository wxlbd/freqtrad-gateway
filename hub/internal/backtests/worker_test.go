//go:build integration

package backtests

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBacktestWorker_RunOnce_RejectsIfDataNotReady(t *testing.T) {
	t.Parallel()

	dataSnapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestTaskRepo{claimTask: newBacktestTask(t, BacktestPayload{DataSnapshotID: dataSnapshotID, StrategyRef: "strategies/demo.tar.gz", ConfigRef: "configs/demo.json", ReproducibilityMode: "exploratory"})}
	worker := NewWorker(repo, &fakeSnapshotReader{statuses: map[uuid.UUID]string{dataSnapshotID: "preparing"}}, &fakeObjectStore{}, func(context.Context, string, ...string) error { return nil })

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if repo.failedErrorCode != "DATA_SNAPSHOT_NOT_READY" {
		t.Fatalf("failedErrorCode = %q, want DATA_SNAPSHOT_NOT_READY", repo.failedErrorCode)
	}
}

func TestBacktestWorker_RunOnce_PublishableRequiresCacheNone(t *testing.T) {
	t.Parallel()

	dataSnapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestTaskRepo{claimTask: newBacktestTask(t, BacktestPayload{DataSnapshotID: dataSnapshotID, StrategyRef: "strategies/demo.tar.gz", ConfigRef: "configs/demo.json", DatadirRef: "binance/spot", ReproducibilityMode: "publishable", ExtraCLIArgs: []string{"--enable-protections"}})}
	store := &fakeObjectStore{files: map[string][]byte{"strategies/demo.tar.gz": []byte("bundle"), "configs/demo.json": []byte(`{"timeframe":"5m"}`)}}
	var captured []string
	strategyRoot := t.TempDir()
	prev := strategyTaskDir
	strategyTaskDir = func(taskID uuid.UUID) string { return filepath.Join(strategyRoot, taskID.String()) }
	t.Cleanup(func() { strategyTaskDir = prev })
	worker := NewWorker(repo, &fakeSnapshotReader{statuses: map[uuid.UUID]string{dataSnapshotID: "ready"}}, store, func(_ context.Context, _ string, args ...string) error {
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
	if !containsSequence(captured, []string{"--cache", "none"}) {
		t.Fatalf("args = %v, want contains --cache none", captured)
	}
	if !containsSequence(captured, []string{"--userdir", "/freqtrade/user_data"}) {
		t.Fatalf("args = %v, want contains --userdir /freqtrade/user_data", captured)
	}
	if !containsSequence(captured, []string{"--datadir", "/freqtrade/user_data/data/binance/spot"}) {
		t.Fatalf("args = %v, want contains resolved --datadir", captured)
	}
	strategyDir := filepath.Join(strategyRoot, repo.claimTask.ID.String())
	if _, err := os.Stat(strategyDir); !os.IsNotExist(err) {
		t.Fatalf("strategyDir cleanup error = %v, want not exist", err)
	}
}

func TestBacktestWorker_RunOnce_EventsFireWithMonotonicSeq(t *testing.T) {
	t.Parallel()

	dataSnapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestTaskRepo{claimTask: newBacktestTask(t, BacktestPayload{DataSnapshotID: dataSnapshotID, StrategyRef: "strategies/demo.tar.gz", ConfigRef: "configs/demo.json", DatadirRef: "binance/spot", ReproducibilityMode: "publishable"})}
	store := &fakeObjectStore{files: map[string][]byte{"strategies/demo.tar.gz": []byte("bundle"), "configs/demo.json": []byte(`{"timeframe":"5m"}`)}}
	strategyRoot := t.TempDir()
	prev := strategyTaskDir
	strategyTaskDir = func(taskID uuid.UUID) string { return filepath.Join(strategyRoot, taskID.String()) }
	t.Cleanup(func() { strategyTaskDir = prev })
	worker := NewWorker(repo, &fakeSnapshotReader{statuses: map[uuid.UUID]string{dataSnapshotID: "ready"}}, store, func(context.Context, string, ...string) error { return nil })

	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if len(repo.events) != 5 {
		t.Fatalf("len(events) = %d, want 5", len(repo.events))
	}
	for i, seq := range repo.events {
		if seq != int64(i+1) {
			t.Fatalf("events[%d] = %d, want %d", i, seq, i+1)
		}
	}
}

func TestBacktestWorker_RunOnce_InvalidDatadirRefFailsTask(t *testing.T) {
	t.Parallel()

	dataSnapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestTaskRepo{claimTask: newBacktestTask(t, BacktestPayload{DataSnapshotID: dataSnapshotID, StrategyRef: "strategies/demo.tar.gz", ConfigRef: "configs/demo.json", DatadirRef: "../escape", ReproducibilityMode: "publishable"})}
	worker := NewWorker(repo, &fakeSnapshotReader{statuses: map[uuid.UUID]string{dataSnapshotID: "ready"}}, &fakeObjectStore{}, func(context.Context, string, ...string) error { return nil })

	claimed, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !claimed {
		t.Fatal("claimed = false, want true")
	}
	if repo.failedErrorCode != "BACKTEST_INVALID_DATADIR" {
		t.Fatalf("failedErrorCode = %q, want BACKTEST_INVALID_DATADIR", repo.failedErrorCode)
	}
}

func TestBacktestWorker_RunOnce_DoesNotCallTradeBotBacktest(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(filepath.Join("worker.go"))
	if err != nil {
		t.Fatalf("ReadFile(worker.go) error = %v", err)
	}
	for _, forbidden := range []string{"/api/v1/backtest", "/api/v1/forceexit", "/api/v1/forceenter"} {
		if strings.Contains(string(content), forbidden) {
			t.Fatalf("worker.go references forbidden endpoint %q", forbidden)
		}
	}
}

type fakeBacktestTaskRepo struct {
	claimTask       *Task
	events          []int64
	failedErrorCode string
	completedTaskID *uuid.UUID
}

func (f *fakeBacktestTaskRepo) Claim(context.Context, string, string, time.Duration) (*Task, error) {
	return f.claimTask, nil
}
func (f *fakeBacktestTaskRepo) Transition(context.Context, uuid.UUID, uuid.UUID, string, string) error {
	return nil
}
func (f *fakeBacktestTaskRepo) CompleteTask(_ context.Context, id uuid.UUID, _ uuid.UUID, _ string) error {
	f.completedTaskID = &id
	return nil
}
func (f *fakeBacktestTaskRepo) FailTask(_ context.Context, _ uuid.UUID, _ uuid.UUID, code, _ string) error {
	f.failedErrorCode = code
	return nil
}
func (f *fakeBacktestTaskRepo) ReleaseTask(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (f *fakeBacktestTaskRepo) AddEvent(_ context.Context, _ uuid.UUID, _ uuid.UUID, eventSeq int64, _ string, _ *int, _ string, _ []byte) error {
	f.events = append(f.events, eventSeq)
	return nil
}

type fakeSnapshotReader struct{ statuses map[uuid.UUID]string }

func (f *fakeSnapshotReader) Status(_ context.Context, id uuid.UUID) (string, error) {
	return f.statuses[id], nil
}

type fakeObjectStore struct{ files map[string][]byte }

func (f *fakeObjectStore) GetBytes(key string) ([]byte, error) { return f.files[key], nil }

func newBacktestTask(t *testing.T, payload BacktestPayload) *Task {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	leaseID := uuid.Must(uuid.NewRandom())
	return &Task{ID: uuid.Must(uuid.NewRandom()), Type: "backtest", Payload: raw, Status: "claimed", LeaseID: &leaseID}
}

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
