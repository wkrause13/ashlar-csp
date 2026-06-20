package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/gong"
)

var (
	backfillFrom string
	backfillTo   string
)

func newGongSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gong",
		Short: "Sync calls from Gong",
		Run:   runGongSync,
	}
	cmd.Flags().StringVar(&backfillFrom, "from", "", "Backfill from date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&backfillTo, "to", "", "Backfill to date (YYYY-MM-DD), defaults to now")
	return cmd
}

func runGongSync(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateGong(); err != nil {
		logger.Error("Gong configuration error", "error", err)
		fmt.Println("Please set GONG_ACCESS_KEY and GONG_SECRET_KEY environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	client := gong.NewClient(cfg.GongAccessKey, cfg.GongSecretKey)
	syncer := gong.NewSyncer(client, pool, logger)

	var result *gong.SyncResult
	var err error

	switch {
	case backfillFrom != "":
		// Parse dates for backfill
		var from, to time.Time
		from, err = time.Parse("2006-01-02", backfillFrom)
		if err != nil {
			logger.Error("invalid --from date format, use YYYY-MM-DD", "error", err)
			os.Exit(1)
		}

		if backfillTo != "" {
			to, err = time.Parse("2006-01-02", backfillTo)
			if err != nil {
				logger.Error("invalid --to date format, use YYYY-MM-DD", "error", err)
				os.Exit(1)
			}
			// Add 24 hours to capture the full end day
			to = to.Add(24 * time.Hour)
		} else {
			to = time.Now()
		}

		minAge := time.Since(to)
		maxAge := time.Since(from)

		if minAge < 0 {
			minAge = 0
		}

		fmt.Printf("Backfilling calls from %s to %s...\n", from.Format("2006-01-02"), to.Add(-24*time.Hour).Format("2006-01-02"))
		result, err = syncer.SyncWithWindow(ctx, minAge, maxAge)

	default:
		// Use default rolling window
		fmt.Println("Syncing calls from Gong (rolling window: 30m to 24h ago)...")
		result, err = syncer.Sync(ctx)
	}

	if err != nil {
		logger.Error("Gong sync failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nGong sync complete:\n")
	fmt.Printf("  Calls found:         %d\n", result.CallsFound)
	fmt.Printf("  Calls processed:     %d\n", result.CallsProcessed)
	fmt.Printf("  Calls saved:         %d\n", result.CallsSaved)
	fmt.Printf("  Calls skipped:       %d (AI not ready)\n", result.CallsSkipped)
	fmt.Printf("  Calls unlinked:      %d (saved without company)\n", result.CallsUnlinked)
	fmt.Printf("  Already synced:      %d\n", result.CallsAlreadySynced)
	fmt.Printf("  Calls linked:        %d (matched during sync)\n", result.CallsLinked)
	fmt.Printf("  Calls reconciled:    %d (linked from existing unlinked calls)\n", result.CallsReconciled)
	fmt.Printf("  Interactions created:%d (reconciliation backfill)\n", result.InteractionsCreated)
	fmt.Printf("  Errors:              %d\n", result.Errors)
}
