package bots

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestFreqtradeClientAuth_LoginReturnsParsedTokens(t *testing.T) {
	t.Parallel()

	fixture := readFixture(t, "token_login_ok.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/token/login" {
			t.Fatalf("path = %q, want /api/v1/token/login", r.URL.Path)
		}
		username, password, ok := r.BasicAuth()
		if !ok {
			t.Fatal("BasicAuth() ok = false, want true")
		}
		if username != "ft-user" || password != "ft-pass" {
			t.Fatalf("basic auth = (%q, %q), want (%q, %q)", username, password, "ft-user", "ft-pass")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewFreqtradeClient(server.URL, nil, server.Client())
	accessToken, refreshToken, expiresAt, err := client.Login(context.Background(), "ft-user", "ft-pass")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if accessToken == "" || refreshToken == "" {
		t.Fatalf("tokens = (%q, %q), want non-empty", accessToken, refreshToken)
	}
	if !expiresAt.After(time.Now()) {
		t.Fatalf("expiresAt = %s, want > now", expiresAt)
	}
}

func TestFreqtradeClientAuth_Returns401AsBotAuthExpired(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewFreqtradeClient(server.URL, nil, server.Client())
	_, _, _, err := client.Login(context.Background(), "ft-user", "ft-pass")
	if err == nil {
		t.Fatal("Login() error = nil, want error")
	}

	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Code != "BOT_AUTH_EXPIRED" {
		t.Fatalf("error.code = %q, want BOT_AUTH_EXPIRED", apiErr.Code)
	}
}

func TestFreqtradeClientAuth_UsesBearerToken(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	sessions := NewSessionStore(clock, nil, nil)
	sessions.sessions[botID] = &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer access-1" {
			t.Fatalf("Authorization = %q, want %q", got, "Bearer access-1")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := NewFreqtradeClient(server.URL, sessions, server.Client())
	var out map[string]any
	if err := client.doGet(context.Background(), botID, "/api/v1/ping", &out); err != nil {
		t.Fatalf("doGet() error = %v", err)
	}
}

func TestFreqtradeClientAuth_CtxTimeoutPropagates(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewFreqtradeClient(server.URL, nil, server.Client())
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, _, _, err := client.Login(ctx, "ft-user", "ft-pass")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context deadline exceeded", err)
	}
}

func TestFreqtradeClientAuth_DoesNotReferenceForbiddenEndpoints(t *testing.T) {
	t.Parallel()

	path := filepath.Join("freqtrade_client.go")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	for _, forbidden := range []string{"/api/v1/commands", "/api/v1/strategies", "/api/v1/available_pairs", "/api/v1/pair_history"} {
		if strings.Contains(string(content), forbidden) {
			t.Fatalf("freqtrade_client.go references forbidden endpoint %q", forbidden)
		}
	}
}

func TestFreqtradeClientMonitor_StatusReturnsParsedTrades(t *testing.T) {
	t.Parallel()

	botID, client := newAuthedClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" {
			t.Fatalf("path = %q, want /api/v1/status", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "status_ok.json"))
	})

	trades, err := client.Status(context.Background(), botID)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if len(trades) < 1 {
		t.Fatalf("len(trades) = %d, want >= 1", len(trades))
	}
	if trades[0].Pair == "" {
		t.Fatal("trades[0].Pair is empty")
	}
}

func TestFreqtradeClientMonitor_ProfitReturnsParsedFields(t *testing.T) {
	t.Parallel()

	botID, client := newAuthedClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/profit" {
			t.Fatalf("path = %q, want /api/v1/profit", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "profit_ok.json"))
	})

	profit, err := client.Profit(context.Background(), botID)
	if err != nil {
		t.Fatalf("Profit() error = %v", err)
	}
	if profit.ProfitAllCoin == 0 {
		t.Fatal("ProfitAllCoin = 0, want non-zero")
	}
}

func TestFreqtradeClientMonitor_ShowConfigContainsRunMode(t *testing.T) {
	t.Parallel()

	botID, client := newAuthedClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/show_config" {
			t.Fatalf("path = %q, want /api/v1/show_config", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "show_config_ok.json"))
	})

	config, err := client.ShowConfig(context.Background(), botID)
	if err != nil {
		t.Fatalf("ShowConfig() error = %v", err)
	}
	if config.RunMode == "" {
		t.Fatal("RunMode is empty")
	}
}

func TestFreqtradeClientMonitor_StartCallsCorrectEndpoint(t *testing.T) {
	t.Parallel()

	botID, client := newAuthedClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/start" {
			t.Fatalf("path = %q, want /api/v1/start", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"running"}`))
	})

	if err := client.Start(context.Background(), botID); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
}

func TestFreqtradeClientMonitor_UpstreamError_MapsToAPIError(t *testing.T) {
	t.Parallel()

	botID, client := newAuthedClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := client.Status(context.Background(), botID)
	if err == nil {
		t.Fatal("Status() error = nil, want error")
	}

	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Code != "UPSTREAM_ERROR" {
		t.Fatalf("error.code = %q, want UPSTREAM_ERROR", apiErr.Code)
	}
	if got := apiErr.Details["upstream_status"]; got != http.StatusInternalServerError {
		t.Fatalf("Details[upstream_status] = %v, want %d", got, http.StatusInternalServerError)
	}
}

func newAuthedClient(t *testing.T, handler http.HandlerFunc) (uuid.UUID, *FreqtradeClient) {
	t.Helper()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	sessions := NewSessionStore(clock, nil, nil)
	sessions.sessions[botID] = &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return botID, NewFreqtradeClient(server.URL, sessions, server.Client())
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "test", "fixtures", "freqtrade", name)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", path, err)
	}
	var payload any
	if err := json.Unmarshal(content, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return content
}
