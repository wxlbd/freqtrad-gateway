//go:build integration

package pairlists

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	data "github.com/freqtrade/hub/internal/data"
	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestPairlistHandler_GetById(t *testing.T) {
	t.Parallel()

	db, store := newPairlistHandlerDeps(t)
	service := data.NewService(db, store, nil)
	snapshot, err := service.FreezeStatic(context.Background(), []string{"ETH/USDT", "BTC/USDT"})
	if err != nil {
		t.Fatalf("FreezeStatic() error = %v", err)
	}

	handler := NewHandler(service)
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware())
	router.GET("/api/hub/v1/pairlists/:id", handler.Get)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hub/v1/pairlists/"+snapshot.ID.String(), nil)
	router.ServeHTTP(recorder, req)

	if got := recorder.Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
	body := parsePairlistBody(t, recorder.Body.Bytes())
	data := body["data"].(map[string]any)
	pairs := data["pairs"].([]any)
	if len(pairs) == 0 {
		t.Fatal("pairs is empty")
	}
	for _, field := range []string{"source_type", "pair_count", "pairlist_ref", "created_at"} {
		if _, ok := data[field]; !ok {
			t.Fatalf("data.%s missing in response: %v", field, data)
		}
	}
}

func parsePairlistBody(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return body
}

func newPairlistHandlerDeps(t *testing.T) (*gorm.DB, objectstore.Client) {
	t.Helper()
	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "postgres:16-alpine",
			ExposedPorts: []string{"5432/tcp"},
			Env:          map[string]string{"POSTGRES_DB": "hub", "POSTGRES_USER": "hub", "POSTGRES_PASSWORD": "hubpass"},
			WaitingFor:   wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start postgres error = %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitPairlistHandlerPostgres(t, dsn)
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`CREATE TABLE pairlist_snapshots (id UUID PRIMARY KEY, source_type TEXT NOT NULL CHECK (source_type IN ('static','dynamic_resolved')), sha256 BYTEA NOT NULL UNIQUE, pairlist_ref TEXT NOT NULL, pair_count INTEGER NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now());`).Error; err != nil {
		t.Fatalf("create pairlist_snapshots error = %v", err)
	}
	minio, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
			ExposedPorts: []string{"9000/tcp"},
			Env:          map[string]string{"MINIO_ROOT_USER": "hubadmin", "MINIO_ROOT_PASSWORD": "hubadminpw"},
			Cmd:          []string{"server", "/data"},
			WaitingFor:   wait.ForListeningPort("9000/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start minio error = %v", err)
	}
	t.Cleanup(func() { _ = minio.Terminate(context.Background()) })
	minioHost, _ := minio.Host(ctx)
	minioPort, _ := minio.MappedPort(ctx, "9000/tcp")
	store, err := objectstore.New(objectstore.Config{Endpoint: fmt.Sprintf("%s:%s", minioHost, minioPort.Port()), AccessKey: "hubadmin", SecretKey: "hubadminpw", Bucket: "hub-artifacts", UseSSL: false})
	if err != nil {
		t.Fatalf("objectstore.New() error = %v", err)
	}
	return db, store
}

func waitPairlistHandlerPostgres(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, _ := db.DB()
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
				_ = sqlDB.Close()
				return
			}
			_ = sqlDB.Close()
		}
		select {
		case <-ctx.Done():
			t.Fatal("postgres did not become ready")
		case <-time.After(200 * time.Millisecond):
		}
	}
}
