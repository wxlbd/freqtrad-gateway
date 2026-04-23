//go:build integration

package runtimeconfig

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

func TestSnapshotsAndManifest_SaveConfig_Dedupe(t *testing.T) {
	t.Parallel()

	db, store := newSnapshotDeps(t)
	service := NewSnapshotService(db, store)
	raw := []byte(`{"timeframe":"5m"}`)

	first, err := service.SaveConfig(context.Background(), raw)
	if err != nil {
		t.Fatalf("SaveConfig(first) error = %v", err)
	}
	second, err := service.SaveConfig(context.Background(), raw)
	if err != nil {
		t.Fatalf("SaveConfig(second) error = %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("snapshot ids differ: %s != %s", first.ID, second.ID)
	}

	var count int64
	if err := db.Table("config_snapshots").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("config_snapshots rows = %d, want 1", count)
	}
}

func TestSnapshotsAndManifest_SaveConfig_PutsToS3(t *testing.T) {
	t.Parallel()

	db, store := newSnapshotDeps(t)
	service := NewSnapshotService(db, store)
	raw := []byte(`{"timeframe":"5m"}`)

	snapshot, err := service.SaveConfig(context.Background(), raw)
	if err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	expectedKey := fmt.Sprintf("configs/%x.json", sha256.Sum256(raw))
	if snapshot.S3Key != expectedKey {
		t.Fatalf("S3Key = %q, want %q", snapshot.S3Key, expectedKey)
	}
	exists, err := store.Exists(context.Background(), expectedKey)
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Fatalf("Exists(%q) = false, want true", expectedKey)
	}
	reader, err := store.Get(context.Background(), expectedKey)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !bytes.Equal(content, raw) {
		t.Fatalf("stored content = %q, want %q", content, raw)
	}
}

func TestSnapshotsAndManifest_CreateManifest_FreezesAllInputs(t *testing.T) {
	t.Parallel()

	db, store := newSnapshotDeps(t)
	service := NewSnapshotService(db, store)
	strategyRevisionID := uuid.Must(uuid.NewRandom())
	dataSnapshotID := uuid.Must(uuid.NewRandom())
	pairlistSnapshotID := uuid.Must(uuid.NewRandom())

	manifest, err := service.CreateManifest(context.Background(), Manifest{
		StrategyRevisionID:    &strategyRevisionID,
		DataSnapshotID:        &dataSnapshotID,
		PairlistSnapshotID:    &pairlistSnapshotID,
		ConfigRef:             "configs/demo.json",
		ConfigFiles:           []string{"base.json", "override.json"},
		CLIArgs:               []string{"trade", "--strategy", "SampleStrategy"},
		EnvOverridesRef:       "s3://env/demo.json",
		ImageDigest:           "sha256:demo",
		TargetFreqtradeVersion: "2026.3",
	})
	if err != nil {
		t.Fatalf("CreateManifest() error = %v", err)
	}

	var stored manifestModel
	if err := db.First(&stored, "id = ?", manifest.ID).Error; err != nil {
		t.Fatalf("load manifest error = %v", err)
	}
	if stored.ConfigRef != "configs/demo.json" || stored.EnvOverridesRef != "s3://env/demo.json" || stored.ImageDigest != "sha256:demo" || stored.TargetFreqtradeVersion != "2026.3" {
		t.Fatalf("stored manifest fields mismatch: %+v", stored)
	}
	assertJSONStringArray(t, stored.ConfigFiles, []string{"base.json", "override.json"})
	assertJSONStringArray(t, stored.CLIArgs, []string{"trade", "--strategy", "SampleStrategy"})
}

func TestSnapshotsAndManifest_CreateManifest_Immutable(t *testing.T) {
	t.Parallel()

	path := filepath.Join("snapshots.go")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	if strings.Contains(string(content), "UpdateManifest") || strings.Contains(string(content), "UPDATE launch_manifests") {
		t.Fatalf("snapshots.go exposes manifest mutation: %s", string(content))
	}
}

func newSnapshotDeps(t *testing.T) (*gorm.DB, objectstore.Client) {
	t.Helper()
	ctx := context.Background()

	dsn := startSnapshotPostgres(t, ctx)
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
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
		CREATE INDEX idx_launch_manifests_config_ref ON launch_manifests(config_ref);
	`).Error; err != nil {
		t.Fatalf("create tables error = %v", err)
	}

	store := newSnapshotObjectStore(t, ctx)
	return db, store
}

func startSnapshotPostgres(t *testing.T, ctx context.Context) string {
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
	waitForSnapshotPostgres(t, dsn)
	return dsn
}

func waitForSnapshotPostgres(t *testing.T, dsn string) {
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

func newSnapshotObjectStore(t *testing.T, ctx context.Context) objectstore.Client {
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

func assertJSONStringArray(t *testing.T, raw []byte, want []string) {
	t.Helper()
	var got []string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", string(raw), err)
	}
	if len(got) != len(want) {
		t.Fatalf("len(array) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("array[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
