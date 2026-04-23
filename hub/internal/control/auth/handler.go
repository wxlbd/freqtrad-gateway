package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/login", h.Login)
	group.POST("/refresh", h.Refresh)
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	if strings.TrimSpace(req.Username) == "" || req.Password == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "username and password are required"})
		return
	}

	accessToken, refreshToken, err := h.service.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	claims, err := h.service.parseToken(accessToken)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	httpx.WriteJSON(c, http.StatusOK, gin.H{
		"data": gin.H{
			"access_token":  accessToken,
			"refresh_token": refreshToken,
			"expires_in":    int(accessTokenTTL.Seconds()),
			"role":          claims.Role,
		},
	})
}

func (h *Handler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	if strings.TrimSpace(req.RefreshToken) == "" {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "refresh_token is required"})
		return
	}

	accessToken, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}

	httpx.WriteJSON(c, http.StatusOK, gin.H{
		"data": gin.H{
			"access_token": accessToken,
			"expires_in":   int(accessTokenTTL.Seconds()),
		},
	})
}
