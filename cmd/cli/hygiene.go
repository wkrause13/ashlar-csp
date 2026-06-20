package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/contacts"
	"github.com/solo-io/customer360/internal/db"
)

func newHygieneCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hygiene",
		Short: "Periodic data hygiene jobs (gap contacts, team mining, etc.)",
	}
	cmd.AddCommand(newGapContactsCmd())
	cmd.AddCommand(newMineTeamsCmd())
	cmd.AddCommand(newRerouteCmd())
	return cmd
}

func newGapContactsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gap-contacts",
		Short: "Find unlinked Gong/calendar attendees and create them as SFDC contacts",
		Long: `gap-contacts queries calendar_event_attendees and gong_call_participants
for emails not present in end_users, then submits each candidate to the
contact-creation HTTP API (which enforces SFDC email dedup).

Designed to run unattended on a monthly cron. Hard-capped by --max-creates and
will bail early if the HTTP error rate exceeds --max-error-rate.`,
		RunE: runGapContacts,
	}
	cmd.Flags().Float64("min-arr", 0, "Minimum customer ARR (USD) for an account to be in scope")
	cmd.Flags().Int("min-mentions", 10, "Minimum attendee mention count for a candidate")
	cmd.Flags().Bool("require-full-name", true, "Skip candidates whose name has only one word")
	cmd.Flags().Int("max-creates", 500, "Hard cap on contacts created in this run")
	cmd.Flags().Float64("max-error-rate", 0.10, "Abort run if HTTP error rate exceeds this fraction (after at least 20 attempts)")
	cmd.Flags().String("api-base", "http://localhost:8080", "API base URL")
	cmd.Flags().String("api-key", "", "API bearer token (falls back to $C360_API_KEY)")
	cmd.Flags().String("lead-source", "Other", "Salesforce LeadSource for created contacts")
	cmd.Flags().Duration("rate-limit", 150*time.Millisecond, "Delay between API calls")
	cmd.Flags().Bool("dry-run", false, "Print intended payloads without creating contacts")
	return cmd
}

type gapStats struct {
	considered, skippedNoName, created, dedupped, errored int
}

func runGapContacts(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	minARR, _ := cmd.Flags().GetFloat64("min-arr")
	minMentions, _ := cmd.Flags().GetInt("min-mentions")
	requireFullName, _ := cmd.Flags().GetBool("require-full-name")
	maxCreates, _ := cmd.Flags().GetInt("max-creates")
	maxErrRate, _ := cmd.Flags().GetFloat64("max-error-rate")
	apiBase, _ := cmd.Flags().GetString("api-base")
	apiKey, _ := cmd.Flags().GetString("api-key")
	leadSource, _ := cmd.Flags().GetString("lead-source")
	rateLimit, _ := cmd.Flags().GetDuration("rate-limit")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	if apiKey == "" {
		apiKey = os.Getenv("C360_API_KEY")
	}
	if apiKey == "" && !dryRun {
		return errors.New("api key required: pass --api-key or set C360_API_KEY (use --dry-run to skip)")
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connecting to db: %w", err)
	}
	defer pool.Close()

	queries := db.New(pool)
	rows, err := queries.FindUnlinkedAttendees(ctx, db.FindUnlinkedAttendeesParams{
		MinArr:      numericFromFloat(minARR),
		MinMentions: pgtype.Int4{Int32: int32(minMentions), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("querying unlinked attendees: %w", err)
	}

	logger.Info("gap-contacts: loaded candidates",
		"count", len(rows),
		"min_arr", minARR,
		"min_mentions", minMentions,
		"require_full_name", requireFullName,
		"max_creates", maxCreates,
		"dry_run", dryRun)

	client := &http.Client{Timeout: 30 * time.Second}
	var stats gapStats

	for _, row := range rows {
		stats.considered++

		first, last := contacts.SplitName(stringOrEmpty(row.Name))
		if requireFullName && first == "" {
			stats.skippedNoName++
			continue
		}
		if last == "" || row.Email == "" {
			stats.skippedNoName++
			continue
		}
		if stats.created >= maxCreates {
			logger.Info("gap-contacts: hit --max-creates cap", "max_creates", maxCreates)
			break
		}

		payload := map[string]any{
			"lastName":   last,
			"email":      row.Email,
			"leadSource": leadSource,
		}
		if first != "" {
			payload["firstName"] = first
		}
		if t := stringOrEmpty(row.Title); t != "" {
			payload["title"] = t
		}

		acct := stringOrEmpty(row.AccountName)
		if dryRun {
			fmt.Printf("DRY   %-40s %-45s %v\n", trunc(acct, 40), row.Email, payload)
			stats.created++
			continue
		}

		status, body, err := postContact(ctx, client, apiBase, apiKey, formatUUID(row.CompanyID), payload)
		switch {
		case err != nil:
			stats.errored++
			fmt.Printf("ERR   %-40s %-45s transport=%v\n", trunc(acct, 40), row.Email, err)
		case status == http.StatusCreated:
			stats.created++
			fmt.Printf("OK    %-40s %s\n", trunc(acct, 40), row.Email)
		case status == http.StatusConflict:
			stats.dedupped++
			existing, _ := body["existingSalesforceId"].(string)
			fmt.Printf("DUP   %-40s %-45s existing=%s\n", trunc(acct, 40), row.Email, existing)
		default:
			stats.errored++
			fmt.Printf("ERR   %-40s %-45s status=%d body=%v\n", trunc(acct, 40), row.Email, status, body)
		}

		// Bail if error rate is too high after a meaningful sample.
		attempted := stats.created + stats.dedupped + stats.errored
		if attempted >= 20 && float64(stats.errored)/float64(attempted) > maxErrRate {
			return fmt.Errorf("error rate %.2f exceeded threshold %.2f after %d attempts; aborting",
				float64(stats.errored)/float64(attempted), maxErrRate, attempted)
		}

		if rateLimit > 0 {
			time.Sleep(rateLimit)
		}
	}

	logger.Info("gap-contacts: done",
		"considered", stats.considered,
		"skipped_no_name", stats.skippedNoName,
		"created", stats.created,
		"dedupped", stats.dedupped,
		"errored", stats.errored)
	return nil
}

func postContact(ctx context.Context, client *http.Client, base, key, companyID string, payload map[string]any) (int, map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/api/companies/%s/contacts", strings.TrimRight(base, "/"), companyID),
		bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	parsed := map[string]any{}
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &parsed)
	}
	return resp.StatusCode, parsed, nil
}

// stringOrEmpty extracts a string from sqlc's interface{} columns (MAX(text))
// or pgtype.Text. Returns "" for nil / invalid values.
func stringOrEmpty(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case pgtype.Text:
		if !t.Valid {
			return ""
		}
		return strings.TrimSpace(t.String)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func numericFromFloat(v float64) pgtype.Numeric {
	var n pgtype.Numeric
	if v <= 0 {
		return n // null → query treats as 0
	}
	if err := n.Scan(fmt.Sprintf("%f", v)); err != nil {
		return pgtype.Numeric{}
	}
	return n
}

func formatUUID(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}

// trunc returns s shortened to at most n runes, with an ellipsis when cut.
func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
