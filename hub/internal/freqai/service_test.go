package freqai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestDetect_EnabledTrue_ReturnsCapability(t *testing.T) {
	t.Parallel()

	service := NewService(func(context.Context, uuid.UUID) (map[string]any, error) {
		return map[string]any{"freqai": map[string]any{"enabled": true, "live_retrain_hours": 24, "identifier": "btc-1", "target_columns": []any{"&s-up"}, "feature_columns": []any{"%-rsi"}}}, nil
	})
	capability, err := service.Detect(nil, uuid.Must(uuid.NewRandom()))
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if !capability.Enabled || capability.LiveRetrainHours != 24 || capability.Identifier != "btc-1" {
		t.Fatalf("capability = %+v", capability)
	}
	if len(capability.TargetColumns) != 1 || capability.TargetColumns[0] != "&s-up" {
		t.Fatalf("TargetColumns = %+v", capability.TargetColumns)
	}
}

func TestDetect_EnabledFalse_ReturnsDisabledCapability(t *testing.T) {
	t.Parallel()

	service := NewService(func(context.Context, uuid.UUID) (map[string]any, error) {
		return map[string]any{"freqai": map[string]any{"enabled": false}}, nil
	})
	capability, err := service.Detect(nil, uuid.Must(uuid.NewRandom()))
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if capability.Enabled {
		t.Fatalf("capability.Enabled = true, want false")
	}
}

func TestHandlerSummary_Disabled_Returns409(t *testing.T) {
	t.Parallel()

	handler := NewHandler(NewService(func(context.Context, uuid.UUID) (map[string]any, error) {
		return map[string]any{"freqai": map[string]any{"enabled": false}}, nil
	}))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/bots/:id/freqai/summary", handler.Summary)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+uuid.Must(uuid.NewRandom()).String()+"/freqai/summary", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"code":"FEATURE_NOT_ENABLED"`) || !strings.Contains(body, `"request_id":"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestHandlerSummary_Enabled_OmitsFeatureColumns(t *testing.T) {
	t.Parallel()

	handler := NewHandler(NewService(func(context.Context, uuid.UUID) (map[string]any, error) {
		return map[string]any{"freqai": map[string]any{"enabled": true, "live_retrain_hours": 24, "identifier": "btc-1", "target_columns": []any{"&s-up"}, "feature_columns": []any{"%-rsi"}}}, nil
	}))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/bots/:id/freqai/summary", handler.Summary)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/bots/"+uuid.Must(uuid.NewRandom()).String()+"/freqai/summary", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := recorder.Body.String()
	if strings.Contains(body, `"%-rsi"`) {
		t.Fatalf("body leaked feature columns: %s", body)
	}
	var parsed map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	data := parsed["data"].(map[string]any)
	targets := data["target_columns"].([]any)
	if len(targets) != 1 || targets[0] != "&s-up" {
		t.Fatalf("target_columns = %v, want [&s-up]", targets)
	}
}
