//go:build integration

package deployments

import (
	"context"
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

func TestDeploymentRepository_Create_RequiresLaunchManifest(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	err := repo.Create(context.Background(), Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: uuid.Must(uuid.NewRandom()), Mode: "dry_run", CreatedBy: refs.userID})
	if err == nil {
		t.Fatal("Create() error = nil, want FK error")
	}
}

func TestDeploymentRepository_Create_EnforcesModeCheck(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	err := repo.Create(context.Background(), Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: refs.manifestID, Mode: "sandbox", CreatedBy: refs.userID})
	if err == nil {
		t.Fatal("Create() error = nil, want CHECK error")
	}
}

func TestDeploymentRepository_ListByBot_OrdersDescByCreatedAt(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	first := Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: refs.manifestID, Mode: "dry_run", CreatedBy: refs.userID}
	second := Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: refs.manifestID, Mode: "dry_run", CreatedBy: refs.userID}
	if err := repo.Create(context.Background(), first); err != nil { t.Fatalf("Create(first) error = %v", err) }
	time.Sleep(10 * time.Millisecond)
	if err := repo.Create(context.Background(), second); err != nil { t.Fatalf("Create(second) error = %v", err) }

	items, err := repo.ListByBot(context.Background(), refs.botID, "dry_run", 10)
	if err != nil { t.Fatalf("ListByBot() error = %v", err) }
	if len(items) != 2 || items[0].ID != second.ID {
		t.Fatalf("items = %+v, want second first", items)
	}
}

func TestDeploymentRepository_UpdateDrift_OnlyValidStatus(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	dep := Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: refs.manifestID, Mode: "dry_run", CreatedBy: refs.userID}
	if err := repo.Create(context.Background(), dep); err != nil { t.Fatalf("Create() error = %v", err) }
	err := repo.UpdateDrift(context.Background(), dep.ID, "weird")
	if err == nil {
		t.Fatal("UpdateDrift() error = nil, want CHECK error")
	}
}

func TestDeploymentRepository_ExistsDryRun_TrueAfterCreate(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	dep := Deployment{ID: uuid.Must(uuid.NewRandom()), SourceTaskID: refs.taskID, TargetBotID: refs.botID, LaunchManifestID: refs.manifestID, Mode: "dry_run", CreatedBy: refs.userID}
	if err := repo.Create(context.Background(), dep); err != nil { t.Fatalf("Create() error = %v", err) }
	exists, err := repo.ExistsDryRun(context.Background(), refs.taskID)
	if err != nil { t.Fatalf("ExistsDryRun() error = %v", err) }
	if !exists { t.Fatal("exists = false, want true") }
}

type deploymentRefs struct {
	userID     uuid.UUID
	botID      uuid.UUID
	manifestID uuid.UUID
	taskID     uuid.UUID
}

func newDeploymentRepo(t *testing.T) (*Repository, deploymentRefs) {
	t.Helper()
	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{Image: "postgres:16-alpine", ExposedPorts: []string{"5432/tcp"}, Env: map[string]string{"POSTGRES_DB": "hub", "POSTGRES_USER": "hub", "POSTGRES_PASSWORD": "hubpass"}, WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute)},
		Started: true,
	})
	if err != nil { t.Fatalf("start postgres error = %v", err) }
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitDeploymentPostgres(t, dsn)
	db, err := postgres.Open(ctx, dsn)
	if err != nil { t.Fatalf("postgres.Open() error = %v", err) }
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`
		CREATE TABLE hub_users (id UUID PRIMARY KEY, username TEXT NOT NULL, password_hash TEXT NOT NULL, role TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE bots (id UUID PRIMARY KEY, name TEXT NOT NULL, mode TEXT NOT NULL, base_url TEXT NOT NULL, ws_base_url TEXT NOT NULL, credential_id UUID, state TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE worker_tasks (id UUID PRIMARY KEY, task_type TEXT NOT NULL, payload JSONB NOT NULL, status TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE launch_manifests (
			id UUID PRIMARY KEY,
			config_ref TEXT NOT NULL,
			data_snapshot_id UUID,
			pairlist_snapshot_id UUID,
			image_digest TEXT,
			target_freqtrade_version TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE deployments (
			id UUID PRIMARY KEY,
			source_task_id UUID REFERENCES worker_tasks(id),
			target_bot_id UUID NOT NULL REFERENCES bots(id),
			launch_manifest_id UUID NOT NULL REFERENCES launch_manifests(id),
			mode TEXT NOT NULL CHECK (mode IN ('dry_run','live')),
			drift_status TEXT CHECK (drift_status IN ('no_drift','drift','error')),
			observed_at TIMESTAMPTZ,
			created_by UUID NOT NULL REFERENCES hub_users(id),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_deployments_bot_mode ON deployments(target_bot_id, mode, created_at DESC);
		CREATE INDEX idx_deployments_source_task ON deployments(source_task_id);
	`).Error; err != nil { t.Fatalf("create schema error = %v", err) }
	refs := deploymentRefs{userID: uuid.Must(uuid.NewRandom()), botID: uuid.Must(uuid.NewRandom()), manifestID: uuid.Must(uuid.NewRandom()), taskID: uuid.Must(uuid.NewRandom())}
	if err := db.Exec(`INSERT INTO hub_users (id, username, password_hash, role) VALUES (?, 'u', 'x', 'admin')`, refs.userID).Error; err != nil { t.Fatalf("insert user error = %v", err) }
	if err := db.Exec(`INSERT INTO bots (id, name, mode, base_url, ws_base_url, credential_id, state) VALUES (?, 'bot', 'trade_dry', 'http://bot', 'ws://bot', NULL, 'offline')`, refs.botID).Error; err != nil { t.Fatalf("insert bot error = %v", err) }
	if err := db.Exec(`INSERT INTO worker_tasks (id, task_type, payload, status) VALUES (?, 'backtest', '{}'::jsonb, 'completed')`, refs.taskID).Error; err != nil { t.Fatalf("insert task error = %v", err) }
	if err := db.Exec(`INSERT INTO launch_manifests (id, config_ref, image_digest, target_freqtrade_version) VALUES (?, 'configs/demo.json', 'sha256:abc', '2026.3')`, refs.manifestID).Error; err != nil { t.Fatalf("insert manifest error = %v", err) }
	return NewRepository(db), refs
}

func waitDeploymentPostgres(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, _ := db.DB()
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil { _ = sqlDB.Close(); return }
			_ = sqlDB.Close()
		}
		select {
		case <-ctx.Done(): t.Fatal("postgres did not become ready")
		case <-time.After(200 * time.Millisecond):
		}
	}
}
