package backtests

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

var (
	ErrLeaseMismatch     = errors.New("lease mismatch")
	ErrIllegalTransition = errors.New("illegal transition")
)

type taskModel struct {
	ID             uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	TaskType       string         `gorm:"column:task_type"`
	Payload        datatypes.JSON `gorm:"column:payload"`
	Status         string         `gorm:"column:status"`
	LeaseID        *uuid.UUID     `gorm:"column:lease_id;type:uuid"`
	LeaseOwner     *string        `gorm:"column:lease_owner"`
	LeaseExpiresAt *time.Time     `gorm:"column:lease_expires_at"`
	Attempt        int            `gorm:"column:attempt"`
}

func (taskModel) TableName() string { return "worker_tasks" }

type qualityGateModel struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	BacktestTaskID uuid.UUID  `gorm:"column:backtest_task_id;type:uuid"`
	GateType       string     `gorm:"column:gate_type"`
	Status         string     `gorm:"column:status"`
	CoveragePct    *float64   `gorm:"column:coverage_pct"`
	OverrideBy     *uuid.UUID `gorm:"column:override_by;type:uuid"`
	OverrideReason string     `gorm:"column:override_reason"`
}

func (qualityGateModel) TableName() string { return "quality_gates" }

type TaskEvent struct {
	EventSeq    int64          `json:"event_seq"`
	Phase       string         `json:"phase"`
	ProgressPct *int           `json:"progress_pct,omitempty"`
	Message     string         `json:"message,omitempty"`
	Metrics     map[string]any `json:"metrics,omitempty"`
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateTask(idempotencyKey string, launchManifestID, dataSnapshotID uuid.UUID, strategyRef string) (*Task, error) {
	var existing taskModel
	if err := r.db.
		Where("task_type = ?", "backtest").
		Where("payload ->> 'idempotency_key' = ?", idempotencyKey).
		Order("created_at ASC").
		Take(&existing).Error; err == nil {
		return mapTask(existing), nil
	}

	var manifest struct {
		ConfigRef string `gorm:"column:config_ref"`
	}
	if err := r.db.Table("launch_manifests").Select("config_ref").Take(&manifest, "id = ?", launchManifestID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "launch manifest not found"}
		}
		return nil, err
	}
	var snapshot struct {
		DatadirRef string `gorm:"column:datadir_ref"`
	}
	if err := r.db.Table("data_snapshots").Select("datadir_ref").Take(&snapshot, "id = ?", dataSnapshotID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "data snapshot not found"}
		}
		return nil, err
	}

	payload, err := json.Marshal(BacktestPayload{
		IdempotencyKey:      idempotencyKey,
		LaunchManifestID:    launchManifestID,
		StrategyRef:         strategyRef,
		ConfigRef:           manifest.ConfigRef,
		DataSnapshotID:      dataSnapshotID,
		DatadirRef:          snapshot.DatadirRef,
		ReproducibilityMode: "publishable",
	})
	if err != nil {
		return nil, err
	}
	return r.Enqueue(context.Background(), "backtest", payload)
}

func (r *Repository) DataSnapshotStatus(id uuid.UUID) string {
	var snapshot struct {
		Status string `gorm:"column:status"`
	}
	if err := r.db.Table("data_snapshots").Select("status").Take(&snapshot, "id = ?", id).Error; err != nil {
		return ""
	}
	return snapshot.Status
}

func (r *Repository) ListTasks(status string) []*Task {
	query := r.db.Where("task_type = ?", "backtest").Order("created_at DESC")
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var models []taskModel
	if err := query.Find(&models).Error; err != nil {
		return nil
	}
	items := make([]*Task, 0, len(models))
	for _, model := range models {
		items = append(items, mapTask(model))
	}
	return items
}

