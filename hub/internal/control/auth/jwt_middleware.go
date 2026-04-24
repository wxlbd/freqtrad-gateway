package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

const WebSocketJWTProtocol = "hub.jwt"

func JWT(secret string) gin.HandlerFunc {
	key := []byte(secret)
	return func(c *gin.Context) {
		tokenString := bearerTokenFromRequest(c.Request)
		if tokenString == "" {
			writeUnauthenticated(c)
			return
		}
		claims := jwt.MapClaims{}
		parsed, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
			return key, nil
		})
		if err != nil || !parsed.Valid {
			writeUnauthenticated(c)
			return
		}
		role, ok := claims["role"].(string)
		if !ok || role == "" {
			writeUnauthenticated(c)
			return
		}
		if sub, ok := claims["sub"].(string); ok && sub != "" {
			c.Set("actor_id", sub)
		}
		c.Set(rbac.ContextKeyRole, role)
		c.Next()
	}
}

func bearerTokenFromRequest(r *http.Request) string {
	if token := bearerTokenFromAuthorization(r.Header.Get("Authorization")); token != "" {
		return token
	}

	if !isWebSocketUpgrade(r) {
		return ""
	}

	return bearerTokenFromSubprotocol(r.Header.Get("Sec-WebSocket-Protocol"))
}

func bearerTokenFromAuthorization(header string) string {
	value := strings.TrimSpace(header)
	if !strings.HasPrefix(value, "Bearer ") {
		return ""
	}

	return strings.TrimSpace(strings.TrimPrefix(value, "Bearer "))
}

func bearerTokenFromSubprotocol(header string) string {
	parts := strings.Split(header, ",")
	if len(parts) < 2 {
		return ""
	}

	if strings.TrimSpace(parts[0]) != WebSocketJWTProtocol {
		return ""
	}

	return strings.TrimSpace(parts[1])
}

func isWebSocketUpgrade(r *http.Request) bool {
	return headerContainsToken(r.Header.Get("Connection"), "upgrade") &&
		strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket")
}

func headerContainsToken(value string, token string) bool {
	for _, part := range strings.Split(value, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}

	return false
}

func writeUnauthenticated(c *gin.Context) {
	httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
}
