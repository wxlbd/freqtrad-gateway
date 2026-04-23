package rbac

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func RequireRole(min Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get(ContextKeyRole)
		if !ok {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
			return
		}

		role, ok := value.(Role)
		if !ok {
			if roleString, stringOK := value.(string); stringOK {
				role = Role(roleString)
			} else {
				httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
				return
			}
		}

		if rank(role) == 0 {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"})
			return
		}
		if rank(role) < rank(min) {
			httpx.WriteError(c, &httpx.APIError{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "insufficient role"})
			return
		}

		c.Next()
	}
}
