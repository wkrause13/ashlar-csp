package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

func newGmailCommands() *cobra.Command {
	gmailCmd := &cobra.Command{
		Use:   "gmail",
		Short: "Gmail management commands",
	}

	gmailCmd.AddCommand(newBackfillGmailCleanCmd())
	gmailCmd.AddCommand(newVerifyGmailCleanCmd())

	return gmailCmd
}

func newVerifyGmailCleanCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "verify-clean",
		Short: "Verify that body_clean is populated",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			var count int64
			err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM gmail_emails WHERE body_clean IS NOT NULL AND body_clean != ''").Scan(&count)
			if err != nil {
				logger.Error("failed to query gmail_emails", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Emails with cleaned body: %d\n", count)

			if count > 0 {
				var id string
				var text, clean string
				err = pool.QueryRow(ctx, "SELECT id, body_text, body_clean FROM gmail_emails WHERE body_clean IS NOT NULL AND body_clean != '' LIMIT 1").Scan(&id, &text, &clean)
				if err == nil {
					fmt.Printf("\nExample Email ID: %s\n", id)
					fmt.Printf("Original Length: %d\n", len(text))
					fmt.Printf("Cleaned Length: %d\n", len(clean))
					fmt.Printf("\nCleaned Preview:\n%s\n", clean)
					if len(clean) > 200 {
						fmt.Printf("... (truncated)\n")
					}
				}
			}
		},
	}
}

func newBackfillGmailCleanCmd() *cobra.Command {
	var days int

	cmd := &cobra.Command{
		Use:   "backfill-clean",
		Short: "Backfill cleaned body for existing emails",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			queries := db.New(pool)

			since := time.Now().AddDate(0, 0, -days)
			logger.Info("starting backfill for gmail body_clean", "since", since)

			emails, err := queries.ListGmailEmailsForCleanBackfill(ctx, pgtype.Timestamptz{Time: since, Valid: true})
			if err != nil {
				logger.Error("failed to list emails for backfill", "error", err)
				os.Exit(1)
			}

			logger.Info("found emails to process", "count", len(emails))

			processed := 0
			updated := 0

			for _, email := range emails {
				processed++

				bodyText := ""
				if email.BodyText.Valid {
					bodyText = email.BodyText.String
				}

				if bodyText == "" {
					continue
				}

				cleanBody := google.StripQuotedText(bodyText)

				err = queries.UpdateGmailBodyClean(ctx, db.UpdateGmailBodyCleanParams{
					ID:        email.ID,
					BodyClean: pgtype.Text{String: cleanBody, Valid: true},
				})
				if err != nil {
					logger.Warn("failed to update email", "id", email.ID, "error", err)
					continue
				}

				updated++
				if processed%100 == 0 {
					logger.Info("progress", "processed", processed, "updated", updated)
				}
			}

			logger.Info("backfill complete", "processed", processed, "updated", updated)
		},
	}

	cmd.Flags().IntVar(&days, "days", 30, "Number of days to look back")

	return cmd
}