func (r *Repository) GetTaskDetail(id uuid.UUID) (*Task, *BacktestResult, []TaskEvent, error) {
	task := r.GetTask(id)
	if task == nil {
		return nil, nil, nil, nil
	}

	var model backtestResultModel
	var result *BacktestResult
	if err := r.db.Take(&model, "task_id = ?", id).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, nil, err
		}
	} else {
		var metrics map[string]any
		_ = json.Unmarshal(model.Metrics, &metrics)
		result = &BacktestResult{
			ID:             model.ID,
			TaskID:         model.TaskID,
			ReportZipRef:   model.ReportZipRef,
			ReportMetaRef:  model.ReportMetaRef,
			SignalsRef:     model.SignalsRef,
			AnalysisPrefix: model.AnalysisPrefix,
			Metrics:        metrics,
		}
	}
	events, err := r.listTaskEvents(id)
	if err != nil {
		return nil, nil, nil, err
	}
	return task, result, events, nil
}

func (r *Repository) listTaskEvents(id uuid.UUID) ([]TaskEvent, error) {
	var rows []struct {
		EventSeq    int64          `gorm:"column:event_seq"`
		Phase       string         `gorm:"column:phase"`
		ProgressPct *int           `gorm:"column:progress_pct"`
		Message     string         `gorm:"column:message"`
		Metrics     datatypes.JSON `gorm:"column:metrics"`
	}
	if err := r.db.Table("worker_events").
		Select("event_seq, phase, progress_pct, message, metrics").
		Where("task_id = ?", id).
		Order("event_seq ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	events := make([]TaskEvent, 0, len(rows))
	for _, row := range rows {
		var metrics map[string]any
		_ = json.Unmarshal(row.Metrics, &metrics)
		events = append(events, TaskEvent{
			EventSeq:    row.EventSeq,
			Phase:       row.Phase,
			ProgressPct: row.ProgressPct,
			Message:     row.Message,
			Metrics:     metrics,
		})
	}
	return events, nil
}

func (r *Repository) GetTask(id uuid.UUID) *Task {
	var model taskModel
	if err := r.db.Take(&model, "id = ?", id).Error; err != nil {
		return nil
	}
	return mapTask(model)
}

func (r *Repository) EnqueueValidation(_ string, taskID uuid.UUID, gateType string) (*Task, *QualityGate) {
	var existingGate qualityGateModel
	if err := r.db.Where("backtest_task_id = ? AND gate_type = ?", taskID, gateType).Take(&existingGate).Error; err == nil {
		return r.findValidationTask(taskID, gateType), mapQualityGate(existingGate)
	}

	payload, err := json.Marshal(ValidationPayload{BacktestTaskID: taskID, GateType: gateType})
	if err != nil {
		return nil, nil
	}
	task, err := r.Enqueue(context.Background(), "validation", payload)
	if err != nil {
		return nil, nil
	}
	model := qualityGateModel{
		ID:             uuid.Must(uuid.NewRandom()),
		BacktestTaskID: taskID,
		GateType:       gateType,
		Status:         "pending",
	}
	if err := r.db.Create(&model).Error; err != nil {
		return nil, nil
	}
	return task, mapQualityGate(model)
}

func (r *Repository) Evaluate(taskID uuid.UUID) (taskStatus, dataStatus, pairlistSource, reproducibilityMode string, gates []QualityGate, ok bool) {
	var task taskModel
	if err := r.db.Take(&task, "id = ?", taskID).Error; err != nil {
		return "", "", "", "", nil, false
	}

	var payload struct {
		DataSnapshotID      uuid.UUID `json:"data_snapshot_id"`
		ReproducibilityMode string    `json:"reproducibility_mode"`
	}
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		return "", "", "", "", nil, false
	}

	var snapshot struct {
		Status     string `gorm:"column:status"`
		SourceType string `gorm:"column:source_type"`
	}
	if err := r.db.Table("data_snapshots AS d").
		Select("d.status, p.source_type").
		Joins("JOIN pairlist_snapshots AS p ON p.id = d.pairlist_snapshot_id").
		Where("d.id = ?", payload.DataSnapshotID).
		Take(&snapshot).Error; err != nil {
		return task.Status, "", "", payload.ReproducibilityMode, nil, false
	}

	var gateModels []qualityGateModel
	if err := r.db.Where("backtest_task_id = ?", taskID).Order("created_at ASC").Find(&gateModels).Error; err != nil {
		return task.Status, snapshot.Status, snapshot.SourceType, payload.ReproducibilityMode, nil, false
	}
	items := make([]QualityGate, 0, len(gateModels))
	for _, gate := range gateModels {
		items = append(items, *mapQualityGate(gate))
	}
	return task.Status, snapshot.Status, snapshot.SourceType, payload.ReproducibilityMode, items, true
}

