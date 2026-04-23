//go:build integration

package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

//go:embed migrations/*.sql
var testMigrations embed.FS

func TestOpen_DBAliveOnRealDB(t *testing.T) {
	t.Parallel()

	dsn := startPostgres(t)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("DB() error = %v", err)
	}
	defer sqlDB.Close()

	if got := sqlDB.Stats().MaxOpenConnections; got != 20 {
		t.Fatalf("MaxOpenConnections = %d, want 20", got)
	}

	if err := sqlDB.PingContext(ctx); err != nil {
		t.Fatalf("PingContext() error = %v", err)
	}

	var value int
	if err := sqlDB.QueryRowContext(ctx, "SELECT 1").Scan(&value); err != nil {
		t.Fatalf("QueryRowContext() error = %v", err)
	}
	if value != 1 {
		t.Fatalf("QueryRowContext() = %d, want 1", value)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	t.Parallel()

	dsn := startPostgres(t)
	if err := Migrate(dsn, testMigrations); err != nil {
		t.Fatalf("Migrate() first run error = %v", err)
	}
	if err := Migrate(dsn, testMigrations); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("Migrate() second run error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("DB() error = %v", err)
	}
	defer sqlDB.Close()

	var exists bool
	if err := sqlDB.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'widgets'
		)`,
	).Scan(&exists); err != nil {
		t.Fatalf("table existence query error = %v", err)
	}
	if !exists {
		t.Fatal("expected widgets table to exist after migrations")
	}
}

func startPostgres(t *testing.T) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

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
		t.Fatalf("failed to start postgres container: %v", err)
	}

	t.Cleanup(func() {
		if err := container.Terminate(context.Background()); err != nil {
			t.Errorf("failed to terminate postgres container: %v", err)
		}
	})

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("failed to get postgres host: %v", err)
	}

	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatalf("failed to get postgres port: %v", err)
	}

	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitForPostgresReady(t, dsn)
	return dsn
}

func waitForPostgresReady(t *testing.T, dsn string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for {
		db, err := Open(ctx, dsn)
		if err == nil {
			sqlDB, dbErr := db.DB()
			if dbErr != nil {
				t.Fatalf("DB() error = %v", dbErr)
			}
			_ = sqlDB.Close()
			return
		}

		select {
		case <-ctx.Done():
			t.Fatalf("postgres did not become ready: %v", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
