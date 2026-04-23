//go:build integration

package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/gorm/logger"

	platformcrypto "github.com/freqtrade/hub/internal/platform/crypto"
	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/postgres"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testMasterKey = "0123456789abcdef0123456789abcdef"

func TestRegister_PersistsEncryptedCreds(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)

	bot, err := service.Register(context.Background(), RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	var storedBot botRecord
	if err := db.First(&storedBot, "id = ?", bot.ID).Error; err != nil {
		t.Fatalf("load bot error = %v", err)
	}
	if storedBot.CredentialID == "00000000-0000-0000-0000-000000000000" {
		t.Fatal("credential_id is empty")
	}

	var creds credentialRecord
	if err := db.First(&creds, "id = ?", storedBot.CredentialID).Error; err != nil {
		t.Fatalf("load credentials error = %v", err)
	}
	if bytes.Equal(creds.PasswordEnc, []byte("ft-pass")) {
		t.Fatal("password_enc stored plaintext")
	}

	masterAEAD, err := platformcrypto.NewAEAD([]byte(testMasterKey))
	if err != nil {
		t.Fatalf("crypto.NewAEAD(master) error = %v", err)
	}
	dek, err := masterAEAD.Decrypt(creds.DEKWrapped)
	if err != nil {
		t.Fatalf("masterAEAD.Decrypt() error = %v", err)
	}
	credentialAEAD, err := platformcrypto.NewAEAD(dek)
	if err != nil {
		t.Fatalf("crypto.NewAEAD(dek) error = %v", err)
	}
	password, err := credentialAEAD.Decrypt(creds.PasswordEnc)
	if err != nil {
		t.Fatalf("credentialAEAD.Decrypt() error = %v", err)
	}
	if got := string(password); got != "ft-pass" {
		t.Fatalf("password = %q, want %q", got, "ft-pass")
	}
}

func TestRegister_DuplicateNameReturnsConflict(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	if _, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	}); err != nil {
		t.Fatalf("first Register() error = %v", err)
	}

	_, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:9090",
		WSBaseURL: "ws://localhost:9090",
		Mode:      "trade_dry",
		Username:  "ft-user-2",
		Password:  "ft-pass-2",
		WSToken:   "ws-secret-2",
	})

	assertAPIError(t, err, 409, "BOT_NAME_CONFLICT")
}

