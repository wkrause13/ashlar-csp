package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/config"
	"github.com/solo-io/customer360/internal/db"
)

var (
	cfg       *config.Config
	logger    *slog.Logger
	sfOrgFlag string
	debugFlag bool
)

func main() {
	var err error
	cfg, err = config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	rootCmd := &cobra.Command{
		Use:   "sync",
		Short: "Customer360 sync utility",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if sfOrgFlag != "" {
				cfg.SFOrgAlias = sfOrgFlag
			}

			level := slog.LevelInfo
			if debugFlag {
				level = slog.LevelDebug
			}
			logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
				Level: level,
			}))
		},
	}
	rootCmd.PersistentFlags().StringVar(&sfOrgFlag, "sf-org", "", "Salesforce CLI org alias")
	rootCmd.PersistentFlags().BoolVar(&debugFlag, "debug", false, "Enable debug logging")

	// Sync commands
	syncCmd := &cobra.Command{
		Use:   "sync [source]",
		Short: "Sync data from external sources",
		Args:  cobra.ExactArgs(1),
	}

	syncCmd.AddCommand(newSalesforceSyncCmd())
	syncCmd.AddCommand(newGoogleSyncCmd())
	syncCmd.AddCommand(newZendeskSyncCmd())
	syncCmd.AddCommand(newAsanaSyncCmd())
	syncCmd.AddCommand(newGongSyncCmd())
	syncCmd.AddCommand(newSlackSyncCmd())

	rootCmd.AddCommand(syncCmd)

	// Push commands
	pushCmd := &cobra.Command{
		Use:   "push [destination]",
		Short: "Push local changes to external sources",
	}
	pushCmd.AddCommand(newSalesforcePushCmd())
	rootCmd.AddCommand(pushCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func getPool(ctx context.Context) *pgxpool.Pool {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to parse database URL", "error", err)
		os.Exit(1)
	}
	// Ensure the pool can serve concurrent per-account syncs (see
	// googleSyncConcurrency) without starving on connection acquisition.
	if poolCfg.MaxConns < 12 {
		poolCfg.MaxConns = 12
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	return pool
}

func getQueries(pool *pgxpool.Pool) *db.Queries {
	return db.New(pool)
}
