//go:build integration

package audit

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAppend_LinksPrevEntry(t *testing.T) {
	t.Parallel()

	db, store := newTestDeps(t)
	service := NewService(db, store, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)))

	firstHash, err := service.Append(context.Background(), Event{Action: "bot.create", TargetType: "bot", TargetID: "bot-1", RequestJSON: []byte(`{"a":1}`), ResultJSON: []byte(`{"ok":true}`)})
	if err != nil {
		t.Fatalf("Append() first error = %v", err)
	}
	_, err = service.Append(context.Background(), Event{Action: "bot.update", TargetType: "bot", TargetID: "bot-1", RequestJSON: []byte(`{"a":2}`), ResultJSON: []byte(`{"ok":true}`)})
	if err != nil {
		t.Fatalf("Append() second error = %v", err)
	}

	rows := loadAuditLogs(t, db)
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	if !bytes.Equal(rows[1].PrevHash, firstHash) {
		t.Fatalf("prev_hash = %x, want %x", rows[1].PrevHash, firstHash)
	}
}

func TestAppend_ComputesEntryHashDeterministic(t *testing.T) {
	t.Parallel()

	db, store := newTestDeps(t)
	service := NewService(db, store, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)))
	event := Event{Action: "bot.create", TargetType: "bot", TargetID: "bot-1", RequestJSON: []byte(`{"a":1}`), ResultJSON: []byte(`{"ok":true}`)}

	firstHash, err := service.Append(context.Background(), event)
	if err != nil {
		t.Fatalf("Append() first error = %v", err)
	}
	if err := db.Exec(`TRUNCATE TABLE audit_logs`).Error; err != nil {
		t.Fatalf("TRUNCATE audit_logs error = %v", err)
	}
	secondHash, err := service.Append(context.Background(), event)
	if err != nil {
		t.Fatalf("Append() second error = %v", err)
	}

	if !bytes.Equal(firstHash, secondHash) {
		t.Fatalf("entry_hash mismatch: %x != %x", firstHash, secondHash)
	}
}

func TestAppend_LargeBeforeOffloadsToS3(t *testing.T) {
	t.Parallel()

	db, store := newTestDeps(t)
	service := NewService(db, store, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)))

	_, err := service.Append(context.Background(), Event{
		Action:      "bot.create",
		TargetType:  "bot",
		TargetID:    "bot-1",
		RequestJSON: []byte(`{"a":1}`),
		ResultJSON:  []byte(`{"ok":true}`),
		BeforeJSON:  bytes.Repeat([]byte("a"), 20*1024),
	})
	if err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	rows := loadAuditLogs(t, db)
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	if rows[0].BeforeRef == "" {
		t.Fatal("before_ref is empty")
	}
	exists, err := store.Exists(context.Background(), rows[0].BeforeRef)
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Fatalf("Exists(%q) = false, want true", rows[0].BeforeRef)
	}
}

func TestAppend_TamperBreaksChain(t *testing.T) {
	t.Parallel()

	db, store := newTestDeps(t)
	service := NewService(db, store, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)))

	_, err := service.Append(context.Background(), Event{Action: "bot.create", TargetType: "bot", TargetID: "bot-1", RequestJSON: []byte(`{"a":1}`), ResultJSON: []byte(`{"ok":true}`)})
	if err != nil {
		t.Fatalf("Append() first error = %v", err)
	}
	_, err = service.Append(context.Background(), Event{Action: "bot.update", TargetType: "bot", TargetID: "bot-1", RequestJSON: []byte(`{"a":2}`), ResultJSON: []byte(`{"ok":true}`)})
	if err != nil {
		t.Fatalf("Append() second error = %v", err)
	}

	rows := loadAuditLogs(t, db)
	if err := db.Exec(`UPDATE audit_logs SET entry_hash = ? WHERE id = ?`, []byte("tampered"), rows[0].ID).Error; err != nil {
		t.Fatalf("tamper update error = %v", err)
	}

	rowNumber, err := service.Verify(context.Background())
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if rowNumber != 1 {
		t.Fatalf("Verify() rowNumber = %d, want 1", rowNumber)
	}
}

type auditRow struct {
	ID        string
	PrevHash  []byte
	EntryHash []byte
	BeforeRef string
}

func newTestDeps(t *testing.T) (*gorm.DB, objectstore.Client) {
	t.Helper()

	db := openTestDB(t)
	store := newTestObjectStore(t)
	return db, store
}

func loadAuditLogs(t *testing.T, db *gorm.DB) []auditRow {
	t.Helper()

	var rows []auditRow
	if err := db.Raw(`SELECT id, prev_hash, entry_hash, before_ref FROM audit_logs ORDER BY created_at ASC`).Scan(&rows).Error; err != nil {
		t.Fatalf("load audit logs error = %v", err)
	}
	return rows
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := startPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := postgres.Open(ctx, dsn)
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

	if err := db.Exec(`
		CREATE TABLE audit_logs (
			id UUID PRIMARY KEY,
			actor_id UUID,
			action TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT,
			idempotency_key TEXT,
			request_hash BYTEA NOT NULL,
			result_hash BYTEA NOT NULL,
			prev_hash BYTEA NOT NULL,
			entry_hash BYTEA NOT NULL,
			before_ref TEXT,
			after_ref TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_audit_logs_target ON audit_logs(target_type, target_id, created_at DESC);
		CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, created_at DESC);
	`).Error; err != nil {
		t.Fatalf("create audit_logs table error = %v", err)
	}

	return db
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

func newTestObjectStore(t *testing.T) objectstore.Client {
	t.Helper()

	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{
				"MINIO_ROOT_USER":     "hubadmin",
				"MINIO_ROOT_PASSWORD": "hubadminpw",
			},
			Cmd:        []string{"server", "/data"},
			WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start minio container error = %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Errorf("terminate minio container error = %v", err)
		}
	})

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
