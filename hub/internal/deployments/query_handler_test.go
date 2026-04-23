//go:build integration

package deployments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestQueryHandler_ListFiltersByModeWithoutBotID(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	handler := NewQueryHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	handler.RegisterRoutes(router.Group("/api/hub/v1"))

	first := Deployment{
		ID:               uuid.Must(uuid.NewRandom()),
		SourceTaskID:     refs.taskID,
		TargetBotID:      refs.botID,
		LaunchManifestID: refs.manifestID,
		Mode:             "dry_run",
		CreatedBy:        refs.userID,
	}
	second := Deployment{
		ID:               uuid.Must(uuid.NewRandom()),
		SourceTaskID:     refs.taskID,
		TargetBotID:      refs.botID,
		LaunchManifestID: refs.manifestID,
		Mode:             "live",
		CreatedBy:        refs.userID,
	}
	if err := repo.Create(context.Background(), first); err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if err := repo.Create(context.Background(), second); err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/deployments?mode=live", nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseDeploymentQueryBody(t, recorder.Body.Bytes())
	items := body["data"].([]any)
	if len(items) != 1 {
		t.Fatalf("len(data) = %d, want 1", len(items))
	}
	row := items[0].(map[string]any)
	if got := row["deployment_id"]; got != second.ID.String() {
		t.Fatalf("deployment_id = %v, want %s", got, second.ID)
	}
	if got := row["target_bot"]; got != refs.botID.String() {
		t.Fatalf("target_bot = %v, want %s", got, refs.botID)
	}
}

func TestQueryHandler_GetDetailReturnsManifestFields(t *testing.T) {
	t.Parallel()

	repo, refs := newDeploymentRepo(t)
	handler := NewQueryHandler(repo)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	handler.RegisterRoutes(router.Group("/api/hub/v1"))

	deployment := Deployment{
		ID:               uuid.Must(uuid.NewRandom()),
		SourceTaskID:     refs.taskID,
		TargetBotID:      refs.botID,
		LaunchManifestID: refs.manifestID,
		Mode:             "dry_run",
		CreatedBy:        refs.userID,
		DriftStatus:      "drift",
	}
	if err := repo.Create(context.Background(), deployment); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := repo.UpdateDrift(context.Background(), deployment.ID, "drift"); err != nil {
		t.Fatalf("UpdateDrift() error = %v", err)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/deployments/"+deployment.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseDeploymentQueryBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	if got := data["config_ref"]; got != "configs/demo.json" {
		t.Fatalf("config_ref = %v, want configs/demo.json", got)
	}
	if got := data["target_freqtrade_version"]; got != "2026.3" {
		t.Fatalf("target_freqtrade_version = %v, want 2026.3", got)
	}
	if got := data["drift_status"]; got != "drift" {
		t.Fatalf("drift_status = %v, want drift", got)
	}
}

func parseDeploymentQueryBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
