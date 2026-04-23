package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/platform/config"
	platformcrypto "github.com/freqtrade/hub/internal/platform/crypto"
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
	masterKey, err := requiredEnv("HUB_MASTER_KEY")
	if err != nil {
		return err
	}
	if _, err := platformcrypto.NewAEAD([]byte(masterKey)); err != nil {
		return fmt.Errorf("%w: HUB_MASTER_KEY is invalid", config.ErrConfigInvalid)
	}
	name, err := requiredEnv("HUB_BOOTSTRAP_BOT_NAME")
	if err != nil {
		return err
	}
	mode, err := requiredEnv("HUB_BOOTSTRAP_BOT_MODE")
	if err != nil {
		return err
	}
	baseURL, err := requiredEnv("HUB_BOOTSTRAP_BOT_BASE_URL")
	if err != nil {
		return err
	}
	wsBaseURL, err := requiredEnv("HUB_BOOTSTRAP_BOT_WS_BASE_URL")
	if err != nil {
		return err
	}
	username, err := requiredEnv("HUB_BOOTSTRAP_BOT_USERNAME")
	if err != nil {
		return err
	}
	password, err := requiredEnv("HUB_BOOTSTRAP_BOT_PASSWORD")
	if err != nil {
		return err
	}
	wsToken, err := requiredEnv("HUB_BOOTSTRAP_BOT_WS_TOKEN")
	if err != nil {
		return err
	}

	in := bots.RegisterInput{
		Name:      name,
		Mode:      mode,
		BaseURL:   baseURL,
		WSBaseURL: wsBaseURL,
		Username:  username,
		Password:  password,
		WSToken:   wsToken,
	}

	client := bots.NewFreqtradeClient(in.BaseURL, nil, &http.Client{})
	if _, _, _, err := client.Login(ctx, in.Username, in.Password); err != nil {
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

	_, err = bots.NewService(bots.NewRepository(db), masterKey).UpsertByName(ctx, in)
	return err
}

func requiredEnv(name string) (string, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return "", fmt.Errorf("%w: %s is required", config.ErrConfigInvalid, name)
	}
	return value, nil
}

func writeMainError(err error) {
	if errors.Is(err, config.ErrConfigInvalid) {
		_, _ = fmt.Fprintf(os.Stderr, "CONFIG_INVALID: %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
}
