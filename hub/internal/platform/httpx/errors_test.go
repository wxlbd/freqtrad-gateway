package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type errorEnvelope struct {
	Error struct {
		Code      string         `json:"code"`
		Message   string         `json:"message"`
		Details   map[string]any `json:"details"`
		RequestID string         `json:"request_id"`
	} `json:"error"`
}

func TestWriteError_APIError_UsesCodeAndStatus(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")
	requestCtx := context.WithValue(ctx.Request.Context(), requestIDKey{}, "req-123")
	ctx.Request = ctx.Request.WithContext(requestCtx)

	WriteError(ctx, &APIError{
		Status:  http.StatusBadRequest,
		Code:    "BAD_REQUEST",
		Message: "invalid input",
		Details: map[string]any{"field": "name"},
	})

	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}
	if got := recorder.Header().Get("X-Request-ID"); got != "req-123" {
		t.Fatalf("X-Request-ID = %q, want %q", got, "req-123")
	}

	var body errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "BAD_REQUEST" {
		t.Fatalf("error.code = %q, want %q", body.Error.Code, "BAD_REQUEST")
	}
	if body.Error.Message != "invalid input" {
		t.Fatalf("error.message = %q, want %q", body.Error.Message, "invalid input")
	}
	if body.Error.RequestID != "req-123" {
		t.Fatalf("error.request_id = %q, want %q", body.Error.RequestID, "req-123")
	}
	if got := body.Error.Details["field"]; got != "name" {
		t.Fatalf("error.details[field] = %v, want %q", got, "name")
	}
}

func TestWriteError_Unknown_IsInternal(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")

	WriteError(ctx, errors.New("database exploded"))

	if got := recorder.Code; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", got, http.StatusInternalServerError)
	}
	var body errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf("error.code = %q, want %q", body.Error.Code, "INTERNAL_ERROR")
	}
	if body.Error.Message != "internal server error" {
		t.Fatalf("error.message = %q, want %q", body.Error.Message, "internal server error")
	}
	if body.Error.Details != nil {
		t.Fatalf("error.details = %v, want nil", body.Error.Details)
	}
	if len(recorder.Body.Bytes()) == 0 {
		t.Fatal("response body is empty")
	}
	if body.Error.Message == "database exploded" {
		t.Fatalf("body leaked internal message: %q", recorder.Body.String())
	}
}

func TestWriteError_WrappedAPIError_UsesCodeAndStatus(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")

	WriteError(ctx, errors.Join(&APIError{
		Status:  http.StatusConflict,
		Code:    "CONFLICT",
		Message: "duplicate value",
	}, errors.New("context")))

	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}

	var body errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "CONFLICT" {
		t.Fatalf("error.code = %q, want %q", body.Error.Code, "CONFLICT")
	}
	if body.Error.Message != "duplicate value" {
		t.Fatalf("error.message = %q, want %q", body.Error.Message, "duplicate value")
	}
}

func TestWriteError_TypedNilAPIError_IsInternal(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")

	var apiErr *APIError
	WriteError(ctx, apiErr)

	if got := recorder.Code; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", got, http.StatusInternalServerError)
	}

	var body errorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf("error.code = %q, want %q", body.Error.Code, "INTERNAL_ERROR")
	}
}

func TestWriteError_InvalidStatus_FallsBackToInternalServerError(t *testing.T) {
	tests := []struct {
		name   string
		status int
	}{
		{name: "zero status", status: 0},
		{name: "success status", status: http.StatusNoContent},
		{name: "redirect status", status: http.StatusNotModified},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, recorder := newTestContext(http.MethodGet, "/")

			WriteError(ctx, &APIError{
				Status:  tt.status,
				Code:    "BAD_STATUS",
				Message: "invalid status",
			})

			if got := recorder.Code; got != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", got, http.StatusInternalServerError)
			}

			var body errorEnvelope
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if body.Error.Code != "BAD_STATUS" {
				t.Fatalf("error.code = %q, want %q", body.Error.Code, "BAD_STATUS")
			}
			if body.Error.Message != "invalid status" {
				t.Fatalf("error.message = %q, want %q", body.Error.Message, "invalid status")
			}
		})
	}
}

func TestWriteJSON_EncodeFailure_UsesInternalError(t *testing.T) {
	ctx, recorder := newTestContext(http.MethodGet, "/")

	WriteJSON(ctx, http.StatusCreated, map[string]any{
		"bad": make(chan int),
	})

	if got := recorder.Code; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", got, http.StatusInternalServerError)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}
	if recorder.Body.String() == "" {
		t.Fatal("response body is empty")
	}
}

func TestRequestIDMiddleware_SetsHeaderAndContext(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)
	gin.SetMode(gin.TestMode)

	var gotRequestID string
	var gotGinRequestID string
	engine := gin.New()
	engine.Use(RequestIDMiddleware())
	engine.GET("/", func(c *gin.Context) {
		gotRequestID = RequestIDFromContext(c.Request.Context())
		value, ok := c.Get("request_id")
		if !ok {
			t.Fatal("request_id not set in gin context")
		}
		gotGinRequestID, _ = value.(string)
		c.Status(http.StatusNoContent)
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	engine.ServeHTTP(recorder, req)

	if got := recorder.Header().Get("X-Request-ID"); got == "" {
		t.Fatal("X-Request-ID header is empty")
	} else if got != gotRequestID {
		t.Fatalf("header request id = %q, context request id = %q", got, gotRequestID)
	}
	if gotGinRequestID != gotRequestID {
		t.Fatalf("gin context request id = %q, request context request id = %q", gotGinRequestID, gotRequestID)
	}
	if gotRequestID == "" {
		t.Fatal("request id in context is empty")
	}
}

func TestRequestIDMiddleware_GenerateFailure_UsesInternalError(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)
	gin.SetMode(gin.TestMode)

	oldRandomRead := randomRead
	randomRead = func([]byte) (int, error) {
		return 0, errors.New("entropy unavailable")
	}
	defer func() {
		randomRead = oldRandomRead
	}()

	engine := gin.New()
	engine.Use(RequestIDMiddleware())
	engine.GET("/", func(c *gin.Context) {
		t.Fatal("next handler should not be called")
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	engine.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", got, http.StatusInternalServerError)
	}
	if got := recorder.Header().Get("X-Request-ID"); got != "" {
		t.Fatalf("X-Request-ID = %q, want empty", got)
	}
}

func newTestContext(method, target string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, nil)
	return ctx, recorder
}
