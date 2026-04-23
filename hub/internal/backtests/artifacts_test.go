//go:build integration

package backtests

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestUploadArtifacts_RejectsWhenReportMissing(t *testing.T) {
	t.Parallel()

	service, _ := newArtifactService(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.meta.json"), []byte(`{"total_profit":1}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	_, err := service.Upload(context.Background(), UploadInput{TaskID: uuid.Must(uuid.NewRandom()), LocalDir: dir})
	if err == nil {
		t.Fatal("Upload() error = nil, want error")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok || apiErr.Code != "ARTIFACTS_MISSING" {
		t.Fatalf("error = %#v, want ARTIFACTS_MISSING", err)
	}
}

func TestUploadArtifacts_PutsAllFiles(t *testing.T) {
	t.Parallel()

	service, store := newArtifactService(t)
	taskID := uuid.Must(uuid.NewRandom())
	seedArtifactTask(t, service.db, taskID)
	dir := createArtifactDir(t, true)
	result, err := service.Upload(context.Background(), UploadInput{TaskID: taskID, LocalDir: dir})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	for _, key := range []string{result.ReportZipRef, result.ReportMetaRef, result.SignalsRef, filepath.Join(result.AnalysisPrefix, "index.html")} {
		exists, err := store.Exists(context.Background(), key)
		if err != nil {
			t.Fatalf("Exists(%q) error = %v", key, err)
		}
		if !exists {
			t.Fatalf("Exists(%q) = false, want true", key)
		}
	}
}

func TestUploadArtifacts_IndexesRow(t *testing.T) {
	t.Parallel()

	service, _ := newArtifactService(t)
	taskID := uuid.Must(uuid.NewRandom())
	seedArtifactTask(t, service.db, taskID)
	dir := createArtifactDir(t, true)
	result, err := service.Upload(context.Background(), UploadInput{TaskID: taskID, LocalDir: dir})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Metrics["total_profit"] != float64(12.34) {
		t.Fatalf("metrics.total_profit = %v, want 12.34", result.Metrics["total_profit"])
	}
	var count int64
	if err := service.db.Table("backtest_results").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("backtest_results rows = %d, want 1", count)
	}
}

func TestUploadArtifacts_IdempotentByTaskID(t *testing.T) {
	t.Parallel()

	service, _ := newArtifactService(t)
	taskID := uuid.Must(uuid.NewRandom())
	seedArtifactTask(t, service.db, taskID)
	dir := createArtifactDir(t, true)
	if _, err := service.Upload(context.Background(), UploadInput{TaskID: taskID, LocalDir: dir}); err != nil {
		t.Fatalf("Upload(first) error = %v", err)
	}
	if _, err := service.Upload(context.Background(), UploadInput{TaskID: taskID, LocalDir: dir}); err != nil {
		t.Fatalf("Upload(second) error = %v", err)
	}
	var count int64
	if err := service.db.Table("backtest_results").Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("backtest_results rows = %d, want 1", count)
	}
}

func newArtifactService(t *testing.T) (*ArtifactService, objectstore.Client) {
	t.Helper()
	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "postgres:16-alpine",
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{"POSTGRES_DB": "hub", "POSTGRES_USER": "hub", "POSTGRES_PASSWORD": "hubpass"},
			WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil { t.Fatalf("start postgres error = %v", err) }
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitArtifactPostgres(t, dsn)
	db, err := postgres.Open(ctx, dsn)
	if err != nil { t.Fatalf("postgres.Open() error = %v", err) }
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`
		CREATE TABLE worker_tasks (id UUID PRIMARY KEY, task_type TEXT NOT NULL, payload JSONB NOT NULL, status TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now());
		CREATE TABLE backtest_results (id UUID PRIMARY KEY, task_id UUID NOT NULL UNIQUE REFERENCES worker_tasks(id), report_zip_ref TEXT NOT NULL, report_meta_ref TEXT NOT NULL, signals_ref TEXT, analysis_prefix TEXT NOT NULL, metrics JSONB NOT NULL DEFAULT '{}'::jsonb, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
	`).Error; err != nil {
		t.Fatalf("create schema error = %v", err)
	}
	minio, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{"MINIO_ROOT_USER": "hubadmin", "MINIO_ROOT_PASSWORD": "hubadminpw"},
			Cmd: []string{"server", "/data"},
			WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil { t.Fatalf("start minio error = %v", err) }
	t.Cleanup(func() { _ = minio.Terminate(context.Background()) })
	minioHost, _ := minio.Host(ctx)
	minioPort, _ := minio.MappedPort(ctx, "9000/tcp")
	store, err := objectstore.New(objectstore.Config{Endpoint: fmt.Sprintf("%s:%s", minioHost, minioPort.Port()), AccessKey: "hubadmin", SecretKey: "hubadminpw", Bucket: "hub-artifacts", UseSSL: false})
	if err != nil { t.Fatalf("objectstore.New() error = %v", err) }
	return NewArtifactService(db, store), store
}

func createArtifactDir(t *testing.T, withSignals bool) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.zip"), []byte("zip"), 0o600); err != nil { t.Fatalf("WriteFile(report.zip) error = %v", err) }
	meta := map[string]any{"total_profit": 12.34, "sharpe": 1.23, "max_drawdown": -4.56, "trade_count": 7}
	raw, _ := json.Marshal(meta)
	if err := os.WriteFile(filepath.Join(dir, "report.meta.json"), raw, 0o600); err != nil { t.Fatalf("WriteFile(report.meta.json) error = %v", err) }
	if withSignals {
		if err := os.WriteFile(filepath.Join(dir, "signals.pkl"), []byte("signals"), 0o600); err != nil { t.Fatalf("WriteFile(signals.pkl) error = %v", err) }
	}
	if err := os.MkdirAll(filepath.Join(dir, "analysis"), 0o755); err != nil { t.Fatalf("MkdirAll(analysis) error = %v", err) }
	if err := os.WriteFile(filepath.Join(dir, "analysis", "index.html"), []byte("<html></html>"), 0o600); err != nil { t.Fatalf("WriteFile(index.html) error = %v", err) }
	return dir
}

func waitArtifactPostgres(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, _ := db.DB()
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil { _ = sqlDB.Close(); return }
			_ = sqlDB.Close()
		}
		select {
		case <-ctx.Done(): t.Fatal("postgres did not become ready")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func seedArtifactTask(t *testing.T, db *gorm.DB, taskID uuid.UUID) {
	t.Helper()
	if err := db.Exec(`INSERT INTO worker_tasks (id, task_type, payload, status) VALUES (?, 'backtest', '{}'::jsonb, 'completed')`, taskID).Error; err != nil {
		t.Fatalf("insert worker task error = %v", err)
	}
}
