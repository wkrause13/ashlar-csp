package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/gong"
	"github.com/solo-io/customer360/internal/google"
	"github.com/solo-io/customer360/internal/zendesk"
)

func newRerouteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reroute",
		Short: "Re-evaluate company linkage for records currently at --from",
		Long: `For each gong_call / gmail_email / google_calendar_event / zendesk_ticket
currently linked to --from <company-id>, re-extract its participant or attendee
domains and feed them through the live customer-first DomainLookup. If
re-evaluation routes the record to a different company, update it. Interactions
and chunks follow gong_calls.company_id via existing DB triggers.

Defaults to dry-run; pass --commit to apply.`,
		RunE: runReroute,
	}
	cmd.Flags().String("from", "", "Records currently linked to this company UUID (required)")
	cmd.Flags().Bool("commit", false, "Apply updates (default: dry-run)")
	cmd.Flags().Bool("gong", true, "Process gong_calls")
	cmd.Flags().Bool("gmail", true, "Process gmail_emails")
	cmd.Flags().Bool("calendar", true, "Process google_calendar_events")
	cmd.Flags().Bool("zendesk", true, "Process zendesk_tickets (uses requester_email only)")
	cmd.Flags().String("user-domain", "solo.io", "User's email domain (excluded from gmail/calendar routing)")
	_ = cmd.MarkFlagRequired("from")
	return cmd
}

type rerouteStats struct {
	scanned, changed, applied int
}

func runReroute(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	fromStr, _ := cmd.Flags().GetString("from")
	commit, _ := cmd.Flags().GetBool("commit")
	doGong, _ := cmd.Flags().GetBool("gong")
	doGmail, _ := cmd.Flags().GetBool("gmail")
	doCal, _ := cmd.Flags().GetBool("calendar")
	doZen, _ := cmd.Flags().GetBool("zendesk")
	userDomain, _ := cmd.Flags().GetString("user-domain")

	var fromUUID pgtype.UUID
	if err := fromUUID.Scan(fromStr); err != nil {
		return fmt.Errorf("invalid --from UUID: %w", err)
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connecting to db: %w", err)
	}
	defer pool.Close()

	queries := db.New(pool)

	// Pass nil logger to suppress per-collision warnings — they're tripled
	// (one per integration's lookup) and the operator has already audited.
	gongLookup, err := gong.NewDomainLookup(ctx, queries, nil)
	if err != nil {
		return fmt.Errorf("building gong lookup: %w", err)
	}
	googleLookup, err := google.NewDomainLookup(ctx, queries, nil)
	if err != nil {
		return fmt.Errorf("building google lookup: %w", err)
	}
	zenLookup, err := zendesk.NewDomainLookup(ctx, queries, nil)
	if err != nil {
		return fmt.Errorf("building zendesk lookup: %w", err)
	}

	fmt.Printf("Re-evaluating records currently linked to %s (dry-run=%t)\n\n", fromStr, !commit)

	var overall rerouteStats
	add := func(s rerouteStats) {
		overall.scanned += s.scanned
		overall.changed += s.changed
		overall.applied += s.applied
	}

	if doGong {
		s, err := rerouteGong(ctx, pool, gongLookup, fromUUID, commit)
		if err != nil {
			return err
		}
		add(s)
	}
	if doGmail {
		s, err := rerouteGmail(ctx, pool, googleLookup, fromUUID, userDomain, commit)
		if err != nil {
			return err
		}
		add(s)
	}
	if doCal {
		s, err := rerouteCalendar(ctx, pool, googleLookup, fromUUID, userDomain, commit)
		if err != nil {
			return err
		}
		add(s)
	}
	if doZen {
		s, err := rerouteZendesk(ctx, pool, zenLookup, fromUUID, commit)
		if err != nil {
			return err
		}
		add(s)
	}

	fmt.Printf("Total: scanned=%d changed=%d applied=%d\n", overall.scanned, overall.changed, overall.applied)
	if !commit && overall.changed > 0 {
		fmt.Println("(dry-run; rerun with --commit to apply)")
	}
	return nil
}

func uuidEqual(a, b pgtype.UUID) bool {
	if !a.Valid || !b.Valid {
		return false
	}
	return a.Bytes == b.Bytes
}

