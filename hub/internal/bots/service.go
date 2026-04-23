package bots

import (
	"context"
	crand "crypto/rand"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	platformcrypto "github.com/freqtrade/hub/internal/platform/crypto"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type RegisterInput struct {
	Name      string
	BaseURL   string
	WSBaseURL string
	Mode      string
	Username  string
	Password  string
	WSToken   string
}

type BotPatch struct {
	Name      *string
	BaseURL   *string
	WSBaseURL *string
}

type ActionClient interface {
	Start(ctx context.Context, botID uuid.UUID) error
	Stop(ctx context.Context, botID uuid.UUID) error
	StopBuy(ctx context.Context, botID uuid.UUID) error
	ReloadConfig(ctx context.Context, botID uuid.UUID) error
	PairCandles(ctx context.Context, botID uuid.UUID, pair, timeframe string, limit int) (PairCandlesResp, error)
}

type Service struct {
	repo                *Repository
	masterAEAD          *platformcrypto.AEAD
	actionClientFactory func(bot *Bot) ActionClient
}

func NewService(repo *Repository, masterKey string) *Service {
	masterAEAD, err := platformcrypto.NewAEAD([]byte(masterKey))
	if err != nil {
		panic(err)
	}
	return &Service{repo: repo, masterAEAD: masterAEAD}
}

func (s *Service) SetActionClientFactory(factory func(bot *Bot) ActionClient) {
	s.actionClientFactory = factory
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (*Bot, error) {
	normalized := normalizeRegisterInput(in)
	if err := validateRegisterInput(normalized); err != nil {
		return nil, err
	}

	bot, err := s.registerNormalized(ctx, normalized)
	if err != nil {
		return nil, mapBotError(err)
	}
	return bot, nil
}

func (s *Service) UpsertByName(ctx context.Context, in RegisterInput) (*Bot, error) {
	normalized := normalizeRegisterInput(in)
	if err := validateRegisterInput(normalized); err != nil {
		return nil, err
	}

	bot, err := s.repo.FindByName(ctx, normalized.Name)
	if err != nil {
		if !errors.Is(err, ErrBotNotFound) {
			return nil, mapBotError(err)
		}

		created, createErr := s.registerNormalized(ctx, normalized)
		if createErr == nil {
			return created, nil
		}
		if !errors.Is(createErr, ErrBotNameConflict) {
			return nil, mapBotError(createErr)
		}

		bot, err = s.repo.FindByName(ctx, normalized.Name)
		if err != nil {
			return nil, mapBotError(err)
		}
	}

	updated, err := s.updateExistingBot(ctx, bot, normalized)
	if err != nil {
		return nil, mapBotError(err)
	}
	return updated, nil
}

func (s *Service) registerNormalized(ctx context.Context, in RegisterInput) (*Bot, error) {
	credentialID := uuid.Must(uuid.NewRandom())
	creds, err := s.newCredentialModel(credentialID, in)
	if err != nil {
		return nil, err
	}

	bot := &Bot{
		ID:           uuid.Must(uuid.NewRandom()),
		Name:         strings.TrimSpace(in.Name),
		Mode:         in.Mode,
		BaseURL:      in.BaseURL,
		WSBaseURL:    in.WSBaseURL,
		CredentialID: credentialID,
		State:        "offline",
	}

	if err := s.repo.Create(ctx, bot, creds); err != nil {
		return nil, err
	}
	return bot, nil
}

func (s *Service) updateExistingBot(ctx context.Context, bot *Bot, in RegisterInput) (*Bot, error) {
	creds, err := s.newCredentialModel(bot.CredentialID, in)
	if err != nil {
		return nil, err
	}

	baseURL := in.BaseURL
	wsBaseURL := in.WSBaseURL
	patch := BotPatch{
		BaseURL:   &baseURL,
		WSBaseURL: &wsBaseURL,
	}

	var updated *Bot
	err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := NewRepository(tx)

		updated, err = txRepo.Update(ctx, bot.ID, patch)
		if err != nil {
			return err
		}
		return txRepo.RotateCredentials(ctx, bot.ID, creds)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Bot, error) {
	bot, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, mapBotError(err)
	}
	return bot, nil
}

func (s *Service) List(ctx context.Context) ([]*Bot, error) {
	return s.repo.List(ctx)
}

func (s *Service) GetDecryptedCredentials(ctx context.Context, botID uuid.UUID) (username, password, wsToken string, err error) {
	creds, err := s.repo.GetCredentialByBotID(ctx, botID)
	if err != nil {
		return "", "", "", mapBotError(err)
	}
	dek, err := s.masterAEAD.Decrypt(creds.DEKWrapped)
	if err != nil {
		return "", "", "", err
	}
	credentialAEAD, err := platformcrypto.NewAEAD(dek)
	if err != nil {
		return "", "", "", err
	}

	usernameRaw, err := credentialAEAD.Decrypt(creds.UsernameEnc)
	if err != nil {
		return "", "", "", err
	}
	passwordRaw, err := credentialAEAD.Decrypt(creds.PasswordEnc)
	if err != nil {
		return "", "", "", err
	}
	wsTokenRaw, err := credentialAEAD.Decrypt(creds.WSTokenEnc)
	if err != nil {
		return "", "", "", err
	}
	return string(usernameRaw), string(passwordRaw), string(wsTokenRaw), nil
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, patch BotPatch) (*Bot, error) {
	normalized, hasUpdates, err := normalizeAndValidateBotPatch(patch)
	if err != nil {
		return nil, err
	}
	if !hasUpdates {
		return s.Get(ctx, id)
	}
	bot, err := s.repo.Update(ctx, id, normalized)
	if err != nil {
		return nil, mapBotError(err)
	}
	return bot, nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	active, err := s.repo.HasActiveDeployment(ctx, id)
	if err != nil {
		return mapBotError(err)
	}
	if active {
		return &httpx.APIError{Status: 409, Code: "BOT_HAS_ACTIVE_DEPLOYMENTS", Message: "bot has active deployments"}
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return mapBotError(err)
	}
	return nil
}

func (s *Service) ProxyAction(ctx context.Context, botID uuid.UUID, action string) error {
	switch action {
	case "start", "stop", "pause", "reload-config":
	default:
		return &httpx.APIError{Status: 400, Code: "UNKNOWN_ACTION", Message: "unknown action"}
	}

	client, bot, err := s.actionClient(ctx, botID)
	if err != nil {
		return err
	}
	switch action {
	case "start":
		return client.Start(ctx, bot.ID)
	case "stop":
		return client.Stop(ctx, bot.ID)
	case "pause":
		return client.StopBuy(ctx, bot.ID)
	case "reload-config":
		return client.ReloadConfig(ctx, bot.ID)
	}
	return nil
}

func (s *Service) GetCandles(ctx context.Context, botID uuid.UUID, pair, timeframe string, limit int) (PairCandlesResp, error) {
	client, bot, err := s.actionClient(ctx, botID)
	if err != nil {
		return PairCandlesResp{}, err
	}
	return client.PairCandles(ctx, bot.ID, pair, timeframe, limit)
}

func (s *Service) actionClient(ctx context.Context, botID uuid.UUID) (ActionClient, *Bot, error) {
	bot, err := s.Get(ctx, botID)
	if err != nil {
		return nil, nil, err
	}
	if s.actionClientFactory == nil {
		return nil, nil, &httpx.APIError{Status: 502, Code: "UPSTREAM_ERROR", Message: "upstream client unavailable"}
	}
	client := s.actionClientFactory(bot)
	if client == nil {
		return nil, nil, &httpx.APIError{Status: 502, Code: "UPSTREAM_ERROR", Message: "upstream client unavailable"}
	}
	return client, bot, nil
}

func validateRegisterInput(in RegisterInput) error {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.BaseURL) == "" || strings.TrimSpace(in.WSBaseURL) == "" || strings.TrimSpace(in.Mode) == "" {
		return &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "name, base_url, ws_base_url and mode are required"}
	}
	if in.Username == "" || in.Password == "" || in.WSToken == "" {
		return &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "credentials are required"}
	}
	return nil
}

