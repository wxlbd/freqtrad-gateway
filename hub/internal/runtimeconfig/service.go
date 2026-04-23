package runtimeconfig

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/objectstore"
	"gorm.io/gorm"
)

// ConfigReloader 负责触发上游 Freqtrade 的 reload-config 动作。
// 返回 nil 表示成功调用；实际最终是否生效由 show_config 回读判定（由 drift 服务负责）。
type ConfigReloader func(ctx context.Context, botID uuid.UUID) error

type Patch struct {
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

type DiffEntry struct {
	Path   string          `json:"path"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

type Service struct {
	db                *gorm.DB
	store             objectstore.Client
	showConfigFetcher ShowConfigFetcher
	reloader          ConfigReloader
}

func NewService() *Service {
	return &Service{}
}

func NewSnapshotService(db *gorm.DB, store objectstore.Client) *Service {
	return &Service{db: db, store: store}
}

// NewRuntimeService 返回带完整运行态编排能力的 Service，能执行配置快照落库 +
// 调用上游 reload-config 的端到端流程。
func NewRuntimeService(db *gorm.DB, store objectstore.Client, fetcher ShowConfigFetcher, reloader ConfigReloader) *Service {
	return &Service{db: db, store: store, showConfigFetcher: fetcher, reloader: reloader}
}

// HasRuntimeDeps 报告当前 Service 是否能够执行完整的 runtime 编排
// （读取 show_config、快照持久化、触发 reload-config）。
func (s *Service) HasRuntimeDeps() bool {
	return s.db != nil && s.store != nil && s.showConfigFetcher != nil && s.reloader != nil
}

func Validate(patches []Patch) error {
	for _, patch := range patches {
		if _, ok := AllowedPaths[patch.Path]; !ok {
			return validationError(patch.Path, "not_in_whitelist")
		}
		if err := validatePatchType(patch); err != nil {
			return err
		}
	}
	return nil
}

func Diff(before, after map[string]any) []DiffEntry {
	paths := make([]string, 0)
	seen := make(map[string]struct{})
	for key := range before {
		seen[key] = struct{}{}
		paths = append(paths, key)
	}
	for key := range after {
		if _, ok := seen[key]; ok {
			continue
		}
		paths = append(paths, key)
	}
	sort.Strings(paths)

	entries := make([]DiffEntry, 0)
	for _, path := range paths {
		beforeJSON := marshalJSON(before[path])
		afterJSON := marshalJSON(after[path])
		if bytes.Equal(beforeJSON, afterJSON) {
			continue
		}
		entries = append(entries, DiffEntry{Path: path, Before: beforeJSON, After: afterJSON})
	}
	return entries
}

func (s *Service) Apply(patches []Patch) ([]DiffEntry, string, error) {
	if err := Validate(patches); err != nil {
		return nil, "", err
	}
	before := map[string]any{}
	after := map[string]any{}
	for _, patch := range patches {
		applyPatch(after, patch.Path, patch.Value)
	}
	diff := Diff(before, after)
	configBytes := marshalJSON(after)
	sum := sha256.Sum256(configBytes)
	configRef := fmt.Sprintf("s3://runtime-configs/%x.json", sum)
	return diff, configRef, nil
}

// ApplyForBot 执行按设计 §5.3.4 的完整运行参数下发流程：
//  1. Validate patches 白名单
//  2. 拉取 show_config 作为 before 基线
//  3. 将 patches 合并到 after
//  4. SaveConfig 持久化 after 到 S3 + config_snapshots
//  5. 调用上游 reload-config
//
// 返回 diff、新 config snapshot 的 s3 key。若 Service 未装载 runtime 依赖，则
// 回退到纯 diff 模式（兼容早期 handler 行为）。
func (s *Service) ApplyForBot(ctx context.Context, botID uuid.UUID, patches []Patch) ([]DiffEntry, string, error) {
	if err := Validate(patches); err != nil {
		return nil, "", err
	}
	if !s.HasRuntimeDeps() || botID == uuid.Nil {
		return s.Apply(patches)
	}
	before, err := s.showConfigFetcher(ctx, botID)
	if err != nil {
		return nil, "", err
	}
	after := cloneMap(before)
	for _, patch := range patches {
		applyPatch(after, patch.Path, patch.Value)
	}
	diff := Diff(before, after)
	raw, err := json.Marshal(after)
	if err != nil {
		return nil, "", err
	}
	snapshot, err := s.SaveConfig(ctx, raw)
	if err != nil {
		return nil, "", err
	}
	if err := s.reloader(ctx, botID); err != nil {
		return nil, "", err
	}
	return diff, snapshot.S3Key, nil
}

// GetRuntimeConfig 读取目标 Bot 的当前运行态配置（上游 show_config 原始对象）。
func (s *Service) GetRuntimeConfig(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
	if s.showConfigFetcher == nil {
		return nil, &httpx.APIError{Status: http.StatusServiceUnavailable, Code: "FEATURE_NOT_CONFIGURED", Message: "runtime config reader not configured"}
	}
	return s.showConfigFetcher(ctx, botID)
}

// ReloadRuntimeConfig 主动触发目标 Bot 的 reload-config。
func (s *Service) ReloadRuntimeConfig(ctx context.Context, botID uuid.UUID) error {
	if s.reloader == nil {
		return &httpx.APIError{Status: http.StatusServiceUnavailable, Code: "FEATURE_NOT_CONFIGURED", Message: "runtime config reloader not configured"}
	}
	return s.reloader(ctx, botID)
}

func cloneMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for key, value := range src {
		if nested, ok := value.(map[string]any); ok {
			dst[key] = cloneMap(nested)
			continue
		}
		dst[key] = value
	}
	return dst
}

func validatePatchType(patch Patch) error {
	var decoded any
	if err := json.Unmarshal(patch.Value, &decoded); err != nil {
		return validationError(patch.Path, "invalid_json")
	}

	switch patch.Path {
	case "timeframe":
		if _, ok := decoded.(string); !ok {
			return validationError(patch.Path, "invalid_type")
		}
	case "minimal_roi", "unfilledtimeout", "order_types", "order_time_in_force":
		if _, ok := decoded.(map[string]any); !ok {
			return validationError(patch.Path, "invalid_type")
		}
	case "pairlists", "exchange.pair_whitelist", "exchange.pair_blacklist":
		if _, ok := decoded.([]any); !ok {
			return validationError(patch.Path, "invalid_type")
		}
	case "use_exit_signal", "exit_profit_only", "ignore_roi_if_entry_signal":
		if _, ok := decoded.(bool); !ok {
			return validationError(patch.Path, "invalid_type")
		}
	case "stoploss", "max_open_trades":
		switch decoded.(type) {
		case float64:
		default:
			return validationError(patch.Path, "invalid_type")
		}
	}
	return nil
}

func applyPatch(target map[string]any, path string, value json.RawMessage) {
	parts := strings.Split(path, ".")
	if len(parts) == 1 {
		target[path] = decodeValue(value)
		return
	}
	current := target
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = decodeValue(value)
}

func decodeValue(raw json.RawMessage) any {
	var decoded any
	_ = json.Unmarshal(raw, &decoded)
	return decoded
}

func marshalJSON(value any) json.RawMessage {
	if value == nil {
		return json.RawMessage("null")
	}
	encoded, _ := json.Marshal(value)
	return encoded
}

func validationError(field, reason string) *httpx.APIError {
	return &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "invalid runtime config patch", Details: map[string]any{"field": field, "reason": reason}}
}
