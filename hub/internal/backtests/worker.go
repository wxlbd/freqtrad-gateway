package backtests

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/freqtradepaths"
)

type BacktestPayload struct {
	IdempotencyKey      string    `json:"idempotency_key,omitempty"`
	LaunchManifestID    uuid.UUID `json:"launch_manifest_id"`
	StrategyRef         string    `json:"strategy_ref"`
	ConfigRef           string    `json:"config_ref"`
	DataSnapshotID      uuid.UUID `json:"data_snapshot_id"`
	DatadirRef          string    `json:"datadir_ref,omitempty"`
	ReproducibilityMode string    `json:"reproducibility_mode"`
	ExtraCLIArgs        []string  `json:"extra_cli_args"`
}

var (
	resolveDataDirRef = freqtradepaths.ResolveDataDirRef
	strategyTaskDir   = freqtradepaths.StrategyTaskDir
)

type taskRepo interface {
	Claim(ctx context.Context, typ, owner string, leaseTTL time.Duration) (*Task, error)
	Transition(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, from, to string) error
	CompleteTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, artifactPrefix string) error
	FailTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, errorCode, errorMessage string) error
	ReleaseTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID) error
	AddEvent(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, eventSeq int64, phase string, progressPct *int, message string, metrics []byte) error
}

type dataSnapshotStatusReader interface {
	Status(ctx context.Context, id uuid.UUID) (string, error)
}

type artifactReader interface {
	GetBytes(key string) ([]byte, error)
}

type BacktestWorker struct {
	repo   taskRepo
	data   dataSnapshotStatusReader
	store  artifactReader
	execFn func(ctx context.Context, name string, args ...string) error
}

func NewWorker(repo taskRepo, data dataSnapshotStatusReader, store artifactReader, execFn func(ctx context.Context, name string, args ...string) error) *BacktestWorker {
	return &BacktestWorker{repo: repo, data: data, store: store, execFn: execFn}
}

func (w *BacktestWorker) RunOnce(ctx context.Context) (bool, error) {
	task, err := w.repo.Claim(ctx, "backtest", "backtest-worker", 30*time.Second)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, nil
	}
	var payload BacktestPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		return true, err
	}
	status, err := w.data.Status(ctx, payload.DataSnapshotID)
	if err != nil {
		return true, err
	}
	if status != "ready" {
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "DATA_SNAPSHOT_NOT_READY", "data snapshot not ready")
		return true, nil
	}
	datadir, err := resolveDataDirRef(payload.DatadirRef)
	if err != nil {
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "BACKTEST_INVALID_DATADIR", err.Error())
		return true, nil
	}
	tmpDir, err := os.MkdirTemp("", "hub-backtest-")
	if err != nil {
		return true, err
	}
	defer os.RemoveAll(tmpDir)
	strategyDir := strategyTaskDir(task.ID)
	if err := os.MkdirAll(strategyDir, 0o700); err != nil {
		return true, err
	}
	defer os.RemoveAll(strategyDir)
	if err := w.materialize(strategyDir, tmpDir, payload); err != nil {
		return true, err
	}
	seq := int64(0)
	nextEvent := func(phase string, progress int, message string) error {
		seq++
		return w.repo.AddEvent(ctx, task.ID, *task.LeaseID, seq, phase, &progress, message, []byte(`{}`))
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "claimed", "preparing"); err != nil {
		return true, err
	}
	if err := nextEvent("preparing", 5, "preparing backtest assets"); err != nil {
		return true, err
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "preparing", "running"); err != nil {
		return true, err
	}
	if err := nextEvent("running", 60, "running backtest"); err != nil {
		return true, err
	}
	args := []string{"backtesting", "--userdir", freqtradepaths.UserDir, "--datadir", datadir, "--strategy", filepath.Base(payload.StrategyRef), "--strategy-path", strategyDir, "--config", filepath.Join(tmpDir, filepath.Base(payload.ConfigRef)), "--export", "signals", "--backtest-directory", tmpDir}
	args = append(args, payload.ExtraCLIArgs...)
	if payload.ReproducibilityMode == "publishable" && !hasCacheNone(args) {
		args = append(args, "--cache", "none")
	}
	if err := w.execFn(ctx, "freqtrade", args...); err != nil {
		_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "BACKTEST_FAILED", err.Error())
		return true, nil
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "running", "exporting"); err != nil {
		return true, err
	}
	if err := nextEvent("exporting", 80, "exporting results"); err != nil {
		return true, err
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "exporting", "analyzing"); err != nil {
		return true, err
	}
	if err := nextEvent("analyzing", 90, "analyzing results"); err != nil {
		return true, err
	}
	if err := w.repo.Transition(ctx, task.ID, *task.LeaseID, "analyzing", "uploading"); err != nil {
		return true, err
	}
	if err := nextEvent("uploading", 95, "uploading results"); err != nil {
		return true, err
	}
	if err := w.repo.CompleteTask(ctx, task.ID, *task.LeaseID, fmt.Sprintf("backtests/%s/", task.ID)); err != nil {
		return true, err
	}
	return true, nil
}

func (w *BacktestWorker) materialize(strategyDir, tmpDir string, payload BacktestPayload) error {
	strategy, err := w.store.GetBytes(payload.StrategyRef)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(strategyDir, filepath.Base(payload.StrategyRef)), strategy, 0o600); err != nil {
		return err
	}
	config, err := w.store.GetBytes(payload.ConfigRef)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, filepath.Base(payload.ConfigRef)), config, 0o600); err != nil {
		return err
	}
	return nil
}

func hasCacheNone(args []string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--cache" && args[i+1] == "none" {
			return true
		}
	}
	return false
}