func TestRegister_NormalizesTrimmedFieldsBeforePersist(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	bot, err := service.Register(ctx, RegisterInput{
		Name:      "  dryrun-a  ",
		BaseURL:   "  http://localhost:8080  ",
		WSBaseURL: "  ws://localhost:8080  ",
		Mode:      "  trade_dry  ",
		Username:  "ft-user",
		Password:  "  ft-pass  ",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if bot.Name != "dryrun-a" {
		t.Fatalf("bot.Name = %q, want %q", bot.Name, "dryrun-a")
	}
	if bot.Mode != "trade_dry" {
		t.Fatalf("bot.Mode = %q, want %q", bot.Mode, "trade_dry")
	}
	if bot.BaseURL != "http://localhost:8080" {
		t.Fatalf("bot.BaseURL = %q, want %q", bot.BaseURL, "http://localhost:8080")
	}
	if bot.WSBaseURL != "ws://localhost:8080" {
		t.Fatalf("bot.WSBaseURL = %q, want %q", bot.WSBaseURL, "ws://localhost:8080")
	}

	stored, err := service.Get(ctx, bot.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if stored.Mode != "trade_dry" {
		t.Fatalf("stored.Mode = %q, want %q", stored.Mode, "trade_dry")
	}
	if stored.BaseURL != "http://localhost:8080" {
		t.Fatalf("stored.BaseURL = %q, want %q", stored.BaseURL, "http://localhost:8080")
	}
	if stored.WSBaseURL != "ws://localhost:8080" {
		t.Fatalf("stored.WSBaseURL = %q, want %q", stored.WSBaseURL, "ws://localhost:8080")
	}

	username, password, wsToken, err := service.GetDecryptedCredentials(ctx, bot.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() error = %v", err)
	}
	if username != "ft-user" {
		t.Fatalf("username = %q, want %q", username, "ft-user")
	}
	if password != "  ft-pass  " {
		t.Fatalf("password = %q, want %q", password, "  ft-pass  ")
	}
	if wsToken != "ws-secret" {
		t.Fatalf("wsToken = %q, want %q", wsToken, "ws-secret")
	}
}

func TestRegister_HandlerResponseHasNoSecret(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	handler := NewHandler(service)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	handler.RegisterRoutes(router.Group("/api/hub/v1/bots"))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/bots", bytes.NewBufferString(`{"name":"dryrun-a","base_url":"http://localhost:8080","ws_base_url":"ws://localhost:8080","mode":"trade_dry","credentials":{"username":"ft-user","password":"ft-pass","ws_token":"ws-secret"}}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusCreated {
		t.Fatalf("status = %d, want %d", got, http.StatusCreated)
	}
	for _, forbidden := range []string{"credentials", "password", "ws_token"} {
		if strings.Contains(recorder.Body.String(), forbidden) {
			t.Fatalf("response leaked %q: %s", forbidden, recorder.Body.String())
		}
	}
}

func TestList_DoesNotJoinCredentials(t *testing.T) {
	t.Parallel()

	var sqlLogs bytes.Buffer
	db, _ := openTestDB(t, &sqlLogs)
	service := NewService(NewRepository(db), testMasterKey)

	_, err := service.Register(context.Background(), RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	sqlLogs.Reset()
	if _, err := service.List(context.Background()); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if strings.Contains(strings.ToLower(sqlLogs.String()), "bot_credentials") {
		t.Fatalf("List() joined credentials table: %s", sqlLogs.String())
	}
}

func TestGetDecryptedCredentials_RoundTrip(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)

	bot, err := service.Register(context.Background(), RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	username, password, wsToken, err := service.GetDecryptedCredentials(context.Background(), bot.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() error = %v", err)
	}
	if username != "ft-user" || password != "ft-pass" || wsToken != "ws-secret" {
		t.Fatalf("credentials = (%q, %q, %q)", username, password, wsToken)
	}
}

func TestUpdate_RenameToExistingNameReturnsConflict(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	first, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("first Register() error = %v", err)
	}

	second, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-b",
		BaseURL:   "http://localhost:9090",
		WSBaseURL: "ws://localhost:9090",
		Mode:      "trade_dry",
		Username:  "ft-user-2",
		Password:  "ft-pass-2",
		WSToken:   "ws-secret-2",
	})
	if err != nil {
		t.Fatalf("second Register() error = %v", err)
	}

	patchName := first.Name
	_, err = service.Update(ctx, second.ID, BotPatch{Name: &patchName})
	assertAPIError(t, err, 409, "BOT_NAME_CONFLICT")
}

func TestUpdate_BlankNameReturnsValidationError(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	bot, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	blank := "   "
	_, err = service.Update(ctx, bot.ID, BotPatch{Name: &blank})
	assertAPIError(t, err, 400, "VALIDATION_ERROR")
}

