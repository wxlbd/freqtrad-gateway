//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/bots"
	platformpostgres "github.com/freqtrade/hub/internal/platform/postgres"
)

func TestSeedBot_Run_ValidatesLoginAndUpsertsBot(t *testing.T) {
	dsn := startSeedPostgres(t)
	db := openSeedDB(t, dsn)
	mustExec(t, db, `
		CREATE TABLE bot_credentials (
			id UUID PRIMARY KEY,
			username_enc BYTEA NOT NULL,
			password_enc BYTEA NOT NULL,
			ws_token_enc BYTEA NOT NULL,
			dek_wrapped BYTEA NOT NULL,
			nonce BYTEA NOT NULL,
			key_version INTEGER NOT NULL DEFAULT 1,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE bots (
			id UUID PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			mode TEXT NOT NULL,
			base_url TEXT NOT NULL,
			ws_base_url TEXT NOT NULL,
			credential_id UUID NOT NULL REFERENCES bot_credentials(id),
			running_launch_ref TEXT,
			state TEXT NOT NULL DEFAULT 'offline',
			api_version TEXT,
			version TEXT,
			force_entry_on BOOLEAN NOT NULL DEFAULT false,
			freqai_enabled BOOLEAN NOT NULL DEFAULT false,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)

	var loginCalls atomic.Int32
	requestErrs := newRequestErrorCollector()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/token/login" {
			requestErrs.Reportf("path = %q, want %q", r.URL.Path, "/api/v1/token/login")
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodPost {
			requestErrs.Reportf("method = %q, want %q", r.Method, http.MethodPost)
			http.Error(w, "unexpected method", http.StatusBadRequest)
			return
		}

		loginCalls.Add(1)

		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			requestErrs.Reportf("Decode() error = %v", err)
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if body["username"] != "ftbot" || body["password"] != "ftbotpass" {
			requestErrs.Reportf("login body = %#v", body)
			http.Error(w, "unexpected credentials", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"b"}`))
	}))
	defer server.Close()

	t.Setenv("HUB_DB_URL", dsn)
	t.Setenv("HUB_MASTER_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("HUB_BOOTSTRAP_BOT_NAME", "compose-bot")
	t.Setenv("HUB_BOOTSTRAP_BOT_MODE", "trade_dry")
	t.Setenv("HUB_BOOTSTRAP_BOT_BASE_URL", server.URL)
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_BASE_URL", "ws://freqtrade:8080")
	t.Setenv("HUB_BOOTSTRAP_BOT_USERNAME", "ftbot")
	t.Setenv("HUB_BOOTSTRAP_BOT_PASSWORD", "ftbotpass")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_TOKEN", "ws-secret")

	if err := run(context.Background()); err != nil {
		t.Fatalf("first run() error = %v", err)
	}
	requestErrs.Assert(t)

	service := bots.NewService(bots.NewRepository(db), "0123456789abcdef0123456789abcdef")
	stored, err := bots.NewRepository(db).FindByName(context.Background(), "compose-bot")
	if err != nil {
		t.Fatalf("FindByName() error = %v", err)
	}
	if stored.BaseURL != server.URL {
		t.Fatalf("base_url = %q, want %q", stored.BaseURL, server.URL)
	}
	if stored.WSBaseURL != "ws://freqtrade:8080" {
		t.Fatalf("ws_base_url = %q, want %q", stored.WSBaseURL, "ws://freqtrade:8080")
	}
	username, password, wsToken, err := service.GetDecryptedCredentials(context.Background(), stored.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() error = %v", err)
	}
	if username != "ftbot" || password != "ftbotpass" || wsToken != "ws-secret" {
		t.Fatalf("credentials = (%q, %q, %q)", username, password, wsToken)
	}

	t.Setenv("HUB_BOOTSTRAP_BOT_WS_BASE_URL", "ws://freqtrade:9090")
	t.Setenv("HUB_BOOTSTRAP_BOT_USERNAME", "ftbot-2")
	t.Setenv("HUB_BOOTSTRAP_BOT_PASSWORD", "ftbotpass-2")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_TOKEN", "ws-secret-2")

	requestErrs = newRequestErrorCollector()
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/token/login" {
			requestErrs.Reportf("path = %q, want %q", r.URL.Path, "/api/v1/token/login")
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		loginCalls.Add(1)
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			requestErrs.Reportf("Decode() error = %v", err)
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if body["username"] != "ftbot-2" || body["password"] != "ftbotpass-2" {
			requestErrs.Reportf("login body = %#v", body)
			http.Error(w, "unexpected credentials", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"c","refresh_token":"d"}`))
	})

	if err := run(context.Background()); err != nil {
		t.Fatalf("second run() error = %v", err)
	}
	requestErrs.Assert(t)

	updated, err := bots.NewRepository(db).FindByName(context.Background(), "compose-bot")
	if err != nil {
		t.Fatalf("FindByName() after update error = %v", err)
	}
	if updated.ID != stored.ID {
		t.Fatalf("bot id = %s, want %s", updated.ID, stored.ID)
	}
	if updated.WSBaseURL != "ws://freqtrade:9090" {
		t.Fatalf("updated ws_base_url = %q, want %q", updated.WSBaseURL, "ws://freqtrade:9090")
	}
	username, password, wsToken, err = service.GetDecryptedCredentials(context.Background(), updated.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() after update error = %v", err)
	}
	if username != "ftbot-2" || password != "ftbotpass-2" || wsToken != "ws-secret-2" {
		t.Fatalf("updated credentials = (%q, %q, %q)", username, password, wsToken)
	}

	var count int64
	if err := db.Table("bots").Where("name = ?", "compose-bot").Count(&count).Error; err != nil {
		t.Fatalf("count bot error = %v", err)
	}
	if count != 1 {
		t.Fatalf("bot count = %d, want %d", count, 1)
	}
	if loginCalls.Load() != 2 {
		t.Fatalf("login call count = %d, want %d", loginCalls.Load(), 2)
	}
}

func TestSeedBot_Run_LoginFailureDoesNotWriteBot(t *testing.T) {
	dsn := startSeedPostgres(t)
	db := openSeedDB(t, dsn)
	mustExec(t, db, `
		CREATE TABLE bot_credentials (
			id UUID PRIMARY KEY,
			username_enc BYTEA NOT NULL,
			password_enc BYTEA NOT NULL,
			ws_token_enc BYTEA NOT NULL,
			dek_wrapped BYTEA NOT NULL,
			nonce BYTEA NOT NULL,
			key_version INTEGER NOT NULL DEFAULT 1,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE bots (
			id UUID PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			mode TEXT NOT NULL,
			base_url TEXT NOT NULL,
			ws_base_url TEXT NOT NULL,
			credential_id UUID NOT NULL REFERENCES bot_credentials(id),
			running_launch_ref TEXT,
			state TEXT NOT NULL DEFAULT 'offline',
			api_version TEXT,
			version TEXT,
			force_entry_on BOOLEAN NOT NULL DEFAULT false,
			freqai_enabled BOOLEAN NOT NULL DEFAULT false,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)

	requestErrs := newRequestErrorCollector()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/token/login" {
			requestErrs.Reportf("path = %q, want %q", r.URL.Path, "/api/v1/token/login")
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"unauthorized"}`))
	}))
	defer server.Close()

	t.Setenv("HUB_DB_URL", dsn)
	t.Setenv("HUB_MASTER_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("HUB_BOOTSTRAP_BOT_NAME", "compose-bot")
	t.Setenv("HUB_BOOTSTRAP_BOT_MODE", "trade_dry")
	t.Setenv("HUB_BOOTSTRAP_BOT_BASE_URL", server.URL)
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_BASE_URL", "ws://freqtrade:8080")
	t.Setenv("HUB_BOOTSTRAP_BOT_USERNAME", "ftbot")
	t.Setenv("HUB_BOOTSTRAP_BOT_PASSWORD", "ftbotpass")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_TOKEN", "ws-secret")

	err := run(context.Background())
	if err == nil {
		t.Fatal("run() error = nil, want non-nil")
	}
	requestErrs.Assert(t)

	var botCount int64
	if err := db.Table("bots").Where("name = ?", "compose-bot").Count(&botCount).Error; err != nil {
		t.Fatalf("count bot error = %v", err)
	}
	if botCount != 0 {
		t.Fatalf("bot count = %d, want %d", botCount, 0)
	}
}

func TestSeedBot_Run_InvalidMasterKeyFailsFast(t *testing.T) {
	t.Setenv("HUB_DB_URL", "postgres://ignored")
	t.Setenv("HUB_MASTER_KEY", "short")
	t.Setenv("HUB_BOOTSTRAP_BOT_NAME", "compose-bot")
	t.Setenv("HUB_BOOTSTRAP_BOT_MODE", "trade_dry")
	t.Setenv("HUB_BOOTSTRAP_BOT_BASE_URL", "http://freqtrade:8080")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_BASE_URL", "ws://freqtrade:8080")
	t.Setenv("HUB_BOOTSTRAP_BOT_USERNAME", "ftbot")
	t.Setenv("HUB_BOOTSTRAP_BOT_PASSWORD", "ftbotpass")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_TOKEN", "ws-secret")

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

type requestErrorCollector struct {
	mu   sync.Mutex
	err  error
}

func newRequestErrorCollector() *requestErrorCollector {
	return &requestErrorCollector{}
}

func (c *requestErrorCollector) Reportf(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return
	}
	c.err = fmt.Errorf(format, args...)
}

func (c *requestErrorCollector) Assert(t *testing.T) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		t.Fatal(c.err)
	}
}
