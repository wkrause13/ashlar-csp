package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/seed"
)

func newSeedCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "Seed data management commands",
	}

	cmd.AddCommand(newSeedExportCmd())
	cmd.AddCommand(newSeedLoadCmd())
	return cmd
}

func newSeedExportCmd() *cobra.Command {
	var (
		accounts string
		count    int
		output   string
	)

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export anonymized seed data from the connected database",
		Long:  "Connects to the database (via DATABASE_URL), selects representative accounts, anonymizes person-level data, and writes seed SQL files to the output directory.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			exportCfg := seed.ExportConfig{
				Count:      count,
				OutputPath: output,
			}

			if accounts != "" {
				exportCfg.AccountIDs = strings.Split(accounts, ",")
			}

			exporter := seed.NewExporter(pool, logger)
			manifest, err := exporter.Export(ctx, exportCfg)
			if err != nil {
				logger.Error("export failed", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Seed data exported to: %s\n", output)
			fmt.Printf("Accounts: %d\n", len(manifest.AccountIDs))
			for table, count := range manifest.RowCounts {
				fmt.Printf("  %s: %d rows\n", table, count)
			}
		},
	}

	cmd.Flags().StringVar(&accounts, "accounts", "", "Comma-separated account UUIDs to export (overrides auto-selection)")
	cmd.Flags().IntVar(&count, "count", 20, "Number of accounts to auto-select")
	cmd.Flags().StringVar(&output, "output", "db/seed", "Output directory for seed SQL files")

	return cmd
}

func newSeedLoadCmd() *cobra.Command {
	var (
		file     string
		embedded bool
	)

	cmd := &cobra.Command{
		Use:   "load",
		Short: "Load seed data into the connected database",
		Long:  "Loads db/seed/seed.sql (or embedded seed data) into the database.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			var sql string
			var err error

			if embedded {
				sql, err = seed.LoadEmbeddedSQL()
				if err != nil {
					logger.Error("failed to load embedded seed data", "error", err)
					os.Exit(1)
				}
			} else {
				sql, err = seed.LoadSQLFile(file)
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						logger.Warn("seed file not found, falling back to embedded seed data", "path", file)
						sql, err = seed.LoadEmbeddedSQL()
						if err != nil {
							logger.Error("failed to load embedded seed data", "error", err)
							os.Exit(1)
						}
					} else {
						logger.Error("failed to read seed file", "error", err, "path", file)
						os.Exit(1)
					}
				}
			}

			if err := seed.LoadIntoDB(ctx, pool, sql, logger); err != nil {
				logger.Error("failed to load seed data", "error", err)
				os.Exit(1)
			}

			fmt.Println("Seed data loaded successfully")
		},
	}

	cmd.Flags().StringVar(&file, "file", "db/seed/seed.sql", "Path to seed SQL file")
	cmd.Flags().BoolVar(&embedded, "embedded", false, "Use embedded seed data (baked into binary)")

	return cmd
}
