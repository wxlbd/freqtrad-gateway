package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
	RequestID string         `json:"request_id"`
}

type APIError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	return e.Code + ": " + e.Message
}

func WriteError(c *gin.Context, err error) {
	requestID := requestIDFromGinContext(c)
	if requestID != "" {
		c.Header("X-Request-ID", requestID)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr == nil {
		WriteJSON(c, http.StatusInternalServerError, ErrorBody{
			Error: ErrorDetail{
				Code:      "INTERNAL_ERROR",
				Message:   "internal server error",
				RequestID: requestID,
			},
		})
		c.Abort()
		return
	}

	WriteJSON(c, sanitizeStatus(apiErr.Status), ErrorBody{
		Error: ErrorDetail{
			Code:      apiErr.Code,
			Message:   apiErr.Message,
			Details:   apiErr.Details,
			RequestID: requestID,
		},
	})
	c.Abort()
}

func WriteJSON(c *gin.Context, status int, v any) {
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(v); err != nil {
		writeFallbackInternalJSON(c)
		return
	}

	c.Data(status, "application/json", body.Bytes())
}

func sanitizeStatus(status int) int {
	if status < 400 || status > 599 {
		return http.StatusInternalServerError
	}
	return status
}

func writeFallbackInternalJSON(c *gin.Context) {
	requestID := requestIDFromGinContext(c)
	if requestID != "" {
		c.Header("X-Request-ID", requestID)
	}

	fallback, _ := json.Marshal(ErrorBody{
		Error: ErrorDetail{
			Code:      "INTERNAL_ERROR",
			Message:   "internal server error",
			RequestID: requestID,
		},
	})

	c.Data(http.StatusInternalServerError, "application/json", append(fallback, '\n'))
}

func requestIDFromGinContext(c *gin.Context) string {
	if c == nil || c.Request == nil {
		return ""
	}
	return RequestIDFromContext(c.Request.Context())
}