func (r *Repository) OverrideGate(gateID uuid.UUID, approver uuid.UUID, reason string) error {
	result := r.db.Model(&qualityGateModel{}).
		Where("id = ?", gateID).
		Updates(map[string]any{"override_by": approver, "override_reason": reason})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "quality gate not found"}
	}
	return nil
}

func (r *Repository) Enqueue(ctx context.Context, typ string, payload []byte) (*Task, error) {
	model := taskModel{ID: uuid.Must(uuid.NewRandom()), TaskType: typ, Payload: payload, Status: "queued", Attempt: 0}
	if !json.Valid(payload) {
		payload = []byte(`{}`)
		model.Payload = payload
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		return nil, err
	}
	return mapTask(model), nil
}

func (r *Repository) Claim(ctx context.Context, typ, owner string, leaseTTL time.Duration) (*Task, error) {
	var claimed *Task
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var model taskModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ? AND task_type = ?", "queued", typ).Order("created_at ASC").Take(&model).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		leaseID := uuid.Must(uuid.NewRandom())
		leaseExpiresAt := time.Now().Add(leaseTTL)
		model.Status = "claimed"
		model.LeaseID = &leaseID
		model.LeaseOwner = &owner
		model.LeaseExpiresAt = &leaseExpiresAt
		model.Attempt++
		if err := tx.Model(&model).Updates(map[string]any{"status": model.Status, "lease_id": model.LeaseID, "lease_owner": model.LeaseOwner, "lease_expires_at": model.LeaseExpiresAt, "attempt": model.Attempt}).Error; err != nil {
			return err
		}
		claimed = mapTask(model)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (r *Repository) Transition(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, from, to string) error {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return ErrLeaseMismatch
	}
	if model.Status != from || !isAllowedTaskTransition(from, to) {
		return ErrIllegalTransition
	}
	return r.db.WithContext(ctx).Model(&model).Update("status", to).Error
}

func (r *Repository) RequeueExpiredLeases(ctx context.Context) (int, error) {
	result := r.db.WithContext(ctx).Model(&taskModel{}).
		Where("lease_expires_at IS NOT NULL AND lease_expires_at < now() AND status NOT IN ?", []string{"completed", "failed", "canceled"}).
		Updates(map[string]any{"status": "queued", "lease_id": nil, "lease_owner": nil, "lease_expires_at": nil})
	if result.Error != nil {
		return 0, result.Error
	}
	return int(result.RowsAffected), nil
}

func (r *Repository) Heartbeat(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, phase string, leaseTTL time.Duration) (time.Time, error) {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return time.Time{}, err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return time.Time{}, ErrLeaseMismatch
	}
	if phase != "" && phase != model.Status {
		if !isAllowedTaskTransition(model.Status, phase) {
			return time.Time{}, ErrIllegalTransition
		}
		model.Status = phase
	}
	leaseExpiresAt := time.Now().Add(leaseTTL)
	model.LeaseExpiresAt = &leaseExpiresAt
	updates := map[string]any{"lease_expires_at": model.LeaseExpiresAt}
	if phase != "" {
		updates["status"] = model.Status
	}
	if err := r.db.WithContext(ctx).Model(&model).Updates(updates).Error; err != nil {
		return time.Time{}, err
	}
	return leaseExpiresAt, nil
}

