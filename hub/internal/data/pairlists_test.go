//go:build integration

package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

func TestPairlist_FreezeStatic_Dedupe(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	service := NewService(db, store, nil)

	first, err := service.FreezeStatic(context.Background(), []string{"BTC/USDT", "ETH/USDT"})
	if err != nil {
		t.Fatalf("FreezeStatic(first) error = %v", err)
	}
	second, err := service.FreezeStatic(context.Background(), []string{"ETH/USDT", "BTC/USDT", "BTC/USDT"})
	if err != nil {
		t.Fatalf("FreezeStatic(second) error = %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("snapshot ids differ: %s != %s", first.ID, second.ID)
	}
	if first.PairCount != 2 || second.PairCount != 2 {
		t.Fatalf("pair_count = %d/%d, want 2", first.PairCount, second.PairCount)
	}

	var count int64
	if err := db.Table("pairlist_snapshots").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("pairlist_snapshots rows = %d, want 1", count)
	}
}

func TestPairlist_FreezeStatic_PutsToS3(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	service := NewService(db, store, nil)

	snapshot, err := service.FreezeStatic(context.Background(), []string{"ETH/USDT", "BTC/USDT", "BTC/USDT"})
	if err != nil {
		t.Fatalf("FreezeStatic() error = %v", err)
	}
	exists, err := store.Exists(context.Background(), snapshot.Ref)
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Fatalf("Exists(%q) = false, want true", snapshot.Ref)
	}
	reader, err := store.Get(context.Background(), snapshot.Ref)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(content) != `["BTC/USDT","ETH/USDT"]` {
		t.Fatalf("stored content = %s, want [\"BTC/USDT\",\"ETH/USDT\"]", string(content))
	}
}

func TestPairlist_FreezeResolved_UsesUpstreamWhitelist(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	service := NewService(db, store, func(context.Context, uuid.UUID) ([]string, error) {
		return []string{"BTC/USDT", "ETH/USDT", "XRP/USDT"}, nil
	})

	snapshot, err := service.FreezeResolved(context.Background(), uuid.Must(uuid.NewRandom()))
	if err != nil {
		t.Fatalf("FreezeResolved() error = %v", err)
	}
	if snapshot.PairCount != 3 {
		t.Fatalf("pair_count = %d, want 3", snapshot.PairCount)
	}
	if snapshot.SourceType != "dynamic_resolved" {
		t.Fatalf("source_type = %q, want dynamic_resolved", snapshot.SourceType)
	}
}

func newPairlistDeps(t *testing.T) (*gorm.DB, objectstore.Client) {
	t.Helper()
	ctx := context.Background()
	dsn := startPairlistPostgres(t, ctx)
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
		CREATE TABLE pairlist_snapshots (
			id UUID PRIMARY KEY,
			source_type TEXT NOT NULL CHECK (source_type IN ('static','dynamic_resolved')),
			sha256 BYTEA NOT NULL UNIQUE,
			pairlist_ref TEXT NOT NULL,
			pair_count INTEGER NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`).Error; err != nil {
		t.Fatalf("create pairlist_snapshots error = %v", err)
	}
	store := newPairlistObjectStore(t, ctx)
	return db, store
}

func startPairlistPostgres(t *testing.T, ctx context.Context) string {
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
	waitForPairlistPostgres(t, dsn)
	return dsn
}

func waitForPairlistPostgres(t *testing.T, dsn string) {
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

func newPairlistObjectStore(t *testing.T, ctx context.Context) objectstore.Client {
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

func decodePairlistJSON(t *testing.T, raw []byte) []string {
	t.Helper()
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return items
}
