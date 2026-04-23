package idempotency

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func Middleware(store *Store, required bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if key == "" {
			if required {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "idempotency key is required"})
			}
			return
		}

		bodyBytes, err := io.ReadAll(c.Request.Body)
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))

		scope := requestScope(c)
		requestHash := computeRequestHash(c.Request.Method, c.Request.URL.Path, bodyBytes)

		record, err := store.Get(c.Request.Context(), scope, key)
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		if record != nil {
			if !bytes.Equal(record.RequestHash, requestHash) {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusConflict, Code: "IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD", Message: "idempotency key reused with different payload"})
				return
			}
			c.Data(record.ResponseStatus, "application/json", record.ResponseBody)
			c.Abort()
			return
		}

		writer := &captureWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()

		if err := store.Save(c.Request.Context(), Record{
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    requestHash,
			ResponseStatus: writer.Status(),
			ResponseBody:   writer.body.Bytes(),
		}); err != nil {
			httpx.WriteError(c, err)
		}
	}
}

type captureWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *captureWriter) Write(data []byte) (int, error) {
	_, _ = w.body.Write(data)
	return w.ResponseWriter.Write(data)
}

func (w *captureWriter) WriteString(value string) (int, error) {
	_, _ = w.body.WriteString(value)
	return w.ResponseWriter.WriteString(value)
}

func requestScope(c *gin.Context) string {
	path := c.FullPath()
	if path == "" {
		path = c.Request.URL.Path
	}
	return c.Request.Method + ":" + path
}

func computeRequestHash(method, path string, body []byte) []byte {
	canonicalBody := canonicalJSON(body)
	payload := method + "\n" + path + "\n" + string(canonicalBody)
	sum := sha256.Sum256([]byte(payload))
	return sum[:]
}

func canonicalJSON(body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return []byte("null")
	}

	var value any
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return trimmed
	}

	canonicalBody, err := json.Marshal(value)
	if err != nil {
		return trimmed
	}
	return canonicalBody
}
