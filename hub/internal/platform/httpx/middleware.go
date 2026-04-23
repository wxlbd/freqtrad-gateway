package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/gin-gonic/gin"
)

type requestIDKey struct{}

var randomRead = rand.Read

const requestIDContextName = "request_id"

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			var err error
			requestID, err = generateRequestID()
			if err != nil {
				writeFallbackInternalJSON(c)
				c.Abort()
				return
			}
		}

		c.Header("X-Request-ID", requestID)

		ctx := context.WithValue(c.Request.Context(), requestIDKey{}, requestID)
		c.Request = c.Request.WithContext(ctx)
		c.Set(requestIDContextName, requestID)
		c.Next()
	}
}

func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	requestID, _ := ctx.Value(requestIDKey{}).(string)
	return requestID
}

func generateRequestID() (string, error) {
	var b [16]byte
	if _, err := randomRead(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
