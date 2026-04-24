//go:build integration

package runtimeconfig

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

func TestManifestHandler_GetById(t *testing.T) {
	t.Parallel()

	db, store := newSnapshotDeps(t)
	service := NewSnapshotService(db, store)
	manifest, err := service.CreateManifest(context.Background(), Manifest{ConfigRef: "configs/demo.json", TargetFreqtradeVersion: "2026.3"})
	if err != nil {
		t.Fatalf("CreateManifest() error = %v", err)
	}

	handler := NewManifestHandler(service)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/launch-manifests/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/launch-manifests/"+manifest.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parseManifestBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	for _, field := range []string{"strategy_revision_id", "config_ref", "data_snapshot_id", "pairlist_snapshot_id", "image_digest", "target_freqtrade_version", "created_at"} {
		if _, ok := data[field]; !ok {
			t.Fatalf("data.%s missing in response: %v", field, data)
		}
	}
	if got := data["config_ref"]; got != "configs/demo.json" {
		t.Fatalf("data.config_ref = %v, want configs/demo.json", got)
	}
}

func TestManifestHandler_GetNotFound_Returns404(t *testing.T) {
	t.Parallel()

	db, store := newSnapshotDeps(t)
	handler := NewManifestHandler(NewSnapshotService(db, store))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/launch-manifests/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/launch-manifests/"+uuid.Must(uuid.NewRandom()).String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", got, http.StatusNotFound)
	}
	body := parseManifestBody(t, recorder.Body.Bytes())
	errorBody := body["error"].(map[string]any)
	if got := errorBody["code"]; got != "NOT_FOUND" {
		t.Fatalf("error.code = %v, want NOT_FOUND", got)
	}
}

func parseManifestBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}
