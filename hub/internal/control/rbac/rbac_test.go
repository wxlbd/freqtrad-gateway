package rbac

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestRequireRole_AllowsAtOrAbove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		role       Role
		wantStatus int
		wantCode   string
	}{
		{name: "operator allowed", role: RoleOperator, wantStatus: http.StatusOK},
		{name: "admin allowed", role: RoleAdmin, wantStatus: http.StatusOK},
		{name: "viewer forbidden", role: RoleViewer, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			router := newRoleRouter(RoleOperator, tt.role)
			req := httptest.NewRequest(http.MethodPost, "/protected", nil)

			router.ServeHTTP(recorder, req)

			if got := recorder.Code; got != tt.wantStatus {
				t.Fatalf("status = %d, want %d", got, tt.wantStatus)
			}
			if tt.wantCode != "" {
				body := parseErrorBody(t, recorder.Body.Bytes())
				if got := body.Error.Code; got != tt.wantCode {
					t.Fatalf("error.code = %q, want %q", got, tt.wantCode)
				}
			}
		})
	}
}

func TestRequireRole_NoRoleInCtx_Returns401(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.POST("/protected", RequireRole(RoleViewer), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/protected", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", got, http.StatusUnauthorized)
	}
	body := parseErrorBody(t, recorder.Body.Bytes())
	if got := body.Error.Code; got != "UNAUTHENTICATED" {
		t.Fatalf("error.code = %q, want UNAUTHENTICATED", got)
	}
}

func TestMatrix_LivePublishAdminOnly(t *testing.T) {
	t.Parallel()

	router := newRoleRouter(RoleAdmin, RoleOperator)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/protected", nil)

	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", got, http.StatusForbidden)
	}
	body := parseErrorBody(t, recorder.Body.Bytes())
	if got := body.Error.Code; got != "FORBIDDEN" {
		t.Fatalf("error.code = %q, want FORBIDDEN", got)
	}
}

type errorBody struct {
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func newRoleRouter(required Role, role Role) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.Use(func(c *gin.Context) {
		c.Set(ContextKeyRole, role)
		c.Next()
	})
	router.POST("/protected", RequireRole(required), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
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
