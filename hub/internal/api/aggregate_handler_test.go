package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestAggregateOpenTrades_MergesPerBot(t *testing.T) {
	t.Parallel()

	botA := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Name: "a"}
	botB := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Name: "b"}
	router := NewRouter(testJWTSecret, &fakeBotService{listBots: []*bots.Bot{botA, botB}}, func(bot *bots.Bot) BotMonitorClient {
		switch bot.ID {
		case botA.ID:
			return &fakeMonitorClient{status: make([]bots.TradeStatus, 3)}
		case botB.ID:
			return &fakeMonitorClient{status: make([]bots.TradeStatus, 5)}
		default:
			return nil
		}
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/aggregate/open-trades", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseMap(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	if got := int(data["total"].(float64)); got != 8 {
		t.Fatalf("data.total = %d, want 8", got)
	}
	if got := len(data["by_bot"].([]any)); got != 2 {
		t.Fatalf("len(data.by_bot) = %d, want 2", got)
	}
}

func TestAggregateProfit_OneBotFail_StillReturnsOthers(t *testing.T) {
	t.Parallel()

	botA := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Name: "a"}
	botB := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Name: "b"}
	router := NewRouter(testJWTSecret, &fakeBotService{listBots: []*bots.Bot{botA, botB}}, func(bot *bots.Bot) BotMonitorClient {
		switch bot.ID {
		case botA.ID:
			return &fakeMonitorClient{profit: bots.ProfitResp{ProfitAllPercent: 5.5}}
		case botB.ID:
			return &fakeMonitorClient{profitErr: &httpx.APIError{Status: http.StatusBadGateway, Code: "UPSTREAM_ERROR", Message: "upstream request failed", Details: map[string]any{"upstream_status": 502}}}
		default:
			return nil
		}
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/aggregate/profit", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseMap(t, recorder.Body.Bytes())
	byBot := body["data"].(map[string]any)["by_bot"].([]any)
	failed := byBot[1].(map[string]any)
	errorBody := failed["error"].(map[string]any)
	if got := errorBody["code"]; got != "UPSTREAM_ERROR" {
		t.Fatalf("error.code = %v, want UPSTREAM_ERROR", got)
	}
}

func TestAggregateOpenTrades_NoBots_ReturnsZero(t *testing.T) {
	t.Parallel()

	router := NewRouter(testJWTSecret, &fakeBotService{listBots: []*bots.Bot{}}, func(*bots.Bot) BotMonitorClient { return nil })

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/aggregate/open-trades", nil)
	req.Header.Set("Authorization", "Bearer "+makeViewerJWT(t))
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseMap(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	if got := int(data["total"].(float64)); got != 0 {
		t.Fatalf("data.total = %d, want 0", got)
	}
	if got := len(data["by_bot"].([]any)); got != 0 {
		t.Fatalf("len(data.by_bot) = %d, want 0", got)
	}
}
