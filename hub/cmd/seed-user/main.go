package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/clause"

	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/control/auth"
	"github.com/freqtrade/hub/internal/platform/config"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func main() {
	if err := run(context.Background()); err != nil {
		writeMainError(err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dsn, err := requiredEnv("HUB_DB_URL")
	if err != nil {
		return err
	}
	username, err := requiredEnv("HUB_BOOTSTRAP_ADMIN_USERNAME")
	if err != nil {
		return err
	}
	password, err := requiredEnv("HUB_BOOTSTRAP_ADMIN_PASSWORD")
	if err != nil {
		return err
	}
	role, err := requiredEnv("HUB_BOOTSTRAP_ADMIN_ROLE")
	if err != nil {
		return err
	}
	if err := validateRole(role); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	return db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "username"}},
		DoUpdates: clause.AssignmentColumns([]string{"password_hash", "role", "updated_at"}),
	}).Create(&auth.User{
		ID:           uuid.Must(uuid.NewRandom()),
		Username:     username,
		PasswordHash: string(hash),
		Role:         role,
	}).Error
}

func requiredEnv(name string) (string, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return "", fmt.Errorf("%w: %s is required", config.ErrConfigInvalid, name)
	}
	return value, nil
}

func validateRole(role string) error {
	switch role {
	case string(rbac.RoleViewer), string(rbac.RoleOperator), string(rbac.RoleAdmin):
		return nil
	default:
		return fmt.Errorf("%w: HUB_BOOTSTRAP_ADMIN_ROLE must be one of viewer, operator, admin", config.ErrConfigInvalid)
	}
}

func writeMainError(err error) {
	if errors.Is(err, config.ErrConfigInvalid) {
		_, _ = fmt.Fprintf(os.Stderr, "CONFIG_INVALID: %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
}
