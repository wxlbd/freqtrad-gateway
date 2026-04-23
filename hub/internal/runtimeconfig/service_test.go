package runtimeconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestValidate_RejectsInformativePairs(t *testing.T) {
	t.Parallel()

	err := Validate([]Patch{{Path: "informative_pairs", Value: json.RawMessage(`[]`)}})
	assertValidationError(t, err, "informative_pairs", "not_in_whitelist")
}

func TestValidate_RejectsFreqAI(t *testing.T) {
	t.Parallel()

	err := Validate([]Patch{{Path: "freqai.enabled", Value: json.RawMessage(`true`)}})
	assertValidationError(t, err, "freqai.enabled", "not_in_whitelist")
}

func TestValidate_AcceptsAllWhitelisted(t *testing.T) {
	t.Parallel()

	tests := []Patch{
		{Path: "timeframe", Value: json.RawMessage(`"5m"`)},
		{Path: "minimal_roi", Value: json.RawMessage(`{"0":0.1}`)},
		{Path: "stoploss", Value: json.RawMessage(`-0.1`)},
		{Path: "use_exit_signal", Value: json.RawMessage(`true`)},
		{Path: "exit_profit_only", Value: json.RawMessage(`false`)},
		{Path: "ignore_roi_if_entry_signal", Value: json.RawMessage(`true`)},
		{Path: "unfilledtimeout", Value: json.RawMessage(`{"entry":10}`)},
		{Path: "max_open_trades", Value: json.RawMessage(`5`)},
		{Path: "order_types", Value: json.RawMessage(`{"entry":"limit"}`)},
		{Path: "order_time_in_force", Value: json.RawMessage(`{"entry":"GTC"}`)},
		{Path: "pairlists", Value: json.RawMessage(`[{"method":"StaticPairList"}]`)},
		{Path: "exchange.pair_whitelist", Value: json.RawMessage(`["BTC/USDT"]`)},
		{Path: "exchange.pair_blacklist", Value: json.RawMessage(`["ETH/USDT"]`)},
	}

	if err := Validate(tests); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestDiff_ReturnsOnlyChangedPaths(t *testing.T) {
	t.Parallel()

	before := map[string]any{"timeframe": "5m", "stoploss": -0.1}
	after := map[string]any{"timeframe": "15m", "stoploss": -0.1}

	diff := Diff(before, after)
	if len(diff) != 1 {
		t.Fatalf("len(diff) = %d, want 1", len(diff))
	}
	if diff[0].Path != "timeframe" {
		t.Fatalf("diff[0].Path = %q, want %q", diff[0].Path, "timeframe")
	}
}

func TestHandler_Returns400WithFieldDetails(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService())
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.PUT("/api/hub/v1/bots/:id/config/runtime", handler.UpdateRuntimeConfig)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/hub/v1/bots/"+uuid.Must(uuid.NewRandom()).String()+"/config/runtime", bytes.NewBufferString(`{"patches":[{"path":"informative_pairs","value":[]}]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	body := parseRuntimeError(t, recorder.Body.Bytes())
	details := body.Error.Details
	if got := details["field"]; got != "informative_pairs" {
		t.Fatalf("details[field] = %v, want informative_pairs", got)
	}
}

func TestValidate_RejectsWrongValueType(t *testing.T) {
	t.Parallel()

	err := Validate([]Patch{{Path: "minimal_roi", Value: json.RawMessage(`"abc"`)}})
	assertValidationError(t, err, "minimal_roi", "invalid_type")
}

type runtimeErrorBody struct {
	Error struct {
		Details map[string]any `json:"details"`
	} `json:"error"`
}

func assertValidationError(t *testing.T, err error, field, reason string) {
	t.Helper()
	if err == nil {
		t.Fatal("err = nil, want error")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("error.code = %q, want VALIDATION_ERROR", apiErr.Code)
	}
	if got := apiErr.Details["field"]; got != field {
		t.Fatalf("details[field] = %v, want %q", got, field)
	}
	if got := apiErr.Details["reason"]; got != reason {
		t.Fatalf("details[reason] = %v, want %q", got, reason)
	}
}

func parseRuntimeError(t *testing.T, body []byte) runtimeErrorBody {
	t.Helper()
	var parsed runtimeErrorBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return parsed
}

func TestGetRuntimeConfig_NotConfigured_Returns503(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService())
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/bots/:id/config", handler.GetRuntimeConfig)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+uuid.Must(uuid.NewRandom()).String()+"/config", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", got, http.StatusServiceUnavailable)
	}
}

func TestReloadRuntimeConfig_NotConfigured_Returns503(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService())
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/bots/:id/config/reload", handler.ReloadRuntimeConfig)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/bots/"+uuid.Must(uuid.NewRandom()).String()+"/config/reload", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", got, http.StatusServiceUnavailable)
	}
}

func TestUpdateRuntimeConfig_InvalidBotID_Returns400(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService())
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.PUT("/api/hub/v1/bots/:id/config/runtime", handler.UpdateRuntimeConfig)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/hub/v1/bots/not-a-uuid/config/runtime", bytes.NewBufferString(`{"patches":[]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
}

// TestApplyForBot_FallsBackWhenDepsMissing 验证 ApplyForBot 在未配置
// 完整依赖时回退为纯 Validate+Diff 逻辑，不会崩溃。
func TestApplyForBot_FallsBackWhenDepsMissing(t *testing.T) {
	t.Parallel()

	service := NewService()
	diff, configRef, err := service.ApplyForBot(context.Background(), uuid.Must(uuid.NewRandom()), []Patch{
		{Path: "timeframe", Value: json.RawMessage(`"15m"`)},
	})
	if err != nil {
		t.Fatalf("ApplyForBot() error = %v", err)
	}
	if len(diff) != 1 || diff[0].Path != "timeframe" {
		t.Fatalf("diff = %+v, want one entry for timeframe", diff)
	}
	if configRef == "" {
		t.Fatalf("configRef = %q, want non-empty", configRef)
	}
}

// TestApplyForBot_ValidationErrorShortCircuits 验证 ApplyForBot 在 patches
// 包含非白名单字段时，会在调用 fetcher 之前直接返回 VALIDATION_ERROR。
func TestApplyForBot_ValidationErrorShortCircuits(t *testing.T) {
	t.Parallel()

	var fetcherCalls int
	fetcher := func(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
		fetcherCalls++
		return map[string]any{}, nil
	}
	reloader := func(ctx context.Context, botID uuid.UUID) error { return nil }
	// 用 nil db/store 即可——在 Validate 失败前不会走到持久化分支
	service := NewRuntimeService(nil, nil, fetcher, reloader)

	_, _, err := service.ApplyForBot(context.Background(), uuid.Must(uuid.NewRandom()), []Patch{
		{Path: "informative_pairs", Value: json.RawMessage(`[]`)},
	})
	assertValidationError(t, err, "informative_pairs", "not_in_whitelist")
	if fetcherCalls != 0 {
		t.Fatalf("fetcher calls = %d, want 0", fetcherCalls)
	}
}
