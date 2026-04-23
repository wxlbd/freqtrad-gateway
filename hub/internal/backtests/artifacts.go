package backtests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/objectstore"
)

type UploadInput struct {
	TaskID   uuid.UUID
	LocalDir string
}

type BacktestResult struct {
	ID            uuid.UUID
	TaskID        uuid.UUID
	ReportZipRef  string
	ReportMetaRef string
	SignalsRef    string
	AnalysisPrefix string
	Metrics       map[string]any
}

type ArtifactService struct {
	db    *gorm.DB
	store objectstore.Client
}

type backtestResultModel struct {
	ID             uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	TaskID         uuid.UUID      `gorm:"column:task_id;type:uuid"`
	ReportZipRef   string         `gorm:"column:report_zip_ref"`
	ReportMetaRef  string         `gorm:"column:report_meta_ref"`
	SignalsRef     string         `gorm:"column:signals_ref"`
	AnalysisPrefix string         `gorm:"column:analysis_prefix"`
	Metrics        datatypes.JSON `gorm:"column:metrics"`
}

func (backtestResultModel) TableName() string { return "backtest_results" }

func NewArtifactService(db *gorm.DB, store objectstore.Client) *ArtifactService {
	return &ArtifactService{db: db, store: store}
}

func (s *ArtifactService) Upload(ctx context.Context, in UploadInput) (*BacktestResult, error) {
	if !fileExists(filepath.Join(in.LocalDir, "report.zip")) || !fileExists(filepath.Join(in.LocalDir, "report.meta.json")) {
		return nil, &httpx.APIError{Status: 400, Code: "ARTIFACTS_MISSING", Message: "required artifacts missing"}
	}
	var existing backtestResultModel
	if err := s.db.WithContext(ctx).Take(&existing, "task_id = ?", in.TaskID).Error; err == nil {
		var metrics map[string]any
		_ = json.Unmarshal(existing.Metrics, &metrics)
		return &BacktestResult{ID: existing.ID, TaskID: existing.TaskID, ReportZipRef: existing.ReportZipRef, ReportMetaRef: existing.ReportMetaRef, SignalsRef: existing.SignalsRef, AnalysisPrefix: existing.AnalysisPrefix, Metrics: metrics}, nil
	}
	basePrefix := fmt.Sprintf("backtests/%s", in.TaskID)
	reportZipRef := basePrefix + "/report.zip"
	reportMetaRef := basePrefix + "/report.meta.json"
	analysisPrefix := basePrefix + "/analysis"
	if err := s.putFile(ctx, filepath.Join(in.LocalDir, "report.zip"), reportZipRef, "application/zip"); err != nil { return nil, err }
	if err := s.putFile(ctx, filepath.Join(in.LocalDir, "report.meta.json"), reportMetaRef, "application/json"); err != nil { return nil, err }
	signalsRef := ""
	if fileExists(filepath.Join(in.LocalDir, "signals.pkl")) {
		signalsRef = basePrefix + "/signals.pkl"
		if err := s.putFile(ctx, filepath.Join(in.LocalDir, "signals.pkl"), signalsRef, "application/octet-stream"); err != nil { return nil, err }
	}
	analysisIndex := filepath.Join(in.LocalDir, "analysis", "index.html")
	if fileExists(analysisIndex) {
		if err := s.putFile(ctx, analysisIndex, analysisPrefix+"/index.html", "text/html"); err != nil { return nil, err }
	}
	metricsRaw, err := os.ReadFile(filepath.Join(in.LocalDir, "report.meta.json"))
	if err != nil { return nil, err }
	var metrics map[string]any
	if err := json.Unmarshal(metricsRaw, &metrics); err != nil { return nil, err }
	storedMetrics, _ := json.Marshal(metrics)
	model := backtestResultModel{ID: uuid.Must(uuid.NewRandom()), TaskID: in.TaskID, ReportZipRef: reportZipRef, ReportMetaRef: reportMetaRef, SignalsRef: signalsRef, AnalysisPrefix: analysisPrefix, Metrics: storedMetrics}
	if err := s.db.WithContext(ctx).Create(&model).Error; err != nil { return nil, err }
	return &BacktestResult{ID: model.ID, TaskID: model.TaskID, ReportZipRef: model.ReportZipRef, ReportMetaRef: model.ReportMetaRef, SignalsRef: model.SignalsRef, AnalysisPrefix: model.AnalysisPrefix, Metrics: metrics}, nil
}

func (s *ArtifactService) putFile(ctx context.Context, localPath, key, contentType string) error {
	content, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	return s.store.Put(ctx, key, bytes.NewReader(content), int64(len(content)), contentType)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
