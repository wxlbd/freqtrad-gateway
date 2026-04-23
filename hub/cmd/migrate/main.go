package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/freqtrade/hub/internal/platform/config"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func main() {
	if err := run(); err != nil {
		writeMainError(err)
		os.Exit(1)
	}
}

func run() error {
	dsn, ok := os.LookupEnv("HUB_DB_URL")
	if !ok || dsn == "" {
		return fmt.Errorf("%w: HUB_DB_URL is required", config.ErrConfigInvalid)
	}

	return postgres.Migrate(dsn, postgres.MigrationFS())
}

func writeMainError(err error) {
	if errors.Is(err, config.ErrConfigInvalid) {
		_, _ = fmt.Fprintf(os.Stderr, "CONFIG_INVALID: %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
}
