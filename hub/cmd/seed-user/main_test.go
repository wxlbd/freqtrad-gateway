//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	platformpostgres "github.com/freqtrade/hub/internal/platform/postgres"
)

func TestSeedUser_Run_UpsertsAdminUser(t *testing.T) {
	dsn := startSeedPostgres(t)
	db := openSeedDB(t, dsn)
	mustExec(t, db, `
		CREATE TABLE hub_users (
			id UUID PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)

	t.Setenv("HUB_DB_URL", dsn)
	t.Setenv("HUB_BOOTSTRAP_ADMIN_USERNAME", "admin")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_PASSWORD", "admin123456")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_ROLE", "admin")

	if err := run(context.Background()); err != nil {
		t.Fatalf("first run() error = %v", err)
	}

	var first struct {
		ID           uuid.UUID
		Role         string
		PasswordHash string
		UpdatedAt    time.Time
	}
	if err := db.Raw(`SELECT id, role, password_hash, updated_at FROM hub_users WHERE username = ?`, "admin").Scan(&first).Error; err != nil {
		t.Fatalf("select first user error = %v", err)
	}
	if first.Role != "admin" {
		t.Fatalf("first role = %q, want %q", first.Role, "admin")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(first.PasswordHash), []byte("admin123456")); err != nil {
		t.Fatalf("first password hash mismatch: %v", err)
	}

	t.Setenv("HUB_BOOTSTRAP_ADMIN_PASSWORD", "changed-password")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_ROLE", "operator")
	time.Sleep(10 * time.Millisecond)

	if err := run(context.Background()); err != nil {
		t.Fatalf("second run() error = %v", err)
	}

	var second struct {
		ID           uuid.UUID
		Role         string
		PasswordHash string
		UpdatedAt    time.Time
	}
	if err := db.Raw(`SELECT id, role, password_hash, updated_at FROM hub_users WHERE username = ?`, "admin").Scan(&second).Error; err != nil {
		t.Fatalf("select second user error = %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("user id = %s, want %s", second.ID, first.ID)
	}
	if second.Role != "operator" {
		t.Fatalf("second role = %q, want %q", second.Role, "operator")
	}
	if second.PasswordHash == first.PasswordHash {
		t.Fatal("password hash did not change on second run")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(second.PasswordHash), []byte("changed-password")); err != nil {
		t.Fatalf("second password hash mismatch: %v", err)
	}
	if !second.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("updated_at = %s, want after %s", second.UpdatedAt, first.UpdatedAt)
	}

	var count int64
	if err := db.Table("hub_users").Where("username = ?", "admin").Count(&count).Error; err != nil {
		t.Fatalf("count users error = %v", err)
	}
	if count != 1 {
		t.Fatalf("user count = %d, want %d", count, 1)
	}
}

func TestSeedUser_Run_InvalidRoleFailsFast(t *testing.T) {
	t.Setenv("HUB_DB_URL", "postgres://ignored")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_USERNAME", "admin")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_PASSWORD", "admin123456")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_ROLE", "superadmin")

	err := run(context.Background())
	if err == nil {
		t.Fatal("run() error = nil, want non-nil")
	}
}

func startSeedPostgres(t *testing.T) string {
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
	waitForSeedPostgresReady(t, dsn)
	return dsn
}

func openSeedDB(t *testing.T, dsn string) *gorm.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := platformpostgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	return db
}

func mustExec(t *testing.T, db *gorm.DB, query string, args ...any) {
	t.Helper()

	if err := db.Exec(query, args...).Error; err != nil {
		t.Fatalf("db.Exec() error = %v", err)
	}
}

func waitForSeedPostgresReady(t *testing.T, dsn string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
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
