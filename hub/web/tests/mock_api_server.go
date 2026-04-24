package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

func main() {
	addr := os.Getenv("MOCK_HUB_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/hub/v1/auth/login", writeData(map[string]any{
		"access_token":  "access-1",
		"refresh_token": "refresh-1",
		"user": map[string]any{
			"id":       "user-1",
			"username": "alice",
			"role":     "admin",
		},
	}))
	mux.HandleFunc("/api/hub/v1/aggregate/open-trades", writeData(map[string]any{"total": 3}))
	mux.HandleFunc("/api/hub/v1/aggregate/profit", writeData(map[string]any{"profit_pct": 8.5}))
	mux.HandleFunc("/api/hub/v1/bots", botsHandler)
	mux.HandleFunc("/api/hub/v1/bots/", botDetailHandler)
	mux.HandleFunc("/api/hub/v1/data-snapshots", dataSnapshotsHandler)
	mux.HandleFunc("/api/hub/v1/data-snapshots/", dataSnapshotDetailHandler)
	mux.HandleFunc("/api/hub/v1/pairlists/", pairlistDetailHandler)
	mux.HandleFunc("/api/hub/v1/launch-manifests/", launchManifestDetailHandler)
	mux.HandleFunc("/api/hub/v1/backtests", backtestsListHandler)
	mux.HandleFunc("/api/hub/v1/backtests/", backtestsDetailHandler)
	mux.HandleFunc("/api/hub/v1/deployments", deploymentsListHandler)
	mux.HandleFunc("/api/hub/v1/deployments/", deploymentDetailHandler)
	mux.HandleFunc("/api/hub/v1/ws", wsHandler)

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("mock hub server listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func botsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": []map[string]any{
			{
				"id":      "bot-1",
				"name":    "Momentum Dry",
				"mode":    "trade_dry",
				"state":   "running",
				"version": "2026.3",
			},
			{
				"id":      "bot-live-1",
				"name":    "Momentum Live",
				"mode":    "trade_live",
				"state":   "running",
				"version": "2026.3",
			},
		},
	})
}

func botDetailHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/hub/v1/bots/")
	switch {
	case strings.HasSuffix(path, "/status"):
		writeData([]map[string]any{{"trade_id": 1, "pair": "BTC/USDT"}})(w, r)
	case strings.HasSuffix(path, "/count"):
		writeData(map[string]any{"current": 1, "max": 5, "total_stake": 1000})(w, r)
	case strings.HasSuffix(path, "/profit"):
		writeData(map[string]any{"profit_all_percent": 12.5})(w, r)
	case strings.HasSuffix(path, "/locks"):
		writeData(map[string]any{
			"locks": []map[string]any{
				{"id": "lock-1", "pair": "BTC/USDT", "reason": "cooldown"},
			},
		})(w, r)
	case strings.HasSuffix(path, "/config"):
		writeData(runtimeConfig())(w, r)
	case strings.HasSuffix(path, "/freqai/summary"):
		writeData(map[string]any{
			"enabled":            true,
			"live_retrain_hours": 24,
			"identifier":         "freqai-bot-1",
			"target_columns":     []string{"&s-up"},
		})(w, r)
	case strings.HasSuffix(path, "/freqai/predictions"):
		writeData(map[string]any{"latest": map[string]any{"pair": "BTC/USDT", "value": 0.42}})(w, r)
	case strings.HasSuffix(path, "/freqai/training"):
		writeData(map[string]any{"status": "trained", "finished_at": "2026-04-23T11:00:00Z"})(w, r)
	case strings.HasSuffix(path, "/freqai/features"):
		writeData(map[string]any{"feature_columns": []string{"%-rsi", "%-ema"}})(w, r)
	default:
		writeNotFound(w)
	}
}

func runtimeConfig() map[string]any {
	return map[string]any{
		"state":           "running",
		"strategy":        "MomentumStrategy",
		"timeframe":       "5m",
		"version":         "2026.3",
		"api_version":     "2.0",
		"max_open_trades": 5,
		"runmode":         "trade_dry",
	}
}

func dataSnapshotsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeData([]map[string]any{dataSnapshot()})(w, r)
}

func dataSnapshotDetailHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeData(dataSnapshot())(w, r)
}

func pairlistDetailHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeData(pairlistSnapshot())(w, r)
}

func launchManifestDetailHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeData(launchManifest())(w, r)
}

func dataSnapshot() map[string]any {
	return map[string]any{
		"id":                     "ds-1",
		"exchange":               "binance",
		"trading_mode":           "spot",
		"candle_types":           []string{"spot"},
		"timeframes":             []string{"5m"},
		"timerange":              "20260101-20260401",
		"pairlist_snapshot_id":   "ps-1",
		"startup_buffer_candles": 30,
		"status":                 "ready",
		"datadir_ref":            "binance/spot",
		"created_at":             "2026-04-23T10:00:00Z",
	}
}

func pairlistSnapshot() map[string]any {
	return map[string]any{
		"id":           "ps-1",
		"source_type":  "static",
		"pair_count":   2,
		"pairlist_ref": "pairlists/ps-1.json",
		"pairs":        []string{"BTC/USDT", "ETH/USDT"},
		"created_at":   "2026-04-23T10:01:00Z",
	}
}

