package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func JWT(secret string) gin.HandlerFunc {
	key := []byte(secret)
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
			return
		}
		tokenString := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims := jwt.MapClaims{}
		parsed, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
			return key, nil
		})
		if err != nil || !parsed.Valid {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
			return
		}
		role, ok := claims["role"].(string)
		if !ok || role == "" {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
			return
		}
		if sub, ok := claims["sub"].(string); ok && sub != "" {
			c.Set("actor_id", sub)
		}
		c.Set(rbac.ContextKeyRole, role)
		c.Next()
	}
}
