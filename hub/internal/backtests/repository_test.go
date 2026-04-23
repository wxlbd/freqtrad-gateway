//go:build integration

package backtests

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestTaskRepository_Claim_ExclusiveBetweenWorkers(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}

	first, err := repo.Claim(context.Background(), "backtest", "worker-a", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim(worker-a) error = %v", err)
	}
	second, err := repo.Claim(context.Background(), "backtest", "worker-b", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim(worker-b) error = %v", err)
	}
	if first == nil || second != nil {
		t.Fatalf("first=%v second=%v, want first non-nil second nil", first, second)
	}
	_ = db
}

func TestTaskRepository_Claim_RespectsTaskType(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "data_sync", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	if _, err := repo.Enqueue(context.Background(), "data_sync", []byte(`{"a":2}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "worker-a", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if task != nil {
		t.Fatalf("task = %+v, want nil", task)
	}
}

func TestTaskRepository_Transition_WrongLeaseRejected(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "worker-a", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	err = repo.Transition(context.Background(), task.ID, uuid.Must(uuid.NewRandom()), "claimed", "preparing")
	if err != ErrLeaseMismatch {
		t.Fatalf("Transition() error = %v, want %v", err, ErrLeaseMismatch)
	}
}

func TestTaskRepository_RequeueExpired_MovesBackToQueued(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "worker-a", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if err := db.Exec(`UPDATE worker_tasks SET lease_expires_at = now() - interval '1 minute' WHERE id = ?`, task.ID).Error; err != nil {
		t.Fatalf("expire task error = %v", err)
	}
	count, err := repo.RequeueExpiredLeases(context.Background())
	if err != nil {
		t.Fatalf("RequeueExpiredLeases() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	var status string
	var leaseID *uuid.UUID
	if err := db.Raw(`SELECT status, lease_id FROM worker_tasks WHERE id = ?`, task.ID).Row().Scan(&status, &leaseID); err != nil {
		t.Fatalf("select task error = %v", err)
	}
	if status != "queued" || leaseID != nil {
		t.Fatalf("status=%q leaseID=%v, want queued nil", status, leaseID)
	}
}

func TestTaskRepository_Transition_IllegalPathRejected(t *testing.T) {
	t.Parallel()

	repo, _ := newTaskRepo(t)
	if _, err := repo.Enqueue(context.Background(), "backtest", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	task, err := repo.Claim(context.Background(), "backtest", "worker-a", 30*time.Second)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	err = repo.Transition(context.Background(), task.ID, *task.LeaseID, "queued", "running")
	if err != ErrIllegalTransition {
		t.Fatalf("Transition() error = %v, want %v", err, ErrIllegalTransition)
	}
}

func TestRepository_CreateTask_IncludesDatadirRefFromSnapshot(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	launchManifestID := uuid.Must(uuid.NewRandom())
	dataSnapshotID := uuid.Must(uuid.NewRandom())
	if err := db.Exec(`INSERT INTO launch_manifests (id, config_ref) VALUES (?, ?)`, launchManifestID, "configs/demo.json").Error; err != nil {
		t.Fatalf("insert launch_manifest error = %v", err)
	}
	if err := db.Exec(`INSERT INTO data_snapshots (id, datadir_ref, status) VALUES (?, ?, ?)`, dataSnapshotID, "binance/spot", "ready").Error; err != nil {
		t.Fatalf("insert data_snapshot error = %v", err)
	}

	task, err := repo.CreateTask("idem-1", launchManifestID, dataSnapshotID, "strategies/demo.py")
	if err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	var payload BacktestPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload.DatadirRef != "binance/spot" {
		t.Fatalf("payload.DatadirRef = %q, want %q", payload.DatadirRef, "binance/spot")
	}
}

func newTaskRepo(t *testing.T) (*Repository, *gorm.DB) {
	t.Helper()
	ctx := context.Background()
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
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitTaskPostgres(t, dsn)
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`
		CREATE TABLE worker_tasks (
			id UUID PRIMARY KEY,
			task_type TEXT NOT NULL CHECK (task_type IN ('data_sync','backtest','validation')),
			payload JSONB NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','claimed','preparing','running','exporting','analyzing','uploading','completed','failed','canceled')),
			lease_id UUID,
			lease_owner TEXT,
			lease_expires_at TIMESTAMPTZ,
			attempt INTEGER NOT NULL DEFAULT 0,
			output_prefix TEXT,
			last_error_code TEXT,
			last_error_message TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_worker_tasks_status_type ON worker_tasks(status, task_type);
		CREATE INDEX idx_worker_tasks_lease_expires ON worker_tasks(lease_expires_at) WHERE lease_id IS NOT NULL;
		CREATE TABLE launch_manifests (
			id UUID PRIMARY KEY,
			config_ref TEXT NOT NULL
		);
		CREATE TABLE data_snapshots (
			id UUID PRIMARY KEY,
			datadir_ref TEXT NOT NULL,
			status TEXT NOT NULL
		);
	`).Error; err != nil {
		t.Fatalf("create worker_tasks error = %v", err)
	}
	return NewRepository(db), db
}

func waitTaskPostgres(t *testing.T, dsn string) {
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
