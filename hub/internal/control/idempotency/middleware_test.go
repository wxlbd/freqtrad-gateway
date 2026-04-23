//go:build integration

package idempotency

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestMiddleware_MissingKey_Returns409(t *testing.T) {
	t.Parallel()

	router, _ := newTestRouter(t)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/resource", bytes.NewBufferString(`{"name":"demo"}`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
	body := parseErrorBody(t, recorder.Body.Bytes())
	if got := body.Error.Code; got != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("error.code = %q, want IDEMPOTENCY_KEY_REQUIRED", got)
	}
}

func TestMiddleware_SameKey_SameHash_ReturnsCachedBody(t *testing.T) {
	t.Parallel()

	router, calls := newTestRouter(t)
	body := []byte(`{"name":"demo"}`)

	first := performRequest(router, body, "same-key")
	second := performRequest(router, body, "same-key")

	if got := first.Code; got != http.StatusCreated {
		t.Fatalf("first status = %d, want %d", got, http.StatusCreated)
	}
	if got := second.Code; got != http.StatusCreated {
		t.Fatalf("second status = %d, want %d", got, http.StatusCreated)
	}
	if !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Fatalf("cached body = %q, want %q", second.Body.String(), first.Body.String())
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler calls = %d, want 1", got)
	}
}

func TestMiddleware_SameKey_DiffHash_Returns409(t *testing.T) {
	t.Parallel()

	router, _ := newTestRouter(t)
	_ = performRequest(router, []byte(`{"name":"demo"}`), "same-key")
	second := performRequest(router, []byte(`{"name":"other"}`), "same-key")

	if got := second.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
	body := parseErrorBody(t, second.Body.Bytes())
	if got := body.Error.Code; got != "IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD" {
		t.Fatalf("error.code = %q, want IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD", got)
	}
}

type errorBody struct {
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func newTestRouter(t *testing.T) (*gin.Engine, *atomic.Int32) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db := openTestDB(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	store := NewStore(db, clock)
	var calls atomic.Int32

	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/resource", Middleware(store, true), func(c *gin.Context) {
		count := calls.Add(1)
		httpx.WriteJSON(c, http.StatusCreated, gin.H{"data": gin.H{"call_count": count}})
	})

	return router, &calls
}

func performRequest(router *gin.Engine, body []byte, key string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/resource", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	router.ServeHTTP(recorder, req)
	return recorder
}

func parseErrorBody(t *testing.T, body []byte) errorBody {
	t.Helper()

	var parsed errorBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return parsed
}

func assertStoredRecord(t *testing.T, store *Store, scope, key string) *Record {
	t.Helper()
	record, err := store.Get(context.Background(), scope, key)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if record == nil {
		t.Fatal("record = nil")
	}
	return record
}