func normalizeRegisterInput(in RegisterInput) RegisterInput {
	in.Name = strings.TrimSpace(in.Name)
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.WSBaseURL = strings.TrimSpace(in.WSBaseURL)
	in.Mode = strings.TrimSpace(in.Mode)
	return in
}

func normalizeAndValidateBotPatch(patch BotPatch) (BotPatch, bool, error) {
	hasUpdates := patch.Name != nil || patch.BaseURL != nil || patch.WSBaseURL != nil
	if !hasUpdates {
		return patch, false, nil
	}

	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		if trimmed == "" {
			return BotPatch{}, false, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "name cannot be blank"}
		}
		patch.Name = &trimmed
	}
	if patch.BaseURL != nil {
		trimmed := strings.TrimSpace(*patch.BaseURL)
		if trimmed == "" {
			return BotPatch{}, false, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "base_url cannot be blank"}
		}
		patch.BaseURL = &trimmed
	}
	if patch.WSBaseURL != nil {
		trimmed := strings.TrimSpace(*patch.WSBaseURL)
		if trimmed == "" {
			return BotPatch{}, false, &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "ws_base_url cannot be blank"}
		}
		patch.WSBaseURL = &trimmed
	}

	return patch, true, nil
}

func (s *Service) newCredentialModel(id uuid.UUID, in RegisterInput) (credentialModel, error) {
	dek := make([]byte, 32)
	if _, err := crand.Read(dek); err != nil {
		return credentialModel{}, err
	}

	wrappedDEK, err := s.masterAEAD.Encrypt(dek)
	if err != nil {
		return credentialModel{}, err
	}

	credentialAEAD, err := platformcrypto.NewAEAD(dek)
	if err != nil {
		return credentialModel{}, err
	}

	usernameEnc, err := credentialAEAD.Encrypt([]byte(in.Username))
	if err != nil {
		return credentialModel{}, err
	}
	passwordEnc, err := credentialAEAD.Encrypt([]byte(in.Password))
	if err != nil {
		return credentialModel{}, err
	}
	wsTokenEnc, err := credentialAEAD.Encrypt([]byte(in.WSToken))
	if err != nil {
		return credentialModel{}, err
	}

	return credentialModel{
		ID:          id,
		UsernameEnc: usernameEnc,
		PasswordEnc: passwordEnc,
		WSTokenEnc:  wsTokenEnc,
		DEKWrapped:  wrappedDEK,
		Nonce:       wrappedDEK[:12],
		KeyVersion:  1,
	}, nil
}
