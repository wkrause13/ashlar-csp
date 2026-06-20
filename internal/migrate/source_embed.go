//go:build embedmigrations

package migrate

import (
	"embed"
	"io/fs"
)

// For production/container builds we embed migrations. Docker/Makefile can copy the
// SQL files into internal/migrate/migrations/ prior to compilation.

//go:embed migrations/*.sql
var embeddedMigrationsFS embed.FS

func migrationsSource() (fs.FS, string, error) {
	return embeddedMigrationsFS, "migrations", nil
}
