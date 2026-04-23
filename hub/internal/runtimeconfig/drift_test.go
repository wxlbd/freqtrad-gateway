package runtimeconfig

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestDrift_ComputeDrift_NoChange_ReturnsNoDrift(t *testing.T) {
	t.Parallel()

	desired := map[string]any{"timeframe": "5m", "exchange": map[string]any{"pair_whitelist": []any{"BTC/USDT"}}}
	report := ComputeDrift(desired, desired)
	if report.Status != "no_drift" {
		t.Fatalf("status = %q, want no_drift", report.Status)
	}
	if len(report.Fields) != 0 {
		t.Fatalf("len(fields) = %d, want 0", len(report.Fields))
	}
}

func TestDrift_ComputeDrift_OnlyWhitelisted(t *testing.T) {
	t.Parallel()

	desired := map[string]any{"timeframe": "5m", "strategy": "A"}
	observed := map[string]any{"timeframe": "5m", "strategy": "B"}
	report := ComputeDrift(desired, observed)
	if report.Status != "no_drift" {
		t.Fatalf("status = %q, want no_drift", report.Status)
	}
}

func TestDrift_ComputeDrift_DiffTimeframe_ReportsOnePath(t *testing.T) {
	t.Parallel()

	report := ComputeDrift(map[string]any{"timeframe": "5m"}, map[string]any{"timeframe": "15m"})
	if report.Status != "drift" {
		t.Fatalf("status = %q, want drift", report.Status)
	}
	if len(report.Fields) != 1 || report.Fields[0].Path != "timeframe" {
		t.Fatalf("fields = %+v, want one timeframe diff", report.Fields)
	}
}

func TestDrift_ComputeDrift_DeeplyNested(t *testing.T) {
	t.Parallel()

	desired := map[string]any{"exchange": map[string]any{"pair_whitelist": []any{"BTC/USDT", "ETH/USDT"}}}
	observed := map[string]any{"exchange": map[string]any{"pair_whitelist": []any{"ETH/USDT", "BTC/USDT"}}}
	report := ComputeDrift(desired, observed)
	if report.Status != "no_drift" {
		t.Fatalf("status = %q, want no_drift", report.Status)
	}
	if len(report.Fields) != 0 {
		t.Fatalf("fields = %+v, want 0", report.Fields)
	}
}

