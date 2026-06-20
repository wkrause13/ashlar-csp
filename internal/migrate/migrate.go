package migrate

import (
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// MigrationStatus holds information about the current migration state
type MigrationStatus struct {
	Version uint
	Dirty   bool
	Applied bool // false if no migrations have been applied
}

// Migrator handles database migrations
type Migrator struct {
	m *migrate.Migrate
}

// New creates a new Migrator instance
func New(databaseURL string) (*Migrator, error) {
	sourceFS, sourcePath, err := migrationsSource()
	if err != nil {
		return nil, fmt.Errorf("failed to locate migrations: %w", err)
	}

	// Create migration source from embedded files
	sourceDriver, err := iofs.New(sourceFS, sourcePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create migration source: %w", err)
	}

	// Create migrate instance
	m, err := migrate.NewWithSourceInstance("iofs", sourceDriver, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create migrator: %w", err)
	}

	return &Migrator{m: m}, nil
}

// Close closes the migrator and releases resources
func (mg *Migrator) Close() error {
	sourceErr, dbErr := mg.m.Close()
	if sourceErr != nil {
		return sourceErr
	}
	return dbErr
}

// Up applies all pending migrations
func (mg *Migrator) Up() error {
	err := mg.m.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migration up failed: %w", err)
	}
	return nil
}

// Down rolls back the last migration
func (mg *Migrator) Down() error {
	err := mg.m.Steps(-1)
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migration down failed: %w", err)
	}
	return nil
}

// Status returns the current migration status
func (mg *Migrator) Status() (*MigrationStatus, error) {
	version, dirty, err := mg.m.Version()
	if err != nil {
		if errors.Is(err, migrate.ErrNilVersion) {
			return &MigrationStatus{
				Version: 0,
				Dirty:   false,
				Applied: false,
			}, nil
		}
		return nil, fmt.Errorf("failed to get migration status: %w", err)
	}

	return &MigrationStatus{
		Version: version,
		Dirty:   dirty,
		Applied: true,
	}, nil
}

// Force sets the migration version without running migrations
// This is useful for recovering from a dirty state
func (mg *Migrator) Force(version int) error {
	err := mg.m.Force(version)
	if err != nil {
		return fmt.Errorf("failed to force migration version: %w", err)
	}
	return nil
}
