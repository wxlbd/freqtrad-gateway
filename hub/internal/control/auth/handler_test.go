//go:build integration

package auth

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestLogin_EmptyUsername_Returns400(t *testing.T) {
	t.Parallel()

	router := newAuthRouter(t)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/auth/login", bytes.NewBufferString(`{"username":"","password":"secret-123"}`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}

	body := parseErrorBody(t, recorder.Body.Bytes())
	if got := body.Error.Code; got != "VALIDATION_ERROR" {
		t.Fatalf("error.code = %q, want VALIDATION_ERROR", got)
	}
}

func TestLogin_WrongPassword_Returns401(t *testing.T) {
	t.Parallel()

	router := newAuthRouter(t)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/auth/login", bytes.NewBufferString(`{"username":"alice","password":"wrong-password"}`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", got, http.StatusUnauthorized)
	}

	body := parseErrorBody(t, recorder.Body.Bytes())
	if got := body.Error.Code; got != "INVALID_CREDENTIALS" {
		t.Fatalf("error.code = %q, want INVALID_CREDENTIALS", got)
	}
}

type errorBody struct {
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func newAuthRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db := openTestDB(t)
	seedUser(t, db, "alice", "secret-123", "admin")
	service := NewService(NewRepository(db), testJWTSecret, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	handler := NewHandler(service)

	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	handler.RegisterRoutes(router.Group("/api/hub/v1/auth"))
	return router
}

func parseErrorBody(t *testing.T, body []byte) errorBody {
	t.Helper()

	var parsed errorBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return parsed
}
