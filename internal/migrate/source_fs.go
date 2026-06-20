//go:build !embedmigrations

package migrate

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// For local development and `go test`, we load migrations from the checked out
// repo rather than relying on a pre-copy step that would break compilation.
//
// Note: This requires the binary/tests to run from a checkout that contains
// `db/migrations`. Production builds should use `-tags embedmigrations`.
func migrationsSource() (fs.FS, string, error) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return nil, "", fmt.Errorf("runtime.Caller failed")
	}

	// internal/migrate/source_fs.go -> repo root is ../..
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	migrationsDir := filepath.Join(repoRoot, "db", "migrations")

	if _, err := os.Stat(migrationsDir); err != nil {
		return nil, "", fmt.Errorf("db/migrations not found at %q: %w", migrationsDir, err)
	}

	return os.DirFS(migrationsDir), ".", nil
}
