package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/migrate"
)

func newMigrateCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Database migration commands",
	}

	upCmd := &cobra.Command{
		Use:   "up",
		Short: "Apply all pending migrations",
		Run: func(cmd *cobra.Command, args []string) {
			migrator, err := migrate.New(cfg.DatabaseURL)
			if err != nil {
				logger.Error("failed to create migrator", "error", err)
				os.Exit(1)
			}
			defer migrator.Close()

			if err := migrator.Up(); err != nil {
				logger.Error("migration failed", "error", err)
				os.Exit(1)
			}
			logger.Info("migrations applied successfully")
		},
	}

	downCmd := &cobra.Command{
		Use:   "down",
		Short: "Rollback the last migration",
		Run: func(cmd *cobra.Command, args []string) {
			migrator, err := migrate.New(cfg.DatabaseURL)
			if err != nil {
				logger.Error("failed to create migrator", "error", err)
				os.Exit(1)
			}
			defer migrator.Close()

			if err := migrator.Down(); err != nil {
				logger.Error("migration rollback failed", "error", err)
				os.Exit(1)
			}
			logger.Info("migration rolled back successfully")
		},
	}

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show current migration status",
		Run: func(cmd *cobra.Command, args []string) {
			migrator, err := migrate.New(cfg.DatabaseURL)
			if err != nil {
				logger.Error("failed to create migrator", "error", err)
				os.Exit(1)
			}
			defer migrator.Close()

			status, err := migrator.Status()
			if err != nil {
				logger.Error("failed to get migration status", "error", err)
				os.Exit(1)
			}

			if status.Applied {
				logger.Info("migration status", "version", status.Version, "dirty", status.Dirty)
			} else {
				logger.Info("no migrations applied yet")
			}
		},
	}

	forceCmd := &cobra.Command{
		Use:   "force [version]",
		Short: "Force set migration version",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			var version int
			if _, err := fmt.Sscanf(args[0], "%d", &version); err != nil {
				logger.Error("invalid version number", "input", args[0])
				os.Exit(1)
			}

			migrator, err := migrate.New(cfg.DatabaseURL)
			if err != nil {
				logger.Error("failed to create migrator", "error", err)
				os.Exit(1)
			}
			defer migrator.Close()

			if err := migrator.Force(version); err != nil {
				logger.Error("failed to force version", "error", err)
				os.Exit(1)
			}
			logger.Info("migration version forced", "version", version)
		},
	}

	cmd.AddCommand(upCmd)
	cmd.AddCommand(downCmd)
	cmd.AddCommand(statusCmd)
	cmd.AddCommand(forceCmd)
	return cmd
}
