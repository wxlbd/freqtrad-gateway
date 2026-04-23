package data

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type DataHandler struct {
	service *Service
}

func NewDataHandler(service *Service) *DataHandler {
	return &DataHandler{service: service}
}

func (h *DataHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/data-snapshots", h.Create)
	group.GET("/data-snapshots", h.List)
	group.GET("/data-snapshots/:id", h.Get)
}

func (h *DataHandler) Create(c *gin.Context) {
	var req struct {
		Exchange               string   `json:"exchange"`
		TradingMode            string   `json:"trading_mode"`
		CandleTypes            []string `json:"candle_types"`
		Timeframes             []string `json:"timeframes"`
		Timerange              string   `json:"timerange"`
		DatadirRef             string   `json:"datadir_ref"`
		PairlistSnapshotID     string   `json:"pairlist_snapshot_id"`
		StrategyStartupCandles int      `json:"strategy_startup_candles"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: "invalid request body"})
		return
	}
	pairlistID, _ := uuid.Parse(req.PairlistSnapshotID)
	snapshot, err := h.service.CreateSnapshot(c.Request.Context(), CreateSnapshotInput{
		Exchange:               req.Exchange,
		TradingMode:            req.TradingMode,
		CandleTypes:            req.CandleTypes,
		Timeframes:             req.Timeframes,
		Timerange:              req.Timerange,
		DatadirRef:             req.DatadirRef,
		PairlistSnapshotID:     pairlistID,
		StrategyStartupCandles: req.StrategyStartupCandles,
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusCreated, gin.H{"data": snapshot})
}

func (h *DataHandler) List(c *gin.Context) {
	items, err := h.service.ListSnapshots(c.Request.Context(), c.Query("status"))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": items})
}

func (h *DataHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "invalid data snapshot id"})
		return
	}
	item, err := h.service.GetSnapshot(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.WriteJSON(c, http.StatusOK, gin.H{"data": item})
}
