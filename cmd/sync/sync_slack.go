package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/slack"
)

var (
	slackCatchupFlag bool
	slackWindowFlag  string
)

func newSlackSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "slack",
		Short: "Sync messages from Slack",
		Run:   runSlackSync,
	}

	cmd.Flags().BoolVar(&slackCatchupFlag, "catch-up", false, "Run catch-up sync to recover missed events")
	cmd.Flags().StringVar(&slackWindowFlag, "window", "24h", "How far back to look for catch-up sync")

	return cmd
}

func runSlackSync(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	if err := cfg.ValidateSlack(); err != nil {
		logger.Error("Slack configuration error", "error", err)
		fmt.Println("Please set SLACK_BOT_TOKEN and SLACK_SIGNING_SECRET environment variables")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	client := slack.NewClient(cfg.SlackBotToken)

	if slackCatchupFlag {
		syncer := slack.NewCatchupSyncer(client, queries, logger)

		// Parse window duration
		window, err := time.ParseDuration(slackWindowFlag)
		if err != nil {
			logger.Error("invalid window duration", "error", err)
			os.Exit(1)
		}

		since := time.Now().Add(-window)
		fmt.Printf("Running Slack catch-up sync (looking back %s)...\n", slackWindowFlag)

		result, err := syncer.Sync(ctx, since)
		if err != nil {
			logger.Error("Slack catch-up sync failed", "error", err)
			os.Exit(1)
		}

		fmt.Printf("\nSlack catch-up sync complete:\n")
		fmt.Printf("  Messages processed: %d\n", result.MessagesProcessed)
		fmt.Printf("  Messages saved:     %d\n", result.MessagesSaved)
		fmt.Printf("  Threads ticketed:   %d\n", result.ThreadsTicketed)
		fmt.Printf("  Errors:             %d\n", result.Errors)
		fmt.Printf("  Duration:           %s\n", result.Duration)
	} else {
		fmt.Println("Slack sync runs via Events API webhook.")
		fmt.Println("Use --catch-up to run a catch-up sync for missed events.")
		fmt.Println("")
		fmt.Println("Channel mappings:")

		mappings, err := queries.ListSlackChannelMappings(ctx)
		if err != nil {
			logger.Error("failed to list channel mappings", "error", err)
			os.Exit(1)
		}

		if len(mappings) == 0 {
			fmt.Println("  (no channel mappings configured)")
			fmt.Println("")
			fmt.Println("Use 'c360 slack add-channel' to add channel mappings.")
		} else {
			for _, m := range mappings {
				status := "active"
				if !m.IsActive {
					status = "disabled"
				}
				displayName := m.ChannelID
				if m.ChannelName.Valid && m.ChannelName.String != "" {
					displayName = fmt.Sprintf("%s (#%s)", m.ChannelID, m.ChannelName.String)
				}
				fmt.Printf("  %s -> %s [%s]\n", displayName, m.CompanyID, status)
			}
		}
	}
}
