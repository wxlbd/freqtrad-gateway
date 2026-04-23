package postgres

import (
	"io/fs"

	"github.com/freqtrade/hub/migrations"
)

func MigrationFS() fs.FS {
	return migrations.FS
}