func TestUpdate_TrimmedURLsPersisted(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	bot, err := service.Register(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	baseURL := "  http://localhost:9090  "
	wsBaseURL := "  ws://localhost:9090  "
	updated, err := service.Update(ctx, bot.ID, BotPatch{
		BaseURL:   &baseURL,
		WSBaseURL: &wsBaseURL,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if updated.BaseURL != "http://localhost:9090" {
		t.Fatalf("updated.BaseURL = %q, want %q", updated.BaseURL, "http://localhost:9090")
	}
	if updated.WSBaseURL != "ws://localhost:9090" {
		t.Fatalf("updated.WSBaseURL = %q, want %q", updated.WSBaseURL, "ws://localhost:9090")
	}

	stored, err := service.Get(ctx, bot.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if stored.BaseURL != "http://localhost:9090" {
		t.Fatalf("stored.BaseURL = %q, want %q", stored.BaseURL, "http://localhost:9090")
	}
	if stored.WSBaseURL != "ws://localhost:9090" {
		t.Fatalf("stored.WSBaseURL = %q, want %q", stored.WSBaseURL, "ws://localhost:9090")
	}
}

func TestUpsertByName_ExistingBotUpdatesURLsAndRotatesCredentials(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	ctx := context.Background()

	first, err := service.UpsertByName(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err != nil {
		t.Fatalf("first UpsertByName() error = %v", err)
	}

	second, err := service.UpsertByName(ctx, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:9090",
		WSBaseURL: "ws://localhost:9090",
		Mode:      "trade_dry",
		Username:  "ft-user-2",
		Password:  "ft-pass-2",
		WSToken:   "ws-secret-2",
	})
	if err != nil {
		t.Fatalf("second UpsertByName() error = %v", err)
	}

	if second.ID != first.ID {
		t.Fatalf("bot ID = %s, want %s", second.ID, first.ID)
	}
	if second.BaseURL != "http://localhost:9090" {
		t.Fatalf("base_url = %q, want %q", second.BaseURL, "http://localhost:9090")
	}
	if second.WSBaseURL != "ws://localhost:9090" {
		t.Fatalf("ws_base_url = %q, want %q", second.WSBaseURL, "ws://localhost:9090")
	}

	username, password, wsToken, err := service.GetDecryptedCredentials(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() error = %v", err)
	}
	if username != "ft-user-2" || password != "ft-pass-2" || wsToken != "ws-secret-2" {
		t.Fatalf("credentials = (%q, %q, %q)", username, password, wsToken)
	}

	var botCount int64
	if err := db.Table("bots").Count(&botCount).Error; err != nil {
		t.Fatalf("count bots error = %v", err)
	}
	if botCount != 1 {
		t.Fatalf("bot count = %d, want %d", botCount, 1)
	}
}

type botRecord struct {
	ID           string `gorm:"column:id"`
	Name         string `gorm:"column:name"`
	Mode         string `gorm:"column:mode"`
	BaseURL      string `gorm:"column:base_url"`
	WSBaseURL    string `gorm:"column:ws_base_url"`
	CredentialID string `gorm:"column:credential_id"`
}

func (botRecord) TableName() string { return "bots" }

type credentialRecord struct {
	ID          string `gorm:"column:id"`
	PasswordEnc []byte `gorm:"column:password_enc"`
	DEKWrapped  []byte `gorm:"column:dek_wrapped"`
	Nonce       []byte `gorm:"column:nonce"`
}

func (credentialRecord) TableName() string { return "bot_credentials" }

func openTestDB(t *testing.T, sqlLogs *bytes.Buffer) (*gorm.DB, string) {
	t.Helper()

	dsn := startPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	if sqlLogs != nil {
		db = db.Session(&gorm.Session{Logger: logger.New(log.New(sqlLogs, "", 0), logger.Config{LogLevel: logger.Info})})
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	if err := db.Exec(`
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
			mode TEXT NOT NULL CHECK (mode IN ('trade_dry','trade_live','backtest_worker')),
			base_url TEXT NOT NULL,
			ws_base_url TEXT NOT NULL,
			credential_id UUID NOT NULL REFERENCES bot_credentials(id),
			running_launch_ref TEXT,
			state TEXT NOT NULL DEFAULT 'offline' CHECK (state IN ('online','degraded','offline','auth_expired')),
			api_version TEXT,
			version TEXT,
			force_entry_on BOOLEAN NOT NULL DEFAULT false,
			freqai_enabled BOOLEAN NOT NULL DEFAULT false,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_bots_state ON bots(state);
		CREATE INDEX idx_bots_mode ON bots(mode);
	`).Error; err != nil {
		t.Fatalf("create tables error = %v", err)
	}

	return db, dsn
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

func parseJSON(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return parsed
}

func assertAPIError(t *testing.T, err error, status int, code string) {
	t.Helper()

	apiErr, ok := err.(*httpx.APIError)
	if !ok {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Status != status {
		t.Fatalf("status = %d, want %d", apiErr.Status, status)
	}
	if apiErr.Code != code {
		t.Fatalf("code = %q, want %q", apiErr.Code, code)
	}
}
