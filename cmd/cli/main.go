package main

import (
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/config"
)

var (
	cfg    *config.Config
	logger *slog.Logger
)

func main() {
	logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	var err error
	cfg, err = config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	rootCmd := &cobra.Command{
		Use:   "c360",
		Short: "Customer360 CLI utilities",
	}

	// Status command
	rootCmd.AddCommand(newStatusCmd())
	rootCmd.AddCommand(newResetCursorCmd())

	// Gmail commands
	rootCmd.AddCommand(newGmailCommands())

	// Salesforce commands
	rootCmd.AddCommand(newSalesforceCommands())

	// Field mappings commands
	rootCmd.AddCommand(newMappingsCommands())

	// Migration commands
	rootCmd.AddCommand(newMigrateCommands())

	// Development utilities
	rootCmd.AddCommand(newDevTokenCmd())

	// Task management
	rootCmd.AddCommand(newTasksCommands())

	// Agent comparison utilities (kagent migration)
	rootCmd.AddCommand(newCompareCommands())

	// Slack channel management
	rootCmd.AddCommand(newSlackCmd())

	// Seed data management
	rootCmd.AddCommand(newSeedCommands())

	// Periodic data hygiene jobs
	rootCmd.AddCommand(newHygieneCommands())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
