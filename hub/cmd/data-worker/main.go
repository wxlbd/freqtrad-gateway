package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/data"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

const appName = "hub-data-worker"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dsn := os.Getenv("HUB_DB_URL")
	if dsn == "" {
		return fmt.Errorf("HUB_DB_URL is required")
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	repo := backtests.NewRepository(db)
	service := data.NewService(db, nil, nil)
	worker := data.NewWorker(repo, service, execFreqtrade)

	loopCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			if _, err := worker.RunOnce(loopCtx); err != nil && loopCtx.Err() == nil {
				done <- err
				return
			}
			select {
			case <-loopCtx.Done():
				done <- nil
				return
			case <-ticker.C:
			}
		}
	}()

	select {
	case <-ctx.Done():
		cancel()
		_ = worker.ReleaseInFlight(context.Background())
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			return fmt.Errorf("data-worker shutdown timeout")
		}
	case err := <-done:
		return err
	}
}

func execFreqtrade(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
