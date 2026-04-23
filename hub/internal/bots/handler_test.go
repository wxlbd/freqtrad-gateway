//go:build integration

package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/control/audit"
	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestGetBot_Returns200WithoutCredentials(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+bot.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseBotHandlerBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	for _, key := range []string{"id", "name", "mode", "state"} {
		if _, ok := data[key]; !ok {
			t.Fatalf("missing key %q in response: %v", key, data)
		}
	}
	for _, forbidden := range []string{"credential_id", "base_url", "password"} {
		if _, ok := data[forbidden]; ok {
			t.Fatalf("response leaked %q: %v", forbidden, data)
		}
	}
}

func TestPatchBot_UpdatesName(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/hub/v1/bots/"+bot.ID.String(), bytes.NewBufferString(`{"name":"new-name"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("patch status = %d, want %d", got, http.StatusOK)
	}

	recorder = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+bot.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("get status = %d, want %d", got, http.StatusOK)
	}
	body := parseBotHandlerBody(t, recorder.Body.Bytes())
	if got := body["data"].(map[string]any)["name"]; got != "new-name" {
		t.Fatalf("data.name = %v, want new-name", got)
	}
}

func TestPatchBot_RejectsUnknownField(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/hub/v1/bots/"+bot.ID.String(), bytes.NewBufferString(`{"mode":"trade_live"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	body := parseBotHandlerBody(t, recorder.Body.Bytes())
	if got := body["error"].(map[string]any)["code"]; got != "VALIDATION_ERROR" {
		t.Fatalf("error.code = %v, want VALIDATION_ERROR", got)
	}
}

func TestDeleteBot_WithActiveDeployment_Returns409(t *testing.T) {
	t.Parallel()

	db, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	if err := db.Exec(`UPDATE bots SET running_launch_ref = ? WHERE id = ?`, "manifest-1", bot.ID).Error; err != nil {
		t.Fatalf("seed running_launch_ref error = %v", err)
	}

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/hub/v1/bots/"+bot.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
	body := parseBotHandlerBody(t, recorder.Body.Bytes())
	if got := body["error"].(map[string]any)["code"]; got != "BOT_HAS_ACTIVE_DEPLOYMENTS" {
		t.Fatalf("error.code = %v, want BOT_HAS_ACTIVE_DEPLOYMENTS", got)
	}
}

func TestDeleteBot_WritesAudit(t *testing.T) {
	t.Parallel()

	db, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/hub/v1/bots/"+bot.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
	}
	var count int64
	if err := db.Table("audit_logs").Where("action = ?", "bot.delete").Count(&count).Error; err != nil {
		t.Fatalf("count audit_logs error = %v", err)
	}
	if count != 1 {
		t.Fatalf("audit_logs rows = %d, want 1", count)
	}
}

func TestActionStart_ProxiesToUpstream(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	var calledPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   server.URL,
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	preloadActionSession(handler, bot.ID)

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/bots/"+bot.ID.String()+"/actions/start", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", got, http.StatusNoContent)
	}
	if calledPath != "/api/v1/start" {
		t.Fatalf("calledPath = %q, want /api/v1/start", calledPath)
	}
}

func TestActionUnknown_Returns400(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   "http://localhost:8080",
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/bots/"+bot.ID.String()+"/actions/fly", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	body := parseBotHandlerBody(t, recorder.Body.Bytes())
	if got := body["error"].(map[string]any)["code"]; got != "UNKNOWN_ACTION" {
		t.Fatalf("error.code = %v, want UNKNOWN_ACTION", got)
	}
}

func TestCandles_ProxiesParams(t *testing.T) {
	t.Parallel()

	_, service, handler := newBotHandlerFixture(t)
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"pair":"BTC/USDT","timeframe":"5m","candles":[]}`))
	}))
	defer server.Close()

	bot := registerBotForHandlerTests(t, service, RegisterInput{
		Name:      "dryrun-a",
		BaseURL:   server.URL,
		WSBaseURL: "ws://localhost:8080",
		Mode:      "trade_dry",
		Username:  "ft-user",
		Password:  "ft-pass",
		WSToken:   "ws-secret",
	})
	preloadActionSession(handler, bot.ID)

	router := newBotProtectedRouter(handler)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+bot.ID.String()+"/candles?pair=BTC/USDT&timeframe=5m&limit=100", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		t.Fatalf("ParseQuery() error = %v", err)
	}
	if values.Get("pair") != "BTC/USDT" || values.Get("timeframe") != "5m" || values.Get("limit") != "100" {
		t.Fatalf("query = %q, want pair/timeframe/limit preserved", query)
	}
}

func newBotHandlerFixture(t *testing.T) (*gorm.DB, *Service, *Handler) {
	t.Helper()

	db, _ := openTestDB(t, nil)
	if err := db.Exec(`
		CREATE TABLE audit_logs (
			id UUID PRIMARY KEY,
			actor_id UUID,
			action TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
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
		t.Fatalf("create audit_logs error = %v", err)
	}

	service := NewService(NewRepository(db), testMasterKey)
	handler := NewHandler(service)
	handler.SetAuditService(audit.NewService(db, nil, platformclock.RealClock{}))
	return db, service, handler
}

func newBotProtectedRouter(handler *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware(), func(c *gin.Context) {
		c.Set("actor_id", uuid.Must(uuid.NewRandom()).String())
		c.Next()
	})
	group := router.Group("/api/hub/v1/bots")
	handler.RegisterProtectedRoutes(group)
	return router
}

func registerBotForHandlerTests(t *testing.T, service *Service, in RegisterInput) *Bot {
	t.Helper()

	bot, err := service.Register(context.Background(), in)
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return bot
}

func preloadActionSession(handler *Handler, botID uuid.UUID) {
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	sessions := NewSessionStore(clock, nil, nil)
	sessions.sessions[botID] = &Session{
		AccessToken:  "access-1",
		RefreshToken: "refresh-1",
		ExpiresAt:    clock.Now().Add(15 * time.Minute),
		RefreshedAt:  clock.Now(),
	}
	handler.SetActionClientFactory(func(bot *Bot) ActionClient {
		return NewFreqtradeClient(bot.BaseURL, sessions, http.DefaultClient)
	})
}

func parseBotHandlerBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
