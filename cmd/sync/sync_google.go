package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

// perIntegrationSyncTimeout bounds how long a single integration's Gmail or
// Calendar sync may run, so one stuck account can't consume the job's budget.
// Set to 60m so a first-time initialSync (18 months of Gmail, one GetMessage
// call per message, throttled by per-user rate limits) can complete and persist
// its history cursor; after that, runs are incremental and finish in seconds.
// Because accounts run concurrently (googleSyncConcurrency), a long-running
// account does not block the others. Keep below the CronJob activeDeadlineSeconds.
const perIntegrationSyncTimeout = 60 * time.Minute

// googleSyncConcurrency caps how many integrations sync in parallel. Processing
// sequentially meant the wall-clock was the SUM of every account's time, so a
// handful of slow accounts blew the job's activeDeadlineSeconds (the sync had
// been failing every hour since 2026-04-29). With bounded concurrency the
// wall-clock is roughly the slowest single account instead. Keep this at or
// below the pool's MaxConns (see getPool).
const googleSyncConcurrency = 8

func newGoogleSyncCmd() *cobra.Command {
	var syncGmail, syncCalendar bool
	var emailFilter string

	cmd := &cobra.Command{
		Use:   "google",
		Short: "Sync data from Google Workspace (Gmail, Calendar)",
		Run: func(cmd *cobra.Command, args []string) {
			runGoogleSync(cmd, syncGmail, syncCalendar, emailFilter)
		},
	}
	cmd.Flags().BoolVar(&syncGmail, "gmail", true, "Sync Gmail")
	cmd.Flags().BoolVar(&syncCalendar, "calendar", true, "Sync Calendar")
	cmd.Flags().StringVar(&emailFilter, "email", "", "Only sync a specific email address")
	return cmd
}

func runGoogleSync(cmd *cobra.Command, syncGmail, syncCalendar bool, emailFilter string) {
	ctx := context.Background()

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		logger.Error("Google OAuth not configured - set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET")
		os.Exit(1)
	}

	oauthClient := google.NewOAuthClient(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURI)

	integrations, err := queries.ListActiveGoogleIntegrations(ctx)
	if err != nil {
		logger.Error("failed to list integrations", "error", err)
		os.Exit(1)
	}

	if len(integrations) == 0 {
		fmt.Println("No connected Google accounts found.")
		os.Exit(1)
	}

	if emailFilter != "" {
		var filtered []db.GoogleIntegration
		for _, i := range integrations {
			if i.ConnectedEmail == emailFilter {
				filtered = append(filtered, i)
			}
		}
		if len(filtered) == 0 {
			logger.Error("no integration found for email", "email", emailFilter)
			os.Exit(1)
		}
		integrations = filtered
	}

	fmt.Printf("Syncing %d Google account(s)...\n", len(integrations))

	// Aggregate stats. Integrations sync concurrently (bounded by
	// googleSyncConcurrency), so every shared counter is guarded by mu.
	var (
		mu             sync.Mutex
		gmailTotal     int
		gmailSaved     int
		gmailErrors    int
		calendarTotal  int
		calendarSaved  int
		calendarErrors int
		gmailFailed    int
		calendarFailed int
	)

	var wg sync.WaitGroup
	sem := make(chan struct{}, googleSyncConcurrency)

	for _, integration := range integrations {
		wg.Add(1)
		sem <- struct{}{} // acquire a worker slot (blocks past the concurrency cap)
		go func(integration db.GoogleIntegration) {
			defer wg.Done()
			defer func() { <-sem }()

			if syncGmail {
				gmailSyncer := google.NewGmailSyncer(queries, oauthClient, logger)
				ictx, cancel := context.WithTimeout(ctx, perIntegrationSyncTimeout)
				result, err := gmailSyncer.SyncIntegration(ictx, integration)
				cancel()
				mu.Lock()
				if err != nil {
					logger.Error("Gmail sync failed", "email", integration.ConnectedEmail, "error", err)
					gmailFailed++
				} else {
					gmailTotal += result.MessagesProcessed
					gmailSaved += result.MessagesSaved
					gmailErrors += result.Errors
				}
				mu.Unlock()
			}

			if syncCalendar {
				calendarSyncer := google.NewCalendarSyncer(queries, oauthClient, logger)
				ictx, cancel := context.WithTimeout(ctx, perIntegrationSyncTimeout)
				result, err := calendarSyncer.SyncIntegration(ictx, integration)
				cancel()
				mu.Lock()
				if err != nil {
					logger.Error("Calendar sync failed", "email", integration.ConnectedEmail, "error", err)
					calendarFailed++
				} else {
					calendarTotal += result.EventsProcessed
					calendarSaved += result.EventsSaved
					calendarErrors += result.Errors
				}
				mu.Unlock()
			}
		}(integration)
	}
	wg.Wait()

	// Update aggregate sync cursors
	if syncGmail {
		gmailStatus := "success"
		var gmailErrMsg pgtype.Text
		if gmailFailed > 0 {
			gmailStatus = "failed"
			gmailErrMsg = pgtype.Text{String: fmt.Sprintf("%d/%d integrations failed", gmailFailed, len(integrations)), Valid: true}
		}
		_, err = queries.SetSyncCursor(ctx, db.SetSyncCursorParams{
			ObjectName:         "Gmail",
			LastModifiedCursor: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			LastSyncAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			RecordsSynced:      int64(gmailSaved),
			Status:             gmailStatus,
			ErrorMessage:       gmailErrMsg,
		})
		if err != nil {
			logger.Error("failed to update Gmail sync cursor", "error", err)
		}
	}

	if syncCalendar {
		calendarStatus := "success"
		var calendarErrMsg pgtype.Text
		if calendarFailed > 0 {
			calendarStatus = "failed"
			calendarErrMsg = pgtype.Text{String: fmt.Sprintf("%d/%d integrations failed", calendarFailed, len(integrations)), Valid: true}
		}
		_, err = queries.SetSyncCursor(ctx, db.SetSyncCursorParams{
			ObjectName:         "GoogleCalendar",
			LastModifiedCursor: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			LastSyncAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
			RecordsSynced:      int64(calendarSaved),
			Status:             calendarStatus,
			ErrorMessage:       calendarErrMsg,
		})
		if err != nil {
			logger.Error("failed to update GoogleCalendar sync cursor", "error", err)
		}
	}

	fmt.Println("\nSync complete!")
}
