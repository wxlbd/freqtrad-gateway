package postgres

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func Migrate(dsn string, migrationsFS fs.FS) (err error) {
	migrator, err := newMigrator(dsn, migrationsFS)
	if err != nil {
		return err
	}
	defer func() {
		sourceErr, databaseErr := migrator.Close()
		if closeErr := errors.Join(sourceErr, databaseErr); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	if runErr := migrator.Up(); runErr != nil && !errors.Is(runErr, migrate.ErrNoChange) {
		return runErr
	}

	return nil
}

func newMigrator(dsn string, migrationsFS fs.FS) (*migrate.Migrate, error) {
	tempDir, err := materializeMigrations(migrationsFS)
	if err != nil {
		return nil, err
	}
	return migrate.New("file://"+tempDir, dsn)
}

func materializeMigrations(migrationsFS fs.FS) (string, error) {
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		files, err = fs.Glob(migrationsFS, "*.sql")
		if err != nil {
			return "", err
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return "", fs.ErrNotExist
	}

	tempDir, err := os.MkdirTemp("", "hub-migrations-")
	if err != nil {
		return "", err
	}

	for _, name := range files {
		content, readErr := fs.ReadFile(migrationsFS, name)
		if readErr != nil {
			return "", readErr
		}
		if writeErr := os.WriteFile(filepath.Join(tempDir, filepath.Base(name)), content, 0o600); writeErr != nil {
			return "", writeErr
		}
	}

	return tempDir, nil
}