func rerouteGong(ctx context.Context, pool *pgxpool.Pool, lookup *gong.DomainLookup, from pgtype.UUID, commit bool) (rerouteStats, error) {
	fmt.Println("--- gong_calls ---")
	rows, err := pool.Query(ctx, `
		SELECT id, gong_call_id, COALESCE(title, ''), parties
		FROM gong_calls
		WHERE company_id = $1 AND parties IS NOT NULL`, from)
	if err != nil {
		return rerouteStats{}, fmt.Errorf("query gong_calls: %w", err)
	}
	defer rows.Close()

	type change struct {
		id     pgtype.UUID
		callID string
		title  string
		newID  pgtype.UUID
	}
	var stats rerouteStats
	var changes []change

	for rows.Next() {
		var id pgtype.UUID
		var callID, title string
		var partiesJSON []byte
		if err := rows.Scan(&id, &callID, &title, &partiesJSON); err != nil {
			return stats, err
		}
		stats.scanned++

		var parties []gong.Party
		if err := json.Unmarshal(partiesJSON, &parties); err != nil {
			continue
		}
		newID, _, _, _, ok := lookup.SelectCompanyFromExternalParties(parties)
		if !ok || uuidEqual(newID, from) {
			continue
		}
		stats.changed++
		changes = append(changes, change{id: id, callID: callID, title: title, newID: newID})
		fmt.Printf("  call %s %q → %s\n", callID, trunc(title, 60), lookup.GetCompanyName(newID))
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	if commit {
		for _, c := range changes {
			if _, err := pool.Exec(ctx, `UPDATE gong_calls SET company_id = $1 WHERE id = $2`, c.newID, c.id); err != nil {
				return stats, fmt.Errorf("update gong_call %s: %w", c.callID, err)
			}
			stats.applied++
		}
	}
	fmt.Printf("  scanned=%d changed=%d applied=%d\n\n", stats.scanned, stats.changed, stats.applied)
	return stats, nil
}

func rerouteGmail(ctx context.Context, pool *pgxpool.Pool, lookup *google.DomainLookup, from pgtype.UUID, userDomain string, commit bool) (rerouteStats, error) {
	fmt.Println("--- gmail_emails ---")
	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(message_id, ''), COALESCE(from_address, ''),
		       COALESCE(to_addresses, '{}'::text[]),
		       COALESCE(cc_addresses, '{}'::text[]),
		       COALESCE(subject, '')
		FROM gmail_emails
		WHERE company_id = $1`, from)
	if err != nil {
		return rerouteStats{}, fmt.Errorf("query gmail_emails: %w", err)
	}
	defer rows.Close()

	type change struct {
		id    pgtype.UUID
		msgID string
		subj  string
		newID pgtype.UUID
	}
	var stats rerouteStats
	var changes []change

	for rows.Next() {
		var id pgtype.UUID
		var msgID, fromAddr, subject string
		var to, cc []string
		if err := rows.Scan(&id, &msgID, &fromAddr, &to, &cc, &subject); err != nil {
			return stats, err
		}
		stats.scanned++

		parsed := &google.ParsedEmail{From: fromAddr, To: to, CC: cc}
		domains := google.ExtractDomainsFromEmail(parsed)
		if google.IsAutomatedSender(fromAddr) {
			fromDomain := google.ExtractDomain(fromAddr)
			filtered := make([]string, 0, len(domains))
			for _, d := range domains {
				if d != fromDomain {
					filtered = append(filtered, d)
				}
			}
			domains = filtered
		}

		newID := lookup.FindCompanyByDomainsAndTitle(domains, userDomain, subject)
		if newID == nil || uuidEqual(*newID, from) {
			continue
		}
		stats.changed++
		changes = append(changes, change{id: id, msgID: msgID, subj: subject, newID: *newID})
		if stats.changed <= 10 || stats.changed%50 == 0 {
			fmt.Printf("  email %s %q → %s\n", msgID, trunc(subject, 60), lookup.GetCompanyName(*newID))
		}
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}
	if stats.changed > 10 {
		fmt.Printf("  ... (showed first 10 + every 50th of %d total changes)\n", stats.changed)
	}

	if commit {
		for _, c := range changes {
			if _, err := pool.Exec(ctx, `UPDATE gmail_emails SET company_id = $1 WHERE id = $2`, c.newID, c.id); err != nil {
				return stats, fmt.Errorf("update gmail_emails %s: %w", c.msgID, err)
			}
			stats.applied++
		}
	}
	fmt.Printf("  scanned=%d changed=%d applied=%d\n\n", stats.scanned, stats.changed, stats.applied)
	return stats, nil
}

func rerouteCalendar(ctx context.Context, pool *pgxpool.Pool, lookup *google.DomainLookup, from pgtype.UUID, userDomain string, commit bool) (rerouteStats, error) {
	fmt.Println("--- google_calendar_events ---")
	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(event_id, ''), COALESCE(title, ''), attendees
		FROM google_calendar_events
		WHERE company_id = $1`, from)
	if err != nil {
		return rerouteStats{}, fmt.Errorf("query calendar_events: %w", err)
	}
	defer rows.Close()

	type change struct {
		id    pgtype.UUID
		evID  string
		title string
		newID pgtype.UUID
	}
	var stats rerouteStats
	var changes []change

	for rows.Next() {
		var id pgtype.UUID
		var evID, title string
		var attendeesJSON []byte
		if err := rows.Scan(&id, &evID, &title, &attendeesJSON); err != nil {
			return stats, err
		}
		stats.scanned++

		var attendees []google.AttendeeInfo
		if len(attendeesJSON) > 0 {
			if err := json.Unmarshal(attendeesJSON, &attendees); err != nil {
				continue
			}
		}
		parsed := &google.ParsedEvent{Attendees: attendees}
		domains := google.ExtractExternalAttendeeDomains(parsed)
		newID := lookup.FindCompanyByDomainsAndTitle(domains, userDomain, title)
		if newID == nil || uuidEqual(*newID, from) {
			continue
		}
		stats.changed++
		changes = append(changes, change{id: id, evID: evID, title: title, newID: *newID})
		if stats.changed <= 10 || stats.changed%50 == 0 {
			fmt.Printf("  event %s %q → %s\n", evID, trunc(title, 60), lookup.GetCompanyName(*newID))
		}
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}
	if stats.changed > 10 {
		fmt.Printf("  ... (showed first 10 + every 50th of %d total changes)\n", stats.changed)
	}

	if commit {
		for _, c := range changes {
			if _, err := pool.Exec(ctx, `UPDATE google_calendar_events SET company_id = $1 WHERE id = $2`, c.newID, c.id); err != nil {
				return stats, fmt.Errorf("update calendar_event %s: %w", c.evID, err)
			}
			stats.applied++
		}
	}
	fmt.Printf("  scanned=%d changed=%d applied=%d\n\n", stats.scanned, stats.changed, stats.applied)
	return stats, nil
}

