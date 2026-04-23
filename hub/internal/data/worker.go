package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/platform/freqtradepaths"
)

type DataSyncPayload struct {
	DataSnapshotID uuid.UUID `json:"data_snapshot_id"`
	Exchange       string    `json:"exchange"`
	TradingMode    string    `json:"trading_mode"`
	Timeframes     []string  `json:"timeframes"`
	Pairs          []string  `json:"pairs"`
	Timerange      string    `json:"timerange"`
	DatadirRef     string    `json:"data_dir"`
}

type taskClaimer interface {
	Claim(ctx context.Context, typ, owner string, leaseTTL time.Duration) (*backtests.Task, error)
	Transition(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, from, to string) error
	CompleteTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, artifactPrefix string) error
	FailTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, errorCode, errorMessage string) error
	ReleaseTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID) error
}

type snapshotStatusUpdater interface {
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
}

type ExecFunc func(ctx context.Context, name string, args ...string) error

type Worker struct {
	repo    taskClaimer
	store   snapshotStatusUpdater
	execFn  ExecFunc
	mu      sync.Mutex
	current *backtests.Task
}

func NewWorker(repo taskClaimer, store snapshotStatusUpdater, execFn ExecFunc) *Worker {
	return &Worker{repo: repo, store: store, execFn: execFn}
}

func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	task, err := w.repo.Claim(ctx, "data_sync", "data-worker", 30*time.Second)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	w.setCurrent(task)
	defer w.clearCurrent(task.ID)
	var payload DataSyncPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		return true, err
	}
	datadir, err := freqtradepaths.ResolveDataDirRef(payload.DatadirRef)
	if err != nil {
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "DATA_SYNC_INVALID_DATADIR", err.Error())
		return true, nil
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "claimed", "preparing"); err != nil {
		return true, err
	}
	args := []string{"download-data", "--exchange", payload.Exchange, "--trading-mode", payload.TradingMode, "--timerange", payload.Timerange, "--datadir", datadir}
	for _, timeframe := range payload.Timeframes {
		args = append(args, "--timeframes", timeframe)
	}
	if err := w.execFn(ctx, "freqtrade", args...); err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			_ = w.repo.ReleaseTask(context.Background(), task.ID, *task.LeaseID)
			return true, nil
		}
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "DATA_SYNC_FAILED", err.Error())
		return true, nil
	}
	if err := w.store.UpdateStatus(ctx, payload.DataSnapshotID, "ready"); err != nil {
		return true, err
	}
	if err := w.repo.CompleteTask(ctx, task.ID, *task.LeaseID, fmt.Sprintf("data/%s/", task.ID)); err != nil {
		return true, err
	}
	return true, nil
}

func (w *Worker) ReleaseInFlight(ctx context.Context) error {
	w.mu.Lock()
	current := w.current
	w.mu.Unlock()
	if current == nil || current.LeaseID == nil {
		return nil
	}
	return w.repo.ReleaseTask(ctx, current.ID, *current.LeaseID)
}

func (w *Worker) setCurrent(task *backtests.Task) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.current = task
}

func (w *Worker) clearCurrent(id uuid.UUID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.current != nil && w.current.ID == id {
		w.current = nil
	}
}