func (r *Repository) AddEvent(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, eventSeq int64, phase string, progressPct *int, message string, metrics []byte) error {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return ErrLeaseMismatch
	}
	if len(metrics) == 0 {
		metrics = []byte(`{}`)
	}
	entry := map[string]any{"task_id": id, "event_seq": eventSeq, "phase": phase, "progress_pct": progressPct, "message": message, "metrics": metrics}
	return r.db.WithContext(ctx).Table("worker_events").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "task_id"}, {Name: "event_seq"}}, DoNothing: true}).Create(entry).Error
}

func (r *Repository) CompleteTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, artifactPrefix string) error {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return ErrLeaseMismatch
	}
	if model.Status == "failed" || model.Status == "completed" || model.Status == "canceled" || !isAllowedTaskTransition(model.Status, "completed") {
		return ErrIllegalTransition
	}
	return r.db.WithContext(ctx).Model(&model).Updates(map[string]any{"status": "completed", "output_prefix": artifactPrefix}).Error
}

func (r *Repository) FailTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID, errorCode, errorMessage string) error {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return ErrLeaseMismatch
	}
	if model.Status == "completed" || model.Status == "failed" || model.Status == "canceled" {
		return ErrIllegalTransition
	}
	return r.db.WithContext(ctx).Model(&model).Updates(map[string]any{"status": "failed", "last_error_code": errorCode, "last_error_message": errorMessage}).Error
}

func (r *Repository) ReleaseTask(ctx context.Context, id uuid.UUID, leaseID uuid.UUID) error {
	var model taskModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		return err
	}
	if model.LeaseID == nil || *model.LeaseID != leaseID {
		return ErrLeaseMismatch
	}
	return r.db.WithContext(ctx).Model(&model).Updates(map[string]any{"status": "queued", "lease_id": nil, "lease_owner": nil, "lease_expires_at": nil}).Error
}

func isAllowedTaskTransition(from, to string) bool {
	switch from {
	case "claimed":
		return to == "preparing" || to == "failed" || to == "queued" || to == "canceled"
	case "preparing":
		return to == "running" || to == "failed" || to == "queued"
	case "running":
		return to == "exporting" || to == "failed" || to == "queued"
	case "exporting":
		return to == "analyzing" || to == "failed" || to == "queued"
	case "analyzing":
		return to == "uploading" || to == "failed" || to == "queued"
	case "uploading":
		return to == "completed" || to == "failed" || to == "queued"
	case "queued":
		return to == "claimed" || to == "canceled" || to == "failed"
	default:
		return false
	}
}

func mapTask(model taskModel) *Task {
	return &Task{ID: model.ID, Type: model.TaskType, Payload: model.Payload, Status: model.Status, LeaseID: model.LeaseID, LeaseOwner: model.LeaseOwner, LeaseExpiresAt: model.LeaseExpiresAt, Attempt: model.Attempt}
}

func mapQualityGate(model qualityGateModel) *QualityGate {
	gate := &QualityGate{
		ID:             model.ID,
		BacktestTaskID: model.BacktestTaskID,
		GateType:       model.GateType,
		Status:         model.Status,
		OverrideBy:     model.OverrideBy,
		OverrideReason: model.OverrideReason,
	}
	if model.CoveragePct != nil {
		gate.CoveragePct = *model.CoveragePct
	}
	return gate
}

func (r *Repository) findValidationTask(taskID uuid.UUID, gateType string) *Task {
	var model taskModel
	err := r.db.
		Where("task_type = ?", "validation").
		Where("payload ->> 'backtest_task_id' = ?", taskID.String()).
		Where("payload ->> 'gate_type' = ?", gateType).
		Order("created_at ASC").
		Take(&model).Error
	if err != nil {
		return nil
	}
	return mapTask(model)
}
