package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/zendesk"
)

func newZendeskSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "zendesk",
		Short: "Sync tickets from Zendesk",
		Run:   runZendeskSync,
	}

	cmd.AddCommand(newZendeskBackfillAuthorsCmd())
	cmd.AddCommand(newZendeskBackfillRolesCmd())
	cmd.AddCommand(newZendeskBackfillMigrationFlagCmd())
	return cmd
}

func newZendeskBackfillAuthorsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "backfill-authors",
		Short: "Backfill missing author info for Zendesk comments",
		Run:   runZendeskBackfillAuthors,
	}
}

func runZendeskSync(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateZendesk(); err != nil {
		logger.Error("Zendesk configuration error", "error", err)
		fmt.Println("Please set ZENDESK_SUBDOMAIN, ZENDESK_EMAIL, and ZENDESK_API_TOKEN environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := zendesk.NewClient(cfg.ZendeskSubdomain, cfg.ZendeskEmail, cfg.ZendeskAPIToken)
	syncer := zendesk.NewSyncer(client, queries, logger)

	// Set up attachment uploader if bucket is configured
	if cfg.ZendeskAttachmentBucket != "" {
		uploader, err := zendesk.NewGCSAttachmentUploader(ctx, cfg.ZendeskAttachmentBucket)
		if err != nil {
			logger.Error("failed to create attachment uploader", "error", err)
			os.Exit(1)
		}
		syncer.SetAttachmentUploader(uploader)
		fmt.Printf("Attachment uploads enabled (bucket: %s)\n", cfg.ZendeskAttachmentBucket)
	}

	fmt.Printf("Syncing tickets from Zendesk (%s.zendesk.com)...\n", cfg.ZendeskSubdomain)

	result, err := syncer.Sync(ctx)
	if err != nil {
		logger.Error("Zendesk sync failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nZendesk sync complete:\n")
	fmt.Printf("  Tickets processed: %d\n", result.TicketsProcessed)
	fmt.Printf("  Tickets saved:     %d\n", result.TicketsSaved)
	fmt.Printf("  Tickets linked:    %d (matched to companies)\n", result.TicketsLinked)
	fmt.Printf("  Attachments saved: %d\n", result.AttachmentsSaved)
	fmt.Printf("  Errors:            %d\n", result.Errors)
}

func runZendeskBackfillAuthors(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateZendesk(); err != nil {
		logger.Error("Zendesk configuration error", "error", err)
		fmt.Println("Please set ZENDESK_SUBDOMAIN, ZENDESK_EMAIL, and ZENDESK_API_TOKEN environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := zendesk.NewClient(cfg.ZendeskSubdomain, cfg.ZendeskEmail, cfg.ZendeskAPIToken)
	syncer := zendesk.NewSyncer(client, queries, logger)

	fmt.Println("Backfilling missing author info for Zendesk comments...")

	result, err := syncer.BackfillCommentAuthors(ctx)
	if err != nil {
		logger.Error("Backfill failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nBackfill complete:\n")
	fmt.Printf("  Comments checked:  %d\n", result.CommentsProcessed)
	fmt.Printf("  Comments updated:  %d\n", result.CommentsSaved)
	fmt.Printf("  Errors:            %d\n", result.Errors)
}

func newZendeskBackfillRolesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "backfill-roles",
		Short: "Backfill missing author roles for Zendesk comments (needed for speaker-aware sentiment)",
		Run:   runZendeskBackfillRoles,
	}
}

func newZendeskBackfillMigrationFlagCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backfill-migration-flag",
		Short: "Backfill is_migration_related from the Zendesk \"migration related\" checkbox custom field",
		Long: "One-shot: searches Zendesk for tickets where the \"migration related\"\n" +
			"checkbox is true (custom field 49219970297108) and sets\n" +
			"is_migration_related = true on matching rows in zendesk_tickets.\n" +
			"Tickets without a match keep their existing value (NULL by default).",
		Run: runZendeskBackfillMigrationFlag,
	}
	cmd.Flags().Duration("delay", 0, "Optional sleep between DB updates for very large match sets")
	return cmd
}

func runZendeskBackfillMigrationFlag(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateZendesk(); err != nil {
		logger.Error("Zendesk configuration error", "error", err)
		fmt.Println("Please set ZENDESK_SUBDOMAIN, ZENDESK_EMAIL, and ZENDESK_API_TOKEN environment variables")
		os.Exit(1)
	}

	delay, err := cmd.Flags().GetDuration("delay")
	if err != nil {
		logger.Error("invalid --delay", "error", err)
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := zendesk.NewClient(cfg.ZendeskSubdomain, cfg.ZendeskEmail, cfg.ZendeskAPIToken)
	syncer := zendesk.NewSyncer(client, queries, logger)

	fmt.Println("Backfilling is_migration_related from Zendesk custom field 49219970297108...")

	result, err := syncer.BackfillTicketMigrationFlag(ctx, delay)
	if err != nil {
		logger.Error("Backfill failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nBackfill complete:\n")
	fmt.Printf("  Tickets processed: %d\n", result.TicketsProcessed)
	fmt.Printf("  Tickets updated:   %d\n", result.TicketsSaved)
	fmt.Printf("  Errors:            %d\n", result.Errors)
}

func runZendeskBackfillRoles(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateZendesk(); err != nil {
		logger.Error("Zendesk configuration error", "error", err)
		fmt.Println("Please set ZENDESK_SUBDOMAIN, ZENDESK_EMAIL, and ZENDESK_API_TOKEN environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := zendesk.NewClient(cfg.ZendeskSubdomain, cfg.ZendeskEmail, cfg.ZendeskAPIToken)
	syncer := zendesk.NewSyncer(client, queries, logger)

	fmt.Println("Backfilling missing author roles for Zendesk comments...")
	fmt.Println("This is needed for speaker-aware sentiment analysis.")

	result, err := syncer.BackfillCommentRoles(ctx)
	if err != nil {
		logger.Error("Backfill failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nBackfill complete:\n")
	fmt.Printf("  Comments checked:  %d\n", result.CommentsProcessed)
	fmt.Printf("  Comments updated:  %d\n", result.CommentsSaved)
	fmt.Printf("  Errors:            %d\n", result.Errors)
}
