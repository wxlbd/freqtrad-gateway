package freqai

import (
	"context"

	"github.com/google/uuid"
)

type Capability struct {
	Enabled          bool     `json:"enabled"`
	LiveRetrainHours int      `json:"live_retrain_hours"`
	Identifier       string   `json:"identifier"`
	TargetColumns    []string `json:"target_columns"`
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
	freqai, _ := config["freqai"].(map[string]any)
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
	if rawTargets, ok := freqai["target_columns"].([]any); ok {
		for _, item := range rawTargets {
			if str, ok := item.(string); ok {
				capability.TargetColumns = append(capability.TargetColumns, str)
			}
		}
	}
	return capability, nil
}
