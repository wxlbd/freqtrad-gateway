package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestAppNameConstant(t *testing.T) {
	if appName != "hub-data-worker" {
		t.Fatalf("appName = %q, want %q", appName, "hub-data-worker")
	}
}

func TestGracefulShutdown_ReleasesLease(t *testing.T) {
	ctx := context.Background()
	dsn, cleanup := startDataWorkerPostgres(t, ctx)
	defer cleanup()
	db := openWorkerDB(t, dsn)
	seedDataWorkerSchema(t, db)
	taskID := seedInFlightDataSyncTask(t, db)
	freqtradeDir := createFakeFreqtrade(t)

	cmd := exec.Command(os.Args[0], "-test.run=TestDataWorkerProcessHelper")
	cmd.Env = append(os.Environ(),
		"GO_WANT_DATA_WORKER_PROCESS=1",
		"HUB_DB_URL="+dsn,
		"PATH="+freqtradeDir+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
	var stderr strings.Builder
	cmd.Stdout = os.Stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	waitForTaskClaimed(t, db, taskID)

	started := time.Now()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("Signal(SIGTERM) error = %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait() error = %v stderr=%s", err, stderr.String())
	}
	if time.Since(started) > 10*time.Second {
		t.Fatalf("shutdown took %s, want <= 10s", time.Since(started))
	}

	var status string
	var leaseID *uuid.UUID
	if err := db.Raw(`SELECT status, lease_id FROM worker_tasks WHERE id = ?`, taskID).Row().Scan(&status, &leaseID); err != nil {
		t.Fatalf("select task error = %v", err)
	}
	if status != "queued" || leaseID != nil {
		t.Fatalf("status=%q leaseID=%v, want queued nil", status, leaseID)
	}
}

func TestDataWorkerProcessHelper(t *testing.T) {
	if os.Getenv("GO_WANT_DATA_WORKER_PROCESS") != "1" {
		return
	}
	main()
	os.Exit(0)
}

func startDataWorkerPostgres(t *testing.T, ctx context.Context) (string, func()) {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "postgres:16-alpine",
			ExposedPorts: []string{"5432/tcp"},
			Env:          map[string]string{"POSTGRES_DB": "hub", "POSTGRES_USER": "hub", "POSTGRES_PASSWORD": "hubpass"},
			WaitingFor:   wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start postgres error = %v", err)
	}
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitDataWorkerPostgres(t, dsn)
	return dsn, func() { _ = container.Terminate(context.Background()) }
}

func openWorkerDB(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, err := postgres.Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func seedDataWorkerSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Exec(`
		CREATE TABLE pairlist_snapshots (id UUID PRIMARY KEY, source_type TEXT NOT NULL, sha256 BYTEA NOT NULL UNIQUE, pairlist_ref TEXT NOT NULL, pair_count INTEGER NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE data_snapshots (id UUID PRIMARY KEY, exchange TEXT NOT NULL, trading_mode TEXT NOT NULL, candle_types JSONB NOT NULL, timeframes JSONB NOT NULL, pairlist_snapshot_id UUID NOT NULL REFERENCES pairlist_snapshots(id), timerange TEXT NOT NULL, datadir_ref TEXT NOT NULL, startup_buffer_candles INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'pending', created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE worker_tasks (id UUID PRIMARY KEY, task_type TEXT NOT NULL, payload JSONB NOT NULL, status TEXT NOT NULL DEFAULT 'queued', lease_id UUID, lease_owner TEXT, lease_expires_at TIMESTAMPTZ, attempt INTEGER NOT NULL DEFAULT 0, output_prefix TEXT, last_error_code TEXT, last_error_message TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`).Error; err != nil {
		t.Fatalf("create schema error = %v", err)
	}
}

func seedInFlightDataSyncTask(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	pairlistID := uuid.Must(uuid.NewRandom())
	snapshotID := uuid.Must(uuid.NewRandom())
	taskID := uuid.Must(uuid.NewRandom())
	if err := db.Exec(`INSERT INTO pairlist_snapshots (id, source_type, sha256, pairlist_ref, pair_count) VALUES (?, 'static', ?, 'pairlists/demo.json', 1)`, pairlistID, []byte("abc")).Error; err != nil {
		t.Fatalf("insert pairlist error = %v", err)
	}
	if err := db.Exec(`INSERT INTO data_snapshots (id, exchange, trading_mode, candle_types, timeframes, pairlist_snapshot_id, timerange, datadir_ref, startup_buffer_candles, status) VALUES (?, 'binance', 'spot', '["spot"]', '["5m"]', ?, '20240101-20240401', 'binance/spot', 240, 'pending')`, snapshotID, pairlistID).Error; err != nil {
		t.Fatalf("insert data snapshot error = %v", err)
	}
	payload := fmt.Sprintf(`{"data_snapshot_id":"%s","exchange":"binance","trading_mode":"spot","timeframes":["5m"],"pairs":["BTC/USDT"],"timerange":"20240101-20240401","data_dir":"binance/spot"}`, snapshotID)
	if err := db.Exec(`INSERT INTO worker_tasks (id, task_type, payload, status) VALUES (?, 'data_sync', ?::jsonb, 'queued')`, taskID, payload).Error; err != nil {
		t.Fatalf("insert worker task error = %v", err)
	}
	return taskID
}

func waitForTaskClaimed(t *testing.T, db *gorm.DB, taskID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var lastStatus string
	var lastLeaseID *uuid.UUID
	for time.Now().Before(deadline) {
		var status string
		var leaseID *uuid.UUID
		if err := db.Raw(`SELECT status, lease_id FROM worker_tasks WHERE id = ?`, taskID).Row().Scan(&status, &leaseID); err == nil {
			lastStatus = status
			lastLeaseID = leaseID
			if leaseID != nil && (status == "claimed" || status == "preparing") {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("task was not claimed in time: status=%q leaseID=%v", lastStatus, lastLeaseID)
}

func createFakeFreqtrade(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "freqtrade")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return dir
}

func waitDataWorkerPostgres(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, _ := db.DB()
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
				_ = sqlDB.Close()
				return
			}
			_ = sqlDB.Close()
		}
		select {
		case <-ctx.Done():
			t.Fatal("postgres did not become ready")
		case <-time.After(200 * time.Millisecond):
		}
	}
}
