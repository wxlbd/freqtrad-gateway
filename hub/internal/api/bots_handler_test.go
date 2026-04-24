package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func TestBots_ListBots_Returns200WithFields(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	router := NewRouter(testJWTSecret, &fakeBotService{
		listBots: []*bots.Bot{{
			ID:            botID,
			Name:          "dryrun-a",
			Mode:          "trade_dry",
			State:         "offline",
			Version:       "2026.3",
			APIVersion:    "2.47",
			ForceEntryOn:  false,
			FreqAIEnabled: false,
			BaseURL:       "http://secret",
			WSBaseURL:     "ws://secret",
		}},
	}, func(*bots.Bot) BotMonitorClient {
		return nil
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseMap(t, recorder.Body.Bytes())
	items := body["data"].([]any)
	first := items[0].(map[string]any)
	for _, field := range []string{"id", "name", "mode", "state"} {
		if _, ok := first[field]; !ok {
			t.Fatalf("field %q missing from response: %v", field, first)
		}
	}
	for _, forbidden := range []string{"credential_id", "base_url"} {
		if _, ok := first[forbidden]; ok {
			t.Fatalf("forbidden field %q present in response: %v", forbidden, first)
		}
	}
}

func TestBots_ListBots_UsesUpstreamVersionAsRuntimeState(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	router := NewRouter(testJWTSecret, &fakeBotService{
		listBots: []*bots.Bot{{
			ID:         botID,
			Name:       "compose-bot",
			Mode:       "trade_dry",
			State:      "offline",
			Version:    "",
			APIVersion: "",
		}},
	}, func(*bots.Bot) BotMonitorClient {
		return &fakeMonitorClient{
			version: bots.VersionResp{
				Version:    "2026.3",
				APIVersion: "2.47",
			},
		}
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseMap(t, recorder.Body.Bytes())
	items := body["data"].([]any)
	first := items[0].(map[string]any)
	if got := first["state"]; got != "online" {
		t.Fatalf("state = %v, want online", got)
	}
	if got := first["version"]; got != "2026.3" {
		t.Fatalf("version = %v, want 2026.3", got)
	}
	if got := first["api_version"]; got != "2.47" {
		t.Fatalf("api_version = %v, want 2.47", got)
	}
}

func TestBots_GetBotStatus_Unauthenticated_Returns401(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	router := NewRouter(testJWTSecret, &fakeBotService{getBot: &bots.Bot{ID: botID}}, func(*bots.Bot) BotMonitorClient {
		return &fakeMonitorClient{}
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+botID.String()+"/status", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", got, http.StatusUnauthorized)
	}
	body := parseMap(t, recorder.Body.Bytes())
	errorBody := body["error"].(map[string]any)
	if got := errorBody["code"]; got != "UNAUTHENTICATED" {
		t.Fatalf("error.code = %v, want UNAUTHENTICATED", got)
	}
}

func TestBots_GetBotStatus_UpstreamDown_MapsToUpstreamError(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	router := NewRouter(testJWTSecret, &fakeBotService{getBot: &bots.Bot{ID: botID}}, func(*bots.Bot) BotMonitorClient {
		return &fakeMonitorClient{statusErr: &httpx.APIError{Status: http.StatusBadGateway, Code: "UPSTREAM_ERROR", Message: "upstream request failed", Details: map[string]any{"upstream_status": 502}}}
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+botID.String()+"/status", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", got, http.StatusBadGateway)
	}
	body := parseMap(t, recorder.Body.Bytes())
	errorBody := body["error"].(map[string]any)
	if got := errorBody["code"]; got != "UPSTREAM_ERROR" {
		t.Fatalf("error.code = %v, want UPSTREAM_ERROR", got)
	}
	details := errorBody["details"].(map[string]any)
	if _, ok := details["upstream_status"]; !ok {
		t.Fatalf("details.upstream_status missing: %v", details)
	}
}

type fakeBotService struct {
	listBots []*bots.Bot
	getBot   *bots.Bot
	getErr   error
}

func (f *fakeBotService) List(_ context.Context) ([]*bots.Bot, error) { return f.listBots, nil }
func (f *fakeBotService) Get(_ context.Context, _ uuid.UUID) (*bots.Bot, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.getBot, nil
}

type fakeMonitorClient struct {
	status    []bots.TradeStatus
	statusErr error
	version   bots.VersionResp
	versionErr error
	count     bots.CountResp
	countErr  error
	profit    bots.ProfitResp
	profitErr error
	locks     bots.LocksResp
	locksErr  error
}

func (f *fakeMonitorClient) Status(_ context.Context, _ uuid.UUID) ([]bots.TradeStatus, error) {
	return f.status, f.statusErr
}
func (f *fakeMonitorClient) Version(_ context.Context, _ uuid.UUID) (bots.VersionResp, error) {
	return f.version, f.versionErr
}
func (f *fakeMonitorClient) Count(_ context.Context, _ uuid.UUID) (bots.CountResp, error) {
	return f.count, f.countErr
}
func (f *fakeMonitorClient) Profit(_ context.Context, _ uuid.UUID) (bots.ProfitResp, error) {
	return f.profit, f.profitErr
}
func (f *fakeMonitorClient) Locks(_ context.Context, _ uuid.UUID) (bots.LocksResp, error) {
	return f.locks, f.locksErr
}

func makeViewerJWT(t *testing.T) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  uuid.Must(uuid.NewRandom()).String(),
		"role": "viewer",
		"typ":  "access",
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	return token
}

func parseMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return parsed
}
