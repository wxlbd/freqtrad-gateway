package bots

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/httpx"
)

var ErrBotNotFound = errors.New("bot not found")
var ErrBotNameConflict = errors.New("bot name conflict")

type Bot struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Mode          string    `json:"mode"`
	BaseURL       string    `json:"base_url"`
	WSBaseURL     string    `json:"ws_base_url"`
	CredentialID  uuid.UUID `json:"-"`
	State         string    `json:"state"`
	APIVersion    string    `json:"api_version,omitempty"`
	Version       string    `json:"version,omitempty"`
	ForceEntryOn  bool      `json:"force_entry_on"`
	FreqAIEnabled bool      `json:"freqai_enabled"`
}

type credentialModel struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	UsernameEnc []byte    `gorm:"column:username_enc"`
	PasswordEnc []byte    `gorm:"column:password_enc"`
	WSTokenEnc  []byte    `gorm:"column:ws_token_enc"`
	DEKWrapped  []byte    `gorm:"column:dek_wrapped"`
	Nonce       []byte    `gorm:"column:nonce"`
	KeyVersion  int       `gorm:"column:key_version"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (credentialModel) TableName() string { return "bot_credentials" }

type botModel struct {
	ID               uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Name             string    `gorm:"column:name"`
	Mode             string    `gorm:"column:mode"`
	BaseURL          string    `gorm:"column:base_url"`
	WSBaseURL        string    `gorm:"column:ws_base_url"`
	CredentialID     uuid.UUID `gorm:"column:credential_id;type:uuid"`
	RunningLaunchRef string    `gorm:"column:running_launch_ref"`
	State            string    `gorm:"column:state"`
	APIVersion       string    `gorm:"column:api_version"`
	Version          string    `gorm:"column:version"`
	ForceEntryOn     bool      `gorm:"column:force_entry_on"`
	FreqAIEnabled    bool      `gorm:"column:freqai_enabled"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

func (botModel) TableName() string { return "bots" }

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, bot *Bot, creds credentialModel) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&creds).Error; err != nil {
			return err
		}
		err := tx.Create(&botModel{
			ID:            bot.ID,
			Name:          bot.Name,
			Mode:          bot.Mode,
			BaseURL:       bot.BaseURL,
			WSBaseURL:     bot.WSBaseURL,
			CredentialID:  bot.CredentialID,
			State:         bot.State,
			APIVersion:    bot.APIVersion,
			Version:       bot.Version,
			ForceEntryOn:  bot.ForceEntryOn,
			FreqAIEnabled: bot.FreqAIEnabled,
		}).Error
		return mapBotWriteError(err)
	})
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (*Bot, error) {
	var model botModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBotNotFound
		}
		return nil, err
	}
	return mapBot(model), nil
}

func (r *Repository) FindByName(ctx context.Context, name string) (*Bot, error) {
	var model botModel
	if err := r.db.WithContext(ctx).Take(&model, "name = ?", name).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBotNotFound
		}
		return nil, err
	}
	return mapBot(model), nil
}

func (r *Repository) List(ctx context.Context) ([]*Bot, error) {
	var models []botModel
	if err := r.db.WithContext(ctx).Order("created_at ASC").Find(&models).Error; err != nil {
		return nil, err
	}
	bots := make([]*Bot, 0, len(models))
	for _, model := range models {
		bots = append(bots, mapBot(model))
	}
	return bots, nil
}

func (r *Repository) GetCredentialByBotID(ctx context.Context, botID uuid.UUID) (*credentialModel, error) {
	var bot botModel
	if err := r.db.WithContext(ctx).Take(&bot, "id = ?", botID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBotNotFound
		}
		return nil, err
	}

	var creds credentialModel
	if err := r.db.WithContext(ctx).Take(&creds, "id = ?", bot.CredentialID).Error; err != nil {
		return nil, err
	}
	return &creds, nil
}

func (r *Repository) RotateCredentials(ctx context.Context, botID uuid.UUID, creds credentialModel) error {
	var bot botModel
	if err := r.db.WithContext(ctx).Select("credential_id").Take(&bot, "id = ?", botID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBotNotFound
		}
		return err
	}

	var existing credentialModel
	if err := r.db.WithContext(ctx).Take(&existing, "id = ?", bot.CredentialID).Error; err != nil {
		return err
	}

	return r.db.WithContext(ctx).Model(&credentialModel{}).
		Where("id = ?", existing.ID).
		Updates(map[string]any{
			"username_enc": creds.UsernameEnc,
			"password_enc": creds.PasswordEnc,
			"ws_token_enc": creds.WSTokenEnc,
			"dek_wrapped":  creds.DEKWrapped,
			"nonce":        creds.Nonce,
			"key_version":  creds.KeyVersion,
		}).Error
}

func (r *Repository) Update(ctx context.Context, id uuid.UUID, patch BotPatch) (*Bot, error) {
	var model botModel
	if err := r.db.WithContext(ctx).Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBotNotFound
		}
		return nil, err
	}

	updates := map[string]any{}
	if patch.Name != nil {
		updates["name"] = *patch.Name
		model.Name = *patch.Name
	}
	if patch.BaseURL != nil {
		updates["base_url"] = *patch.BaseURL
		model.BaseURL = *patch.BaseURL
	}
	if patch.WSBaseURL != nil {
		updates["ws_base_url"] = *patch.WSBaseURL
		model.WSBaseURL = *patch.WSBaseURL
	}
	if len(updates) > 0 {
		if err := r.db.WithContext(ctx).Model(&botModel{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return nil, mapBotWriteError(err)
		}
	}
	return mapBot(model), nil
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var model botModel
		if err := tx.Take(&model, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrBotNotFound
			}
			return err
		}
		if err := tx.Delete(&botModel{}, "id = ?", id).Error; err != nil {
			return err
		}
		return tx.Delete(&credentialModel{}, "id = ?", model.CredentialID).Error
	})
}

func (r *Repository) HasActiveDeployment(ctx context.Context, id uuid.UUID) (bool, error) {
	var model botModel
	if err := r.db.WithContext(ctx).Select("running_launch_ref").Take(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrBotNotFound
		}
		return false, err
	}
	return model.RunningLaunchRef != "", nil
}

func mapBotError(err error) error {
	if errors.Is(err, ErrBotNotFound) {
		return &httpx.APIError{Status: 404, Code: "NOT_FOUND", Message: "bot not found"}
	}
	if errors.Is(err, ErrBotNameConflict) {
		return &httpx.APIError{Status: 409, Code: "BOT_NAME_CONFLICT", Message: "bot name already exists"}
	}
	return err
}

func mapBotWriteError(err error) error {
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.TableName == "bots" {
		return ErrBotNameConflict
	}
	return err
}

func mapBot(model botModel) *Bot {
	return &Bot{
		ID:            model.ID,
		Name:          model.Name,
		Mode:          model.Mode,
		BaseURL:       model.BaseURL,
		WSBaseURL:     model.WSBaseURL,
		CredentialID:  model.CredentialID,
		State:         model.State,
		APIVersion:    model.APIVersion,
		Version:       model.Version,
		ForceEntryOn:  model.ForceEntryOn,
		FreqAIEnabled: model.FreqAIEnabled,
	}
}
