//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestBacktestPublishLink_DataNotReady_BlocksPublish(t *testing.T) {
	t.Parallel()

	deps := startStackDeps(t)
	defer deps.cleanup()
	gateway := startGateway(t, deps)
	defer stopGateway(t, gateway)

	taskID := seedBacktestTask(t, deps, "preparing")
	body := bytes.NewBufferString(`{"target_bot_id":"` + uuid.Must(uuid.NewRandom()).String() + `"}`)
	req, err := http.NewRequest(http.MethodPost, "http://"+gateway.addr+"/api/hub/v1/backtests/"+taskID.String()+"/publish/dry-run", body)
	if err != nil {
		t.Fatalf("new publish request error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+makeGatewayJWTWithRole(t, "operator"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-data-not-ready")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("publish dry-run request error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusConflict)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response error = %v", err)
	}
	errorBody := payload["error"].(map[string]any)
	if errorBody["code"] != "BACKTEST_NOT_PUBLISHABLE" {
		t.Fatalf("error.code = %v, want BACKTEST_NOT_PUBLISHABLE", errorBody["code"])
	}
}

func TestBacktestPublishLink_HappyPath_DeploysDryRun(t *testing.T) {
	t.Parallel()

	deps := startStackDeps(t)
	defer deps.cleanup()
	fake := newFakeFreqtrade(t)
	defer fake.server.Close()
	gateway := startGateway(t, deps)
	defer stopGateway(t, gateway)

	actorID := uuid.Must(uuid.NewRandom())
	seedHubUser(t, deps, actorID, "operator")
	botID := registerBotWithURLs(t, gateway.addr, "bot-dry", fake.baseURL(), fake.wsURL(), "trade_dry")
	taskID := seedBacktestTask(t, deps, "ready")
	response := postPublishDryRun(t, gateway.addr, taskID, botID, makeGatewayJWTWithRoleAndSubject(t, "operator", actorID.String()), "idem-happy-path")

	data := response["data"].(map[string]any)
	if data["drift_status"] != "no_drift" {
		t.Fatalf("drift_status = %v, want no_drift", data["drift_status"])
	}
	if fake.reloadCount() == 0 {
		t.Fatal("reload_config was not called")
	}

	req, err := http.NewRequest(http.MethodGet, "http://"+gateway.addr+"/api/hub/v1/deployments?bot_id="+botID+"&mode=dry_run", nil)
	if err != nil {
		t.Fatalf("new deployments request error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+makeGatewayJWTWithRole(t, "viewer"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("list deployments request error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode deployments response error = %v", err)
	}
	rows := payload["data"].([]any)
	if len(rows) != 1 {
		t.Fatalf("deployments len = %d, want 1", len(rows))
	}
	row := rows[0].(map[string]any)
	if row["drift_status"] != "no_drift" {
		t.Fatalf("deployment drift_status = %v, want no_drift", row["drift_status"])
	}
}

func seedBacktestTask(t *testing.T, deps stackDeps, dataStatus string) uuid.UUID {
	t.Helper()

	pairlistID := uuid.Must(uuid.NewRandom())
	dataSnapshotID := uuid.Must(uuid.NewRandom())
	taskID := uuid.Must(uuid.NewRandom())
	manifestID := uuid.Must(uuid.NewRandom())
	configRef := "configs/test-config.json"

	if err := deps.store.Put(context.Background(), configRef, bytes.NewReader([]byte(`{"runmode":"dry_run"}`)), int64(len(`{"runmode":"dry_run"}`)), "application/json"); err != nil {
		t.Fatalf("put desired config error = %v", err)
	}
	if err := deps.db.Exec(`
		INSERT INTO pairlist_snapshots (id, source_type, sha256, pairlist_ref, pair_count)
		VALUES (?, 'static', decode(repeat('01', 32), 'hex'), 'pairlists/static.json', 1)
	`, pairlistID).Error; err != nil {
		t.Fatalf("insert pairlist snapshot error = %v", err)
	}
	if err := deps.db.Exec(`
		INSERT INTO data_snapshots (id, exchange, trading_mode, candle_types, timeframes, pairlist_snapshot_id, timerange, datadir_ref, startup_buffer_candles, status)
		VALUES (?, 'binance', 'spot', '["spot"]'::jsonb, '["5m"]'::jsonb, ?, '20240101-', 's3://data/test', 10, ?)
	`, dataSnapshotID, pairlistID, dataStatus).Error; err != nil {
		t.Fatalf("insert data snapshot error = %v", err)
	}
	if err := deps.db.Exec(`
		INSERT INTO launch_manifests (id, config_ref, data_snapshot_id, pairlist_snapshot_id, config_files, cli_args, target_freqtrade_version)
		VALUES (?, ?, ?, ?, '[]'::jsonb, '[]'::jsonb, '2026.3')
	`, manifestID, configRef, dataSnapshotID, pairlistID).Error; err != nil {
		t.Fatalf("insert launch manifest error = %v", err)
	}
	if err := deps.db.Exec(`
		INSERT INTO worker_tasks (id, task_type, payload, status)
		VALUES (?, 'backtest', ?::jsonb, 'completed')
	`, taskID, `{"launch_manifest_id":"`+manifestID.String()+`","data_snapshot_id":"`+dataSnapshotID.String()+`","strategy_ref":"strategies/demo.py","config_ref":"`+configRef+`","reproducibility_mode":"publishable"}`).Error; err != nil {
		t.Fatalf("insert worker task error = %v", err)
	}
	if err := deps.db.Exec(`
		INSERT INTO quality_gates (id, backtest_task_id, gate_type, status)
		VALUES (?, ?, 'lookahead', 'passed'), (?, ?, 'recursive', 'passed')
	`, uuid.Must(uuid.NewRandom()), taskID, uuid.Must(uuid.NewRandom()), taskID).Error; err != nil {
		t.Fatalf("insert quality gates error = %v", err)
	}
	return taskID
}

func seedHubUser(t *testing.T, deps stackDeps, userID uuid.UUID, role string) {
	t.Helper()
	if err := deps.db.Exec(`
		INSERT INTO hub_users (id, username, password_hash, role)
		VALUES (?, ?, '$2a$12$abcdefghijklmnopqrstuv', ?)
	`, userID, "user-"+userID.String(), role).Error; err != nil {
		t.Fatalf("insert hub user error = %v", err)
	}
}

func postPublishDryRun(t *testing.T, addr string, taskID uuid.UUID, botID string, token, idemKey string) map[string]any {
	t.Helper()

	body := bytes.NewBufferString(`{"target_bot_id":"` + botID + `"}`)
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/hub/v1/backtests/"+taskID.String()+"/publish/dry-run", body)
	if err != nil {
		t.Fatalf("new publish request error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idemKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("publish dry-run request error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response error = %v", err)
	}
	return payload
}
