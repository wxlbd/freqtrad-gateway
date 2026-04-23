package main

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/freqtrade/hub/internal/platform/config"
	"github.com/freqtrade/hub/internal/platform/postgres"
)

func TestRun_MissingDBURL_FailsFast(t *testing.T) {
	t.Setenv("HUB_DB_URL", "")

	err := run()
	if err == nil {
		t.Fatal("run() error = nil, want non-nil")
	}
	if !errors.Is(err, config.ErrConfigInvalid) {
		t.Fatalf("errors.Is(run(), ErrConfigInvalid) = false, err = %v", err)
	}
}

func TestMigrationFS_ContainsEmbeddedSQLFile(t *testing.T) {
	content, err := fs.ReadFile(postgres.MigrationFS(), "000001_users_and_roles.up.sql")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if len(content) == 0 {
		t.Fatal("ReadFile() returned empty content")
	}
}
