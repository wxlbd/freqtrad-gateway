package runtimeconfig

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

type updateRuntimeConfigRequest struct {
	Patches []Patch `json:"patches"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes 挂载设计 §6.3 中「运行参数」子域的三条端点：
//
//	GET    /:id/config          读当前生效配置
//	POST   /:id/config/reload   主动触发 reload-config
//	PUT    /:id/config/runtime  白名单字段编辑 + 快照 + reload
func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/:id/config", h.GetRuntimeConfig)
	group.POST("/:id/config/reload", h.ReloadRuntimeConfig)
	group.PUT("/:id/config/runtime", h.UpdateRuntimeConfig)
}

func (h *Handler) UpdateRuntimeConfig(c *gin.Context) {
	botID, ok := parseHandlerBotID(c)
	if !ok {
		return
	}
	var req updateRuntimeConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	diff, configRef, err := h.service.ApplyForBot(c.Request.Context(), botID, req.Patches)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": gin.H{"diff": diff, "config_ref": configRef}})
}

func (h *Handler) GetRuntimeConfig(c *gin.Context) {
	botID, ok := parseHandlerBotID(c)
	if !ok {
		return
	}
	config, err := h.service.GetRuntimeConfig(c.Request.Context(), botID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": config})
}

func (h *Handler) ReloadRuntimeConfig(c *gin.Context) {
	botID, ok := parseHandlerBotID(c)
	if !ok {
		return
	}
	if err := h.service.ReloadRuntimeConfig(c.Request.Context(), botID); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func parseHandlerBotID(c *gin.Context) (uuid.UUID, bool) {
	botID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid bot id"})
		return uuid.Nil, false
	}
	return botID, true
}
