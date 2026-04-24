package freqai

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Capability struct {
	Enabled          bool     `json:"enabled"`
	LiveRetrainHours int      `json:"live_retrain_hours"`
	Identifier       string   `json:"identifier"`
	TargetColumns    []string `json:"target_columns"`
}

type Features struct {
	FeatureColumns []string `json:"feature_columns"`
}

type ShowConfigFunc func(ctx context.Context, botID uuid.UUID) (map[string]any, error)

type Service struct {
	showConfig ShowConfigFunc
}

func NewService(showConfig ShowConfigFunc) *Service {
	return &Service{showConfig: showConfig}
}

func (s *Service) Detect(ctx context.Context, botID uuid.UUID) (*Capability, error) {
	config, err := s.showConfig(ctx, botID)
	if err != nil {
		return nil, err
	}
	freqai := freqAIMap(config)
	capability := &Capability{}
	enabled, _ := freqai["enabled"].(bool)
	capability.Enabled = enabled
	if !enabled {
		return capability, nil
	}
	switch hours := freqai["live_retrain_hours"].(type) {
	case float64:
		capability.LiveRetrainHours = int(hours)
	case int:
		capability.LiveRetrainHours = hours
	}
	if identifier, ok := freqai["identifier"].(string); ok {
		capability.Identifier = identifier
	}
	capability.TargetColumns = stringList(freqai["target_columns"])
	return capability, nil
}

func (s *Service) Features(ctx context.Context, botID uuid.UUID) (*Features, error) {
	config, err := s.showConfig(ctx, botID)
	if err != nil {
		return nil, err
	}
	freqai := freqAIMap(config)
	if enabled, _ := freqai["enabled"].(bool); !enabled {
		return nil, featureNotEnabled()
	}
	columns := make([]string, 0)
	for _, column := range stringList(freqai["feature_columns"]) {
		if strings.HasPrefix(column, "%%") {
			columns = append(columns, column)
		}
	}
	return &Features{FeatureColumns: columns}, nil
}

func (s *Service) Predictions(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
	if err := s.ensureEnabled(ctx, botID); err != nil {
		return nil, err
	}
	return nil, featureUnavailableInMode("FreqAI predictions are not available from current runtime state")
}

func (s *Service) Training(ctx context.Context, botID uuid.UUID) (map[string]any, error) {
	if err := s.ensureEnabled(ctx, botID); err != nil {
		return nil, err
	}
	return nil, featureUnavailableInMode("FreqAI training status is not available from current runtime state")
}

func (s *Service) ensureEnabled(ctx context.Context, botID uuid.UUID) error {
	config, err := s.showConfig(ctx, botID)
	if err != nil {
		return err
	}
	freqai := freqAIMap(config)
	if enabled, _ := freqai["enabled"].(bool); !enabled {
		return featureNotEnabled()
	}
	return nil
}

func freqAIMap(config map[string]any) map[string]any {
	freqai, _ := config["freqai"].(map[string]any)
	if freqai == nil {
		return map[string]any{}
	}
	return freqai
}

func stringList(raw any) []string {
	values := make([]string, 0)
	if list, ok := raw.([]any); ok {
		for _, item := range list {
			if str, ok := item.(string); ok {
				values = append(values, str)
			}
		}
	}
	return values
}

func featureNotEnabled() error {
	return &httpx.APIError{Status: http.StatusConflict, Code: "FEATURE_NOT_ENABLED", Message: "FreqAI is not enabled for this bot."}
}

func featureUnavailableInMode(message string) error {
	return &httpx.APIError{Status: http.StatusConflict, Code: "FEATURE_NOT_AVAILABLE_IN_MODE", Message: message}
}