func launchManifest() map[string]any {
	return map[string]any{
		"id":                       "manifest-1",
		"strategy_revision_id":     "strategy-rev-1",
		"config_ref":               "configs/dry-run.json",
		"data_snapshot_id":         "ds-1",
		"pairlist_snapshot_id":     "ps-1",
		"image_digest":             "sha256:abc",
		"target_freqtrade_version": "2026.3",
		"created_at":               "2026-04-23T10:02:00Z",
	}
}

func backtestsListHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": []map[string]any{
			{
				"task_id":     "task-1",
				"strategy":    "sample_strategy.py",
				"status":      "completed",
				"publishable": true,
			},
		},
	})
}

func backtestsDetailHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/hub/v1/backtests/")
	switch {
	case r.Method == http.MethodGet && !strings.Contains(path, "/"):
		writeData(backtestDetail(path))(w, r)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/validations"):
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"publishability": map[string]any{
					"status": "publishable",
					"reason": "quality_gate_passed",
				},
				"gates": []map[string]any{
					{
						"gate_type": "lookahead",
						"id":        "lookahead",
						"status":    "passed",
					},
					{
						"gate_type": "recursive-analysis",
						"id":        "recursive-analysis",
						"status":    "passed",
					},
				},
			},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/validations/lookahead/override"):
		writeData(map[string]any{"status": "overridden"})(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/validations/recursive-analysis/override"):
		writeData(map[string]any{"status": "overridden"})(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/publish/dry-run"):
		writeData(map[string]any{"deployment_id": "dep-dry-1"})(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/publish/live"):
		writeData(map[string]any{"deployment_id": "dep-live-1"})(w, r)
	default:
		writeNotFound(w)
	}
}

func backtestDetail(taskID string) map[string]any {
	return map[string]any{
		"task_id":            taskID,
		"task_type":          "backtest",
		"status":             "completed",
		"launch_manifest_id": "manifest-1",
		"data_snapshot_id":   "ds-1",
		"strategy_ref":       "sample_strategy.py",
		"events": []map[string]any{
			{"event_seq": 1, "phase": "queued", "progress_pct": 10, "message": "queued"},
			{"event_seq": 2, "phase": "completed", "progress_pct": 100, "message": "done"},
		},
		"result": map[string]any{
			"metrics": map[string]any{
				"profit_total_pct": 12.3,
				"max_drawdown":     3.4,
			},
			"artifact_prefix": "artifacts/task-1",
		},
	}
}

func deploymentsListHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = "dry_run"
	}

	row := map[string]any{
		"deployment_id":      "dep-dry-1",
		"target_bot":         "Momentum Dry",
		"target_bot_id":      "bot-1",
		"launch_manifest_id": "manifest-1",
		"drift_status":       "no_drift",
		"created_at":         "2026-04-23T12:00:00Z",
		"created_by":         "alice",
	}
	if mode == "live" {
		row["deployment_id"] = "dep-live-1"
		row["target_bot"] = "Momentum Live"
		row["target_bot_id"] = "bot-live-1"
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": []map[string]any{row}})
}

func deploymentDetailHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	deploymentID := strings.TrimPrefix(r.URL.Path, "/api/hub/v1/deployments/")
	writeData(deploymentDetail(deploymentID))(w, r)
}

func deploymentDetail(deploymentID string) map[string]any {
	detail := map[string]any{
		"deployment_id":            "dep-dry-1",
		"mode":                     "dry_run",
		"target_bot":               "Momentum Dry",
		"target_bot_id":            "bot-1",
		"launch_manifest_id":       "manifest-1",
		"config_ref":               "configs/dry-run.json",
		"data_snapshot_id":         "ds-1",
		"pairlist_snapshot_id":     "ps-1",
		"image_digest":             "sha256:abc",
		"target_freqtrade_version": "2026.3",
		"drift_status":             "no_drift",
		"created_at":               "2026-04-23T12:00:00Z",
		"created_by":               "alice",
	}

	if deploymentID == "dep-live-1" {
		detail["deployment_id"] = "dep-live-1"
		detail["mode"] = "live"
		detail["target_bot"] = "Momentum Live"
		detail["target_bot_id"] = "bot-live-1"
		detail["config_ref"] = "configs/live.json"
	}

	return detail
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var subscribe struct {
		BotIDs []string `json:"bot_ids"`
	}
	if err := wsjson.Read(ctx, conn, &subscribe); err != nil {
		return
	}

	botID := "bot-1"
	if len(subscribe.BotIDs) > 0 && subscribe.BotIDs[0] != "" {
		botID = subscribe.BotIDs[0]
	}

	_ = wsjson.Write(ctx, conn, map[string]any{
		"type":      "bot_state",
		"bot_id":    botID,
		"event_id":  "evt-1",
		"event_seq": 1,
		"ts":        time.Now().Format(time.RFC3339Nano),
		"data": map[string]any{
			"state": "running",
		},
	})

	<-ctx.Done()
}

func writeData(data any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"error": map[string]any{
			"code":    "METHOD_NOT_ALLOWED",
			"message": "method not allowed",
		},
	})
}

func writeNotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{
		"error": map[string]any{
			"code":    "NOT_FOUND",
			"message": "not found",
		},
	})
}