func rerouteZendesk(ctx context.Context, pool *pgxpool.Pool, lookup *zendesk.DomainLookup, from pgtype.UUID, commit bool) (rerouteStats, error) {
	fmt.Println("--- zendesk_tickets ---")
	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(ticket_id, ''), COALESCE(subject, ''), COALESCE(requester_email, '')
		FROM zendesk_tickets
		WHERE company_id = $1`, from)
	if err != nil {
		return rerouteStats{}, fmt.Errorf("query zendesk_tickets: %w", err)
	}
	defer rows.Close()

	type change struct {
		id      pgtype.UUID
		tixID   string
		subject string
		newID   pgtype.UUID
	}
	var stats rerouteStats
	var changes []change

	for rows.Next() {
		var id pgtype.UUID
		var tixID, subject, reqEmail string
		if err := rows.Scan(&id, &tixID, &subject, &reqEmail); err != nil {
			return stats, err
		}
		stats.scanned++
		if reqEmail == "" {
			continue
		}
		newID := lookup.FindCompanyByEmail(reqEmail)
		if newID == nil || uuidEqual(*newID, from) {
			continue
		}
		stats.changed++
		changes = append(changes, change{id: id, tixID: tixID, subject: subject, newID: *newID})
		fmt.Printf("  ticket %s %q → %s\n", tixID, trunc(subject, 60), lookup.GetCompanyName(*newID))
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	if commit {
		for _, c := range changes {
			if _, err := pool.Exec(ctx, `UPDATE zendesk_tickets SET company_id = $1 WHERE id = $2`, c.newID, c.id); err != nil {
				return stats, fmt.Errorf("update zendesk_ticket %s: %w", c.tixID, err)
			}
			stats.applied++
		}
	}
	fmt.Printf("  scanned=%d changed=%d applied=%d\n\n", stats.scanned, stats.changed, stats.applied)
	return stats, nil
}
