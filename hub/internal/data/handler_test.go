//go:build integration

package data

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

func TestDataSnapshotHandler_CreateReturns201(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	service := NewService(db, store, nil)
	handler := NewDataHandler(service)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/api/hub/v1/data-snapshots", handler.Create)

	pairlistID := seedPairlistSnapshot(t, db)
	body := bytes.NewBufferString(`{"exchange":"binance","trading_mode":"spot","candle_types":["spot"],"timeframes":["5m"],"timerange":"20240101-20240401","datadir_ref":"data/demo","pairlist_snapshot_id":"` + pairlistID.String() + `","strategy_startup_candles":200}`)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/data-snapshots", body)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusCreated {
		t.Fatalf("status = %d, want %d", got, http.StatusCreated)
	}
	response := parseJSONBody(t, recorder.Body.Bytes())
	data := response["data"].(map[string]any)
	if got := data["status"]; got != "pending" {
		t.Fatalf("data.status = %v, want pending", got)
	}
	for _, field := range []string{"exchange", "trading_mode", "timeframes", "candle_types", "timerange", "startup_buffer_candles", "datadir_ref", "created_at"} {
		if _, ok := data[field]; !ok {
			t.Fatalf("data.%s missing in response: %v", field, data)
		}
	}
}

func TestDataSnapshotHandler_ListFilterByStatus(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	service := NewService(db, store, nil)
	handler := NewDataHandler(service)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/data-snapshots", handler.List)

	pairlistID := seedPairlistSnapshot(t, db)
	readyA := mustCreateSnapshot(t, service, pairlistID)
	readyB := mustCreateSnapshot(t, service, pairlistID)
	pending := mustCreateSnapshot(t, service, pairlistID)
	_ = pending
	if err := service.UpdateSnapshotStatus(context.Background(), readyA.ID, "preparing"); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if err := service.UpdateSnapshotStatus(context.Background(), readyA.ID, "ready"); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if err := service.UpdateSnapshotStatus(context.Background(), readyB.ID, "preparing"); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if err := service.UpdateSnapshotStatus(context.Background(), readyB.ID, "ready"); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/data-snapshots?status=ready", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	response := parseJSONBody(t, recorder.Body.Bytes())
	items := response["data"].([]any)
	if len(items) != 2 {
		t.Fatalf("len(data) = %d, want 2", len(items))
	}
}

func TestDataSnapshotHandler_GetNotFound_Returns404(t *testing.T) {
	t.Parallel()

	db, store := newPairlistDeps(t)
	ensureDataSnapshotsTable(t, db)
	handler := NewDataHandler(NewService(db, store, nil))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/data-snapshots/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/data-snapshots/"+uuid.Must(uuid.NewRandom()).String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", got, http.StatusNotFound)
	}
	response := parseJSONBody(t, recorder.Body.Bytes())
	errorBody := response["error"].(map[string]any)
	if got := errorBody["code"]; got != "NOT_FOUND" {
		t.Fatalf("error.code = %v, want NOT_FOUND", got)
	}
}

func mustCreateSnapshot(t *testing.T, service *Service, pairlistID uuid.UUID) *DataSnapshot {
	t.Helper()
	snapshot, err := service.CreateSnapshot(context.Background(), CreateSnapshotInput{Exchange: "binance", TradingMode: "spot", CandleTypes: []string{"spot"}, Timeframes: []string{"5m"}, Timerange: "20240101-20240401", DatadirRef: "data/demo", PairlistSnapshotID: pairlistID, StrategyStartupCandles: 200})
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}
	return snapshot
}

func parseJSONBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
