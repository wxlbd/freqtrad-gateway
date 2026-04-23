package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

const appName = "hub-backtest-worker"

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
	store, err := objectstore.New(objectstore.Config{
		Endpoint:  os.Getenv("HUB_S3_ENDPOINT"),
		AccessKey: os.Getenv("HUB_S3_ACCESS_KEY"),
		SecretKey: os.Getenv("HUB_S3_SECRET_KEY"),
		Bucket:    os.Getenv("HUB_S3_BUCKET"),
		UseSSL:    os.Getenv("HUB_S3_USE_SSL") == "true",
	})
	if err != nil {
		return err
	}
	worker := backtests.NewWorker(backtests.NewRepository(db), &dataSnapshotStatusReader{db: db}, &storeReader{store: store}, execFreqtrade)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := worker.RunOnce(ctx); err != nil && ctx.Err() == nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

type dataSnapshotStatusReader struct{ db *gorm.DB }

func (r *dataSnapshotStatusReader) Status(ctx context.Context, id uuid.UUID) (string, error) {
	var status string
	if err := r.db.WithContext(ctx).Raw(`SELECT status FROM data_snapshots WHERE id = ?`, id).Row().Scan(&status); err != nil {
		return "", err
	}
	return status, nil
}

type storeReader struct{ store objectstore.Client }

func (r *storeReader) GetBytes(key string) ([]byte, error) {
	reader, err := r.store.Get(context.Background(), key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func execFreqtrade(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
