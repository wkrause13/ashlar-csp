package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
)

func newSlackCmd() *cobra.Command {
	slackCmd := &cobra.Command{
		Use:   "slack",
		Short: "Slack channel management commands",
	}

	slackCmd.AddCommand(newSlackAddChannelCmd())
	slackCmd.AddCommand(newSlackListChannelsCmd())
	slackCmd.AddCommand(newSlackDisableChannelCmd())
	slackCmd.AddCommand(newSlackEnableChannelCmd())

	return slackCmd
}

func newSlackAddChannelCmd() *cobra.Command {
	var channelID, channelName, companyID string

	cmd := &cobra.Command{
		Use:   "add-channel",
		Short: "Add a Slack channel mapping to a company",
		Run: func(cmd *cobra.Command, args []string) {
			if channelID == "" {
				logger.Error("--channel-id is required")
				os.Exit(1)
			}
			if companyID == "" {
				logger.Error("--company-id is required")
				os.Exit(1)
			}

			companyUUID, err := uuid.Parse(companyID)
			if err != nil {
				logger.Error("invalid company-id", "error", err)
				os.Exit(1)
			}

			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			mapping, err := queries.UpsertSlackChannelMapping(ctx, db.UpsertSlackChannelMappingParams{
				ChannelID:   channelID,
				ChannelName: pgtype.Text{String: channelName, Valid: channelName != ""},
				CompanyID:   pgtype.UUID{Bytes: companyUUID, Valid: true},
				IsActive:    true,
			})
			if err != nil {
				logger.Error("failed to add channel mapping", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Channel mapping added successfully:\n")
			fmt.Printf("  Channel ID: %s\n", mapping.ChannelID)
			if mapping.ChannelName.Valid {
				fmt.Printf("  Channel Name: %s\n", mapping.ChannelName.String)
			}
			fmt.Printf("  Company ID: %s\n", uuid.UUID(mapping.CompanyID.Bytes).String())
			fmt.Printf("  Active: %t\n", mapping.IsActive)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID (required)")
	cmd.Flags().StringVar(&channelName, "channel-name", "", "Slack channel name (optional)")
	cmd.Flags().StringVar(&companyID, "company-id", "", "Company UUID to associate with the channel (required)")

	return cmd
}

func newSlackListChannelsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list-channels",
		Short: "List all Slack channel mappings",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			mappings, err := queries.ListSlackChannelMappings(ctx)
			if err != nil {
				logger.Error("failed to list channel mappings", "error", err)
				os.Exit(1)
			}

			if len(mappings) == 0 {
				fmt.Println("No channel mappings found.")
				return
			}

			fmt.Println("Slack Channel Mappings:")
			fmt.Println(strings.Repeat("-", 100))

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "CHANNEL ID\tNAME\tCOMPANY ID\tSTATUS")
			fmt.Fprintln(w, "----------\t----\t----------\t------")

			for _, m := range mappings {
				name := ""
				if m.ChannelName.Valid {
					name = m.ChannelName.String
				}

				companyIDStr := ""
				if m.CompanyID.Valid {
					companyIDStr = uuid.UUID(m.CompanyID.Bytes).String()
				}

				status := "disabled"
				if m.IsActive {
					status = "active"
				}

				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", m.ChannelID, name, companyIDStr, status)
			}
			w.Flush()
		},
	}
}

func newSlackDisableChannelCmd() *cobra.Command {
	var channelID string

	cmd := &cobra.Command{
		Use:   "disable-channel",
		Short: "Disable a Slack channel mapping",
		Run: func(cmd *cobra.Command, args []string) {
			if channelID == "" {
				logger.Error("--channel-id is required")
				os.Exit(1)
			}

			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			err := queries.DisableSlackChannel(ctx, channelID)
			if err != nil {
				logger.Error("failed to disable channel", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Channel %s disabled successfully\n", channelID)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID to disable (required)")

	return cmd
}

func newSlackEnableChannelCmd() *cobra.Command {
	var channelID string

	cmd := &cobra.Command{
		Use:   "enable-channel",
		Short: "Enable a Slack channel mapping",
		Run: func(cmd *cobra.Command, args []string) {
			if channelID == "" {
				logger.Error("--channel-id is required")
				os.Exit(1)
			}

			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			err := queries.EnableSlackChannel(ctx, channelID)
			if err != nil {
				logger.Error("failed to enable channel", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Channel %s enabled successfully\n", channelID)
		},
	}

	cmd.Flags().StringVar(&channelID, "channel-id", "", "Slack channel ID to enable (required)")

	return cmd
}