func TestDrift_Observe_PersistsSnapshotWithStatus(t *testing.T) {
	t.Parallel()

	db, store := newDriftDeps(t)
	if err := db.Exec(`
		CREATE TABLE config_snapshots (
			id UUID PRIMARY KEY,
			sha256 BYTEA NOT NULL UNIQUE,
			s3_key TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE launch_manifests (
			id UUID PRIMARY KEY,
			strategy_revision_id UUID,
			config_ref TEXT NOT NULL,
			data_snapshot_id UUID,
			pairlist_snapshot_id UUID,
			config_files JSONB NOT NULL DEFAULT '[]'::jsonb,
			cli_args JSONB NOT NULL DEFAULT '[]'::jsonb,
			env_overrides_ref TEXT,
			image_digest TEXT,
			target_freqtrade_version TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE bots (
			id UUID PRIMARY KEY,
			name TEXT NOT NULL,
			mode TEXT NOT NULL,
			base_url TEXT NOT NULL,
			ws_base_url TEXT NOT NULL,
			credential_id UUID,
			state TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_launch_manifests_config_ref ON launch_manifests(config_ref);
		CREATE TABLE bot_runtime_snapshots (
			id UUID PRIMARY KEY,
			bot_id UUID NOT NULL REFERENCES bots(id),
			launch_manifest_id UUID NOT NULL REFERENCES launch_manifests(id),
			observed_config_ref TEXT NOT NULL,
			drift_status TEXT NOT NULL CHECK (drift_status IN ('no_drift','drift','error')),
			drift_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
			observed_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_bot_runtime_snapshots_bot ON bot_runtime_snapshots(bot_id, observed_at DESC);
	`).Error; err != nil {
		t.Fatalf("create drift tables error = %v", err)
	}

	service := NewDriftService(db, store, func(context.Context, uuid.UUID) (map[string]any, error) {
		return map[string]any{"timeframe": "15m"}, nil
	})
	botID := uuid.Must(uuid.NewRandom())
	manifestID := uuid.Must(uuid.NewRandom())
	if err := db.Exec(`INSERT INTO bots (id, name, mode, base_url, ws_base_url, credential_id, state) VALUES (?, 'bot-a', 'trade_dry', 'http://bot', 'ws://bot', NULL, 'offline')`, botID).Error; err != nil {
		t.Fatalf("insert bot error = %v", err)
	}
	if err := db.Exec(`INSERT INTO launch_manifests (id, config_ref, target_freqtrade_version) VALUES (?, ?, '2026.3')`, manifestID, "configs/desired.json").Error; err != nil {
		t.Fatalf("insert manifest error = %v", err)
	}
	if err := store.Put(context.Background(), "configs/desired.json", bytes.NewReader([]byte(`{"timeframe":"5m"}`)), int64(len([]byte(`{"timeframe":"5m"}`))), "application/json"); err != nil {
		t.Fatalf("Put(desired) error = %v", err)
	}

	report, err := service.Observe(context.Background(), botID, manifestID)
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	if report.Status != "drift" {
		t.Fatalf("status = %q, want drift", report.Status)
	}

	var count int64
	if err := db.Table("bot_runtime_snapshots").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("bot_runtime_snapshots rows = %d, want 1", count)
	}

	var status string
	if err := db.Raw(`SELECT drift_status FROM bot_runtime_snapshots WHERE bot_id = ?`, botID).Scan(&status).Error; err != nil {
		t.Fatalf("select drift_status error = %v", err)
	}
	if status != "drift" {
		t.Fatalf("drift_status = %q, want drift", status)
	}
}

func newDriftDeps(t *testing.T) (*gorm.DB, objectstore.Client) {
	t.Helper()
	ctx := context.Background()
	dsn := startDriftPostgres(t, ctx)
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	store := newDriftObjectStore(t, ctx)
	return db, store
}

func startDriftPostgres(t *testing.T, ctx context.Context) string {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "postgres:16-alpine",
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{
				"POSTGRES_DB":       "hub",
				"POSTGRES_USER":     "hub",
				"POSTGRES_PASSWORD": "hubpass",
			},
			WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start postgres error = %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("container.Host() error = %v", err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatalf("container.MappedPort() error = %v", err)
	}
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitForDriftPostgres(t, dsn)
	return dsn
}

func waitForDriftPostgres(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, dbErr := db.DB()
			if dbErr != nil {
				t.Fatalf("db.DB() error = %v", dbErr)
			}
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
				_ = sqlDB.Close()
				return
			}
			_ = sqlDB.Close()
		}
		select {
		case <-ctx.Done():
			t.Fatalf("postgres did not become ready: %v", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func newDriftObjectStore(t *testing.T, ctx context.Context) objectstore.Client {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{
				"MINIO_ROOT_USER":     "hubadmin",
				"MINIO_ROOT_PASSWORD": "hubadminpw",
			},
			Cmd:        []string{"server", "/data"},
			WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start minio error = %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("container.Host() error = %v", err)
	}
	port, err := container.MappedPort(ctx, "9000/tcp")
	if err != nil {
		t.Fatalf("container.MappedPort() error = %v", err)
	}
	store, err := objectstore.New(objectstore.Config{
		Endpoint:  fmt.Sprintf("%s:%s", host, port.Port()),
		AccessKey: "hubadmin",
		SecretKey: "hubadminpw",
		Bucket:    "hub-artifacts",
		UseSSL:    false,
	})
	if err != nil {
		t.Fatalf("objectstore.New() error = %v", err)
	}
	return store
}
