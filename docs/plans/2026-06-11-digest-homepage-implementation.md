# Digest-First Homepage Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Rebuild the homepage around an inbox-style "what changed" digest of churn-risk interactions, escalations, and critical support tickets, grouped by account, with team-wide attributed acknowledgment.

**Architecture:** New `GET /api/digest` endpoint aggregates three existing signal sources concurrently (dashboard-handler pattern), partitions items into unacked/acked using a new `signal_acknowledgments` table, and groups by account in Go. Handlers stay thin over pure functions (the repo's API tests are table-driven unit tests, no DB harness). Frontend adds a `DigestSection` owning the top of `home.tsx`; existing dashboard content compresses below.

**Tech Stack:** Go 1.25 (net/http mux, pgx/v5, sqlc), PostgreSQL migration via golang-migrate, React 19 + TanStack Query v5 + Tailwind, Vitest + Testing Library.

**Design doc:** `docs/plans/2026-06-11-digest-homepage-design.md` — read it first.

**Working directory:** `/Users/wkrause/development/customer360/.worktrees/digest-homepage` (branch `feature/digest-homepage`). All commands run from here unless noted.

**Conventions reminders:**
- Never edit `internal/db/` (sqlc-generated). Queries go in `db/queries/*.sql`, then `make sqlc`.
- Migrations need both `.up.sql` and `.down.sql`, then `make migrate-sync` copies them to the embedded location `internal/migrate/migrations/`.
- Error wrapping: `fmt.Errorf("context: %w", err)`. Logging: `slog` style `s.logger.Error("msg", "error", err)`.
- The local DB must be running: `make db-up` if it isn't.

---

### Task 1: Migration — `signal_acknowledgments` table

**Files:**
- Create: `db/migrations/074_create_signal_acknowledgments.up.sql`
- Create: `db/migrations/074_create_signal_acknowledgments.down.sql`

(073 is the current highest migration; confirm with `ls db/migrations | sort | tail -2` and bump the number if something landed since.)

**Step 1: Write the up migration**

`db/migrations/074_create_signal_acknowledgments.up.sql`:

```sql
CREATE TABLE signal_acknowledgments (
    signal_type TEXT NOT NULL CHECK (signal_type IN ('churn_interaction', 'escalation', 'support_ticket')),
    signal_id   TEXT NOT NULL,
    user_id     UUID NOT NULL REFERENCES users(id),
    acked_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (signal_type, signal_id)
);

COMMENT ON TABLE signal_acknowledgments IS 'Team-wide digest acknowledgments: one row hides the signal for everyone; user_id/acked_at provide attribution.';
```

**Step 2: Write the down migration**

`db/migrations/074_create_signal_acknowledgments.down.sql`:

```sql
DROP TABLE IF EXISTS signal_acknowledgments;
```

**Step 3: Sync and apply**

```bash
make migrate-sync && make migrate-up
```

Expected: migration applies cleanly. Verify: `psql "$DATABASE_URL" -c '\d signal_acknowledgments'` shows the table (or use `docker exec` per `make db-up` setup).

**Step 4: Commit**

```bash
git add db/migrations/074_* internal/migrate/migrations/
git commit -m "feat(digest): add signal_acknowledgments table"
```

---

### Task 2: sqlc queries for acks and digest sources

**Files:**
- Create: `db/queries/signal_acknowledgments.sql`
- Create: `db/queries/digest.sql`

**Step 1: Write the ack queries**

`db/queries/signal_acknowledgments.sql`:

```sql
-- name: AcknowledgeSignal :execrows
INSERT INTO signal_acknowledgments (signal_type, signal_id, user_id)
VALUES ($1, $2, $3)
ON CONFLICT (signal_type, signal_id) DO NOTHING;

-- name: UnacknowledgeSignal :exec
DELETE FROM signal_acknowledgments
WHERE signal_type = $1 AND signal_id = $2;

-- name: ListSignalAcknowledgments :many
SELECT sa.signal_type, sa.signal_id, sa.acked_at,
       COALESCE(u.name, u.email) AS user_name
FROM signal_acknowledgments sa
JOIN users u ON u.id = sa.user_id;
```

`:execrows` on the insert lets the handler distinguish "newly acked" from "already acked" (both return 200, but it's useful for logging).

**Step 2: Write the digest source queries**

Before writing, open `db/queries/dashboard_time.sql:134-156` (`GetCriticalTicketsTimeFiltered`) and mirror its exact priority/status filter values — the lists below are believed correct but the existing query is the source of truth.

`db/queries/digest.sql`:

```sql
-- name: ListDigestCriticalTickets :many
SELECT zt.id, zt.ticket_id, zt.subject, zt.priority, zt.status,
       zt.zendesk_created_at, zt.zendesk_updated_at, zt.url,
       zt.company_id, c.name AS company_name
FROM zendesk_tickets zt
LEFT JOIN companies c ON c.id = zt.company_id
WHERE zt.priority IN ('urgent', 'high')
  AND zt.status IN ('new', 'open', 'pending', 'hold')
  AND zt.zendesk_updated_at >= @window_start::timestamptz
ORDER BY CASE zt.priority WHEN 'urgent' THEN 0 ELSE 1 END,
         zt.zendesk_updated_at DESC
LIMIT @lim::int;

-- name: ListDigestEscalations :many
SELECT id, signal_type, account_id, account_name, tier2_summary,
       escalated_at, verdict
FROM hermes_escalations
WHERE escalated_at >= @window_start::timestamptz
  AND (verdict IS NULL OR verdict <> 'false_positive')
ORDER BY escalated_at DESC
LIMIT @lim::int;
```

Churn interactions reuse the existing `GetPortfolioChurnRiskInteractions` — no new query.

**Step 3: Generate and build**

```bash
make sqlc && go build ./...
```

Expected: `internal/db/signal_acknowledgments.sql.go` and `internal/db/digest.sql.go` appear; build passes. If sqlc complains about column types, check the generated structs rather than guessing.

**Step 4: Commit**

```bash
git add db/queries/signal_acknowledgments.sql db/queries/digest.sql internal/db/
git commit -m "feat(digest): add ack and digest source queries"
```

---

### Task 3: Digest types + severity normalization (TDD)

**Files:**
- Create: `internal/api/digest_types.go`
- Create: `internal/api/digest_normalize.go`
- Test: `internal/api/digest_normalize_test.go`

**Step 1: Write the types**

`internal/api/digest_types.go`:

```go
package api

import "time"

const (
	SignalTypeChurn      = "churn_interaction"
	SignalTypeEscalation = "escalation"
	SignalTypeTicket     = "support_ticket"
)

// DigestSignal is the normalized shape for all three signal sources.
type DigestSignal struct {
	Type        string     `json:"type"`
	ID          string     `json:"id"`
	OccurredAt  time.Time  `json:"occurredAt"`
	Title       string     `json:"title"`
	Evidence    string     `json:"evidence,omitempty"`
	Severity    string     `json:"severity"` // critical | high | elevated
	Score       *float32   `json:"score,omitempty"`
	Link        string     `json:"link,omitempty"` // external URL (tickets); frontend derives internal routes
	CompanyID   string     `json:"companyId"`
	CompanyName string     `json:"companyName"`
	AckedBy     string     `json:"ackedBy,omitempty"`
	AckedAt     *time.Time `json:"ackedAt,omitempty"`

	// updatedAt drives the ticket re-surface rule; not serialized.
	updatedAt time.Time
}

type DigestAccount struct {
	CompanyID     string         `json:"companyId"`
	CompanyName   string         `json:"companyName"`
	WorstSeverity string         `json:"worstSeverity"`
	Signals       []DigestSignal `json:"signals"`
}

type DigestResponse struct {
	Accounts     []DigestAccount `json:"accounts"`
	Acknowledged []DigestSignal  `json:"acknowledged"`
	Warnings     []string        `json:"warnings,omitempty"`
}
```

**Step 2: Write the failing severity tests**

`internal/api/digest_normalize_test.go`:

```go
package api

import "testing"

func TestChurnSeverity(t *testing.T) {
	tests := []struct {
		name     string
		label    string
		score    float32
		expected string
	}{
		{"label critical wins", "critical", 0.5, "critical"},
		{"label high wins", "high", 0.9, "high"},
		{"label elevated wins", "elevated", 0.9, "elevated"},
		{"no label, score 0.8 is critical", "", 0.8, "critical"},
		{"no label, score 0.6 is high", "", 0.6, "high"},
		{"no label, score 0.4 is elevated", "", 0.4, "elevated"},
		{"unknown label falls back to score", "weird", 0.85, "critical"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := churnSeverity(tt.label, tt.score); got != tt.expected {
				t.Errorf("churnSeverity(%q, %v) = %q, want %q", tt.label, tt.score, got, tt.expected)
			}
		})
	}
}

func TestEscalationSeverity(t *testing.T) {
	tests := []struct {
		signalType string
		expected   string
	}{
		{"churn_risk", "critical"},
		{"negative_sentiment", "high"},
		{"renewal_at_risk", "high"},
		{"dormant", "elevated"},
		{"something_new", "elevated"},
	}
	for _, tt := range tests {
		t.Run(tt.signalType, func(t *testing.T) {
			if got := escalationSeverity(tt.signalType); got != tt.expected {
				t.Errorf("escalationSeverity(%q) = %q, want %q", tt.signalType, got, tt.expected)
			}
		})
	}
}

func TestTicketSeverity(t *testing.T) {
	tests := []struct {
		priority string
		expected string
	}{
		{"urgent", "critical"},
		{"high", "high"},
		{"normal", "elevated"},
		{"", "elevated"},
	}
	for _, tt := range tests {
		t.Run("priority_"+tt.priority, func(t *testing.T) {
			if got := ticketSeverity(tt.priority); got != tt.expected {
				t.Errorf("ticketSeverity(%q) = %q, want %q", tt.priority, got, tt.expected)
			}
		})
	}
}

func TestSeverityRank(t *testing.T) {
	if severityRank("critical") <= severityRank("high") ||
		severityRank("high") <= severityRank("elevated") {
		t.Error("severity ranks must order critical > high > elevated")
	}
}
```

**Step 3: Run tests to verify they fail**

```bash
go test ./internal/api -run 'TestChurnSeverity|TestEscalationSeverity|TestTicketSeverity|TestSeverityRank' -v
```

Expected: FAIL — `undefined: churnSeverity` etc.

**Step 4: Implement**

`internal/api/digest_normalize.go`:

```go
package api

// churnSeverity maps a churn interaction to digest severity. The stored
// label takes precedence; fall back to score thresholds matching the
// churn widget's selector (0.8 critical, 0.6 high).
func churnSeverity(label string, score float32) string {
	switch label {
	case "critical", "high", "elevated":
		return label
	}
	switch {
	case score >= 0.8:
		return "critical"
	case score >= 0.6:
		return "high"
	default:
		return "elevated"
	}
}

func escalationSeverity(signalType string) string {
	switch signalType {
	case "churn_risk":
		return "critical"
	case "negative_sentiment", "renewal_at_risk":
		return "high"
	default:
		return "elevated"
	}
}

func ticketSeverity(priority string) string {
	switch priority {
	case "urgent":
		return "critical"
	case "high":
		return "high"
	default:
		return "elevated"
	}
}

func severityRank(severity string) int {
	switch severity {
	case "critical":
		return 3
	case "high":
		return 2
	case "elevated":
		return 1
	default:
		return 0
	}
}
```

**Step 5: Run tests to verify they pass**

```bash
go test ./internal/api -run 'TestChurnSeverity|TestEscalationSeverity|TestTicketSeverity|TestSeverityRank' -v
```

Expected: PASS.

**Step 6: Commit**

```bash
git add internal/api/digest_types.go internal/api/digest_normalize.go internal/api/digest_normalize_test.go
git commit -m "feat(digest): normalized signal types and severity mapping"
```

---

### Task 4: Partition and grouping logic (TDD)

**Files:**
- Create: `internal/api/digest_partition.go`
- Test: `internal/api/digest_partition_test.go`

**Step 1: Write the failing tests**

`internal/api/digest_partition_test.go`:

```go
package api

import (
	"testing"
	"time"
)

func sig(typ, id, company string, severity string, occurred time.Time) DigestSignal {
	return DigestSignal{Type: typ, ID: id, CompanyID: company, CompanyName: company,
		Severity: severity, OccurredAt: occurred, updatedAt: occurred}
}

func TestPartitionSignals(t *testing.T) {
	now := time.Now()
	acks := map[string]ackInfo{
		ackKey(SignalTypeChurn, "i1"):  {UserName: "Will", AckedAt: now},
		ackKey(SignalTypeTicket, "t1"): {UserName: "Will", AckedAt: now.Add(-2 * time.Hour)},
		ackKey(SignalTypeTicket, "t2"): {UserName: "Will", AckedAt: now},
	}

	staleTicket := sig(SignalTypeTicket, "t1", "acme", "high", now.Add(-24*time.Hour))
	staleTicket.updatedAt = now.Add(-1 * time.Hour) // updated AFTER its ack -> re-surfaces
	freshAckedTicket := sig(SignalTypeTicket, "t2", "acme", "high", now.Add(-24*time.Hour))
	freshAckedTicket.updatedAt = now.Add(-3 * time.Hour) // updated BEFORE its ack -> stays hidden

	signals := []DigestSignal{
		sig(SignalTypeChurn, "i1", "acme", "critical", now),   // acked
		sig(SignalTypeChurn, "i2", "acme", "critical", now),   // not acked
		sig(SignalTypeEscalation, "e1", "globex", "high", now), // not acked
		staleTicket,
		freshAckedTicket,
	}

	unacked, acked := partitionSignals(signals, acks)

	if len(unacked) != 3 {
		t.Fatalf("unacked = %d signals, want 3", len(unacked))
	}
	if len(acked) != 2 {
		t.Fatalf("acked = %d signals, want 2", len(acked))
	}
	// Re-surfaced ticket must be in unacked
	found := false
	for _, s := range unacked {
		if s.ID == "t1" {
			found = true
		}
	}
	if !found {
		t.Error("ticket updated after ack should re-surface in unacked")
	}
	// Acked items carry attribution
	for _, s := range acked {
		if s.AckedBy == "" || s.AckedAt == nil {
			t.Errorf("acked signal %s missing attribution", s.ID)
		}
	}
}

func TestGroupByAccount(t *testing.T) {
	now := time.Now()
	signals := []DigestSignal{
		sig(SignalTypeChurn, "i1", "acme", "high", now.Add(-2*time.Hour)),
		sig(SignalTypeEscalation, "e1", "acme", "critical", now.Add(-5*time.Hour)),
		sig(SignalTypeTicket, "t1", "globex", "elevated", now),
	}

	accounts := groupByAccount(signals)

	if len(accounts) != 2 {
		t.Fatalf("got %d accounts, want 2", len(accounts))
	}
	// acme has a critical signal -> sorts first despite globex having newer signal
	if accounts[0].CompanyID != "acme" {
		t.Errorf("first account = %s, want acme (worst severity wins)", accounts[0].CompanyID)
	}
	if accounts[0].WorstSeverity != "critical" {
		t.Errorf("acme worstSeverity = %s, want critical", accounts[0].WorstSeverity)
	}
	// Within an account, signals sort newest first
	if accounts[0].Signals[0].ID != "i1" {
		t.Errorf("acme first signal = %s, want i1 (newest first)", accounts[0].Signals[0].ID)
	}
}

func TestGroupByAccountTieBreaksOnRecency(t *testing.T) {
	now := time.Now()
	signals := []DigestSignal{
		sig(SignalTypeChurn, "old", "acme", "high", now.Add(-10*time.Hour)),
		sig(SignalTypeChurn, "new", "globex", "high", now),
	}
	accounts := groupByAccount(signals)
	if accounts[0].CompanyID != "globex" {
		t.Errorf("equal severity should tie-break on most recent signal; got %s first", accounts[0].CompanyID)
	}
}
```

**Step 2: Run tests to verify they fail**

```bash
go test ./internal/api -run 'TestPartitionSignals|TestGroupByAccount' -v
```

Expected: FAIL — `undefined: ackInfo`, `partitionSignals`, etc.

**Step 3: Implement**

`internal/api/digest_partition.go`:

```go
package api

import (
	"sort"
	"time"
)

type ackInfo struct {
	UserName string
	AckedAt  time.Time
}

func ackKey(signalType, signalID string) string {
	return signalType + ":" + signalID
}

// partitionSignals splits signals into unacked and acked. Tickets whose
// updatedAt is newer than their ack re-surface as unacked: new activity
// means new information.
func partitionSignals(signals []DigestSignal, acks map[string]ackInfo) (unacked, acked []DigestSignal) {
	unacked = []DigestSignal{}
	acked = []DigestSignal{}
	for _, s := range signals {
		info, isAcked := acks[ackKey(s.Type, s.ID)]
		if isAcked && s.Type == SignalTypeTicket && s.updatedAt.After(info.AckedAt) {
			isAcked = false
		}
		if isAcked {
			s.AckedBy = info.UserName
			ackedAt := info.AckedAt
			s.AckedAt = &ackedAt
			acked = append(acked, s)
		} else {
			unacked = append(unacked, s)
		}
	}
	sort.Slice(acked, func(i, j int) bool {
		return acked[i].AckedAt.After(*acked[j].AckedAt)
	})
	return unacked, acked
}

// groupByAccount buckets signals per company, sorted by worst severity
// then most recent signal; signals within a card sort newest first.
func groupByAccount(signals []DigestSignal) []DigestAccount {
	byCompany := map[string]*DigestAccount{}
	order := []string{}
	for _, s := range signals {
		acct, ok := byCompany[s.CompanyID]
		if !ok {
			acct = &DigestAccount{CompanyID: s.CompanyID, CompanyName: s.CompanyName, Signals: []DigestSignal{}}
			byCompany[s.CompanyID] = acct
			order = append(order, s.CompanyID)
		}
		acct.Signals = append(acct.Signals, s)
	}

	accounts := make([]DigestAccount, 0, len(order))
	for _, id := range order {
		acct := byCompany[id]
		sort.Slice(acct.Signals, func(i, j int) bool {
			return acct.Signals[i].OccurredAt.After(acct.Signals[j].OccurredAt)
		})
		worst := "elevated"
		for _, s := range acct.Signals {
			if severityRank(s.Severity) > severityRank(worst) {
				worst = s.Severity
			}
		}
		acct.WorstSeverity = worst
		accounts = append(accounts, *acct)
	}

	sort.Slice(accounts, func(i, j int) bool {
		ri, rj := severityRank(accounts[i].WorstSeverity), severityRank(accounts[j].WorstSeverity)
		if ri != rj {
			return ri > rj
		}
		return accounts[i].Signals[0].OccurredAt.After(accounts[j].Signals[0].OccurredAt)
	})
	return accounts
}
```

**Step 4: Run tests to verify they pass**

```bash
go test ./internal/api -run 'TestPartitionSignals|TestGroupByAccount' -v
```

Expected: PASS.

**Step 5: Commit**

```bash
git add internal/api/digest_partition.go internal/api/digest_partition_test.go
git commit -m "feat(digest): partition (ack + ticket re-surface) and account grouping"
```

---

### Task 5: `GET /api/digest` handler

**Files:**
- Create: `internal/api/digest_handlers.go`
- Test: `internal/api/digest_handlers_test.go`
- Modify: `internal/api/server.go` (registerRoutes, around the sentiment routes ~line 700s)

**Step 1: Write the failing test for interval parsing**

`internal/api/digest_handlers_test.go`:

```go
package api

import (
	"testing"
	"time"
)

func TestParseDigestInterval(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected time.Duration
	}{
		{"default empty", "", 7 * 24 * time.Hour},
		{"24h", "24h", 24 * time.Hour},
		{"48h", "48h", 48 * time.Hour},
		{"7d", "7d", 7 * 24 * time.Hour},
		{"14d", "14d", 14 * 24 * time.Hour},
		{"garbage falls back to default", "lol", 7 * 24 * time.Hour},
		{"over cap clamps to 30d", "90d", 30 * 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDigestInterval(tt.input); got != tt.expected {
				t.Errorf("parseDigestInterval(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}
```

**Step 2: Run to verify it fails**

```bash
go test ./internal/api -run TestParseDigestInterval -v
```

Expected: FAIL — `undefined: parseDigestInterval`.

**Step 3: Implement the handler**

`internal/api/digest_handlers.go`. Structure (write it fully; conversion details for churn rows must mirror `handleGetPortfolioChurnRiskInteractions` in `internal/api/sentiment_reporting_handlers.go:1267-1390` — open that file and copy its row→struct conversions exactly, including pgtype unwrapping):

```go
package api

import (
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

var digestIntervalRe = regexp.MustCompile(`^(\d+)(h|d)$`)

// parseDigestInterval parses "24h"/"7d" style intervals; defaults to 7d,
// clamps to 30d so the digest stays bounded.
func parseDigestInterval(s string) time.Duration {
	const def = 7 * 24 * time.Hour
	const max = 30 * 24 * time.Hour
	m := digestIntervalRe.FindStringSubmatch(s)
	if m == nil {
		return def
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return def
	}
	d := time.Duration(n) * time.Hour
	if m[2] == "d" {
		d *= 24
	}
	if d > max {
		return max
	}
	return d
}

func (s *Server) handleGetDigest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	window := parseDigestInterval(r.URL.Query().Get("interval"))
	windowStart := time.Now().Add(-window)

	minScore := float32(0.5)
	if ms := r.URL.Query().Get("min_churn_score"); ms != "" {
		if parsed, err := strconv.ParseFloat(ms, 32); err == nil && parsed >= 0 && parsed <= 1 {
			minScore = float32(parsed)
		}
	}

	// Optional view cohort filter — same mechanism as handleCSMDashboard
	// (see dashboard_handlers.go:234-261): resolve view -> company ID set,
	// then filter signals in Go since all signals carry CompanyID.
	companyFilter := map[string]bool{}
	filterApplied := false
	if viewIDStr := r.URL.Query().Get("viewId"); viewIDStr != "" {
		viewID, err := parseUUID(viewIDStr)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "invalid viewId format")
			return
		}
		view, err := s.dashboardQueries.GetView(ctx, viewID)
		if err != nil {
			s.errorResponse(w, http.StatusBadRequest, "view not found")
			return
		}
		ids, applied, err := s.resolveViewToCompanyIDs(ctx, view.Config)
		if err != nil {
			s.logger.Error("failed to resolve view filter", "error", err)
			s.errorResponse(w, http.StatusBadRequest, "invalid view configuration")
			return
		}
		filterApplied = applied
		for _, id := range ids {
			companyFilter[uuidToString(id)] = true
		}
	}

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		signals  []DigestSignal
		warnings []string
		acks     = map[string]ackInfo{}
	)
	addWarning := func(msg string) {
		mu.Lock()
		warnings = append(warnings, msg)
		mu.Unlock()
	}
	addSignals := func(batch []DigestSignal) {
		mu.Lock()
		signals = append(signals, batch...)
		mu.Unlock()
	}

	wg.Add(4)

	go func() { // churn-risk interactions
		defer wg.Done()
		rows, err := s.queries.GetPortfolioChurnRiskInteractions(ctx, db.GetPortfolioChurnRiskInteractionsParams{
			// Mirror param construction from handleGetPortfolioChurnRiskInteractions,
			// using minScore and the window as a pgtype.Interval, limit 100.
		})
		if err != nil {
			s.logger.Error("digest: churn interactions failed", "error", err)
			addWarning("churn signals unavailable")
			return
		}
		batch := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			// Convert exactly as sentiment_reporting_handlers.go does; then:
			score := row.ChurnRiskScore
			batch = append(batch, DigestSignal{
				Type:        SignalTypeChurn,
				ID:          uuidToString(row.InteractionID),
				OccurredAt:  row.OccurredAt.Time,
				Title:       churnSignalTitle(row), // helper: joins churn_signals or falls back to label
				Evidence:    row.ChurnEvidenceQuote,
				Severity:    churnSeverity(row.ChurnRiskLabel.String, row.ChurnRiskScore),
				Score:       &score,
				CompanyID:   uuidToString(row.CompanyID),
				CompanyName: row.CompanyName.String,
				updatedAt:   row.OccurredAt.Time,
			})
		}
		addSignals(batch)
	}()

	go func() { // escalations
		defer wg.Done()
		rows, err := s.queries.ListDigestEscalations(ctx, db.ListDigestEscalationsParams{
			WindowStart: pgtype.Timestamptz{Time: windowStart, Valid: true},
			Lim:         100,
		})
		if err != nil {
			s.logger.Error("digest: escalations failed", "error", err)
			addWarning("escalations unavailable")
			return
		}
		batch := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			batch = append(batch, DigestSignal{
				Type:        SignalTypeEscalation,
				ID:          row.ID,
				OccurredAt:  row.EscalatedAt.Time,
				Title:       "Escalation: " + row.SignalType,
				Evidence:    row.Tier2Summary.String, // check generated type; may be plain string
				Severity:    escalationSeverity(row.SignalType),
				CompanyID:   uuidToString(row.AccountID),
				CompanyName: row.AccountName,
				updatedAt:   row.EscalatedAt.Time,
			})
		}
		addSignals(batch)
	}()

	go func() { // critical support tickets
		defer wg.Done()
		rows, err := s.queries.ListDigestCriticalTickets(ctx, db.ListDigestCriticalTicketsParams{
			WindowStart: pgtype.Timestamptz{Time: windowStart, Valid: true},
			Lim:         100,
		})
		if err != nil {
			s.logger.Error("digest: tickets failed", "error", err)
			addWarning("support tickets unavailable")
			return
		}
		batch := make([]DigestSignal, 0, len(rows))
		for _, row := range rows {
			batch = append(batch, DigestSignal{
				Type:        SignalTypeTicket,
				ID:          strconv.FormatInt(row.TicketID, 10), // check generated type
				OccurredAt:  row.ZendeskCreatedAt.Time,
				Title:       row.Subject.String, // check generated type
				Evidence:    row.Priority.String + " priority, " + row.Status.String,
				Severity:    ticketSeverity(row.Priority.String),
				Link:        row.Url.String,
				CompanyID:   uuidToString(row.CompanyID),
				CompanyName: row.CompanyName.String,
				updatedAt:   row.ZendeskUpdatedAt.Time,
			})
		}
		addSignals(batch)
	}()

	go func() { // acknowledgments
		defer wg.Done()
		rows, err := s.queries.ListSignalAcknowledgments(ctx)
		if err != nil {
			s.logger.Error("digest: acks failed", "error", err)
			addWarning("acknowledgment state unavailable")
			return
		}
		mu.Lock()
		for _, row := range rows {
			acks[ackKey(row.SignalType, row.SignalID)] = ackInfo{
				UserName: row.UserName,
				AckedAt:  row.AckedAt.Time,
			}
		}
		mu.Unlock()
	}()

	wg.Wait()

	if filterApplied {
		filtered := signals[:0]
		for _, sig := range signals {
			if companyFilter[sig.CompanyID] {
				filtered = append(filtered, sig)
			}
		}
		signals = filtered
	}

	unacked, acked := partitionSignals(signals, acks)
	resp := DigestResponse{
		Accounts:     groupByAccount(unacked),
		Acknowledged: acked,
		Warnings:     warnings,
	}
	s.jsonResponse(w, http.StatusOK, resp)
}
```

Implementation notes for the executor:
- The commented "mirror" sections are deliberate: open `sentiment_reporting_handlers.go:1267-1390` and copy the exact `GetPortfolioChurnRiskInteractionsParams` construction (pgtype.Interval from the window, source types nil for SQL defaults, limit 100) and row-field unwrapping. Generated field names/types in `internal/db/digest.sql.go` are the source of truth for `.String`/`.Time` access — adjust the snippets above to match, don't fight the generator.
- `churnSignalTitle` helper: `strings.Join(row.ChurnSignals, ", ")`, falling back to `"Churn risk signal"` when empty. Put it in `digest_normalize.go` with a small test if logic grows beyond one line.
- `uuidToString` and `parseUUID` already exist in this package (used by dashboard handlers).
- Severity-based default for `minScore` is 0.5 ("high+"), looser than the churn widget's 0.8 default — the digest's threshold selector lets users tighten it.

**Step 4: Register the route**

In `internal/api/server.go` `registerRoutes()`, next to the sentiment routes:

```go
// Digest (homepage)
s.mux.HandleFunc("GET /api/digest", s.handleGetDigest)
```

**Step 5: Build and run tests**

```bash
go build ./... && go test ./internal/api -run TestParseDigestInterval -v
```

Expected: build passes, test PASSES.

**Step 6: Smoke-test against local DB**

```bash
go build -o bin/api ./cmd/api && ./bin/api serve &
sleep 2
curl -s "http://localhost:8080/api/digest?interval=7d" | head -c 2000
kill %1
```

Expected: JSON with `accounts`, `acknowledged` keys (likely sparse with seed data; the shape is what matters). If auth middleware blocks anonymous requests, verify shape via a quick `go test` calling the handler with `httptest` instead, or grab a token the way you would for other endpoints.

**Step 7: Commit**

```bash
git add internal/api/digest_handlers.go internal/api/digest_handlers_test.go internal/api/server.go
git commit -m "feat(digest): GET /api/digest aggregation endpoint"
```

---

### Task 6: Ack / un-ack endpoints

**Files:**
- Modify: `internal/api/digest_handlers.go`
- Test: `internal/api/digest_handlers_test.go`
- Modify: `internal/api/server.go`

**Step 1: Write the failing validation test**

Append to `internal/api/digest_handlers_test.go`:

```go
func TestValidSignalType(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"churn_interaction", true},
		{"escalation", true},
		{"support_ticket", true},
		{"", false},
		{"tasks", false},
		{"CHURN_INTERACTION", false},
	}
	for _, tt := range tests {
		t.Run("type_"+tt.input, func(t *testing.T) {
			if got := validSignalType(tt.input); got != tt.expected {
				t.Errorf("validSignalType(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}
```

**Step 2: Run to verify it fails**

```bash
go test ./internal/api -run TestValidSignalType -v
```

Expected: FAIL — `undefined: validSignalType`.

**Step 3: Implement the handlers**

Append to `internal/api/digest_handlers.go`:

```go
func validSignalType(t string) bool {
	switch t {
	case SignalTypeChurn, SignalTypeEscalation, SignalTypeTicket:
		return true
	}
	return false
}

type ackRequest struct {
	SignalType string `json:"signalType"`
	SignalID   string `json:"signalId"`
}

func (s *Server) decodeAckRequest(w http.ResponseWriter, r *http.Request) (ackRequest, bool) {
	var req ackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return req, false
	}
	if !validSignalType(req.SignalType) || req.SignalID == "" {
		s.errorResponse(w, http.StatusBadRequest, "signalType must be churn_interaction|escalation|support_ticket and signalId is required")
		return req, false
	}
	return req, true
}

func (s *Server) handleAckSignal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req, ok := s.decodeAckRequest(w, r)
	if !ok {
		return
	}

	user := getUserFromContext(ctx)
	if user == nil {
		s.errorResponse(w, http.StatusUnauthorized, "authentication required")
		return
	}
	userID, err := s.queries.GetUserIDByEmail(ctx, user.Email)
	if err != nil {
		s.logger.Error("digest ack: user lookup failed", "error", err, "email", user.Email)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to resolve user")
		return
	}

	// ON CONFLICT DO NOTHING: races and double-clicks are idempotent;
	// first writer wins attribution.
	if _, err := s.queries.AcknowledgeSignal(ctx, db.AcknowledgeSignalParams{
		SignalType: req.SignalType,
		SignalID:   req.SignalID,
		UserID:     userID,
	}); err != nil {
		s.logger.Error("digest ack failed", "error", err, "signalType", req.SignalType, "signalID", req.SignalID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to acknowledge signal")
		return
	}
	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}

func (s *Server) handleUnackSignal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req, ok := s.decodeAckRequest(w, r)
	if !ok {
		return
	}
	if err := s.queries.UnacknowledgeSignal(ctx, db.UnacknowledgeSignalParams{
		SignalType: req.SignalType,
		SignalID:   req.SignalID,
	}); err != nil {
		s.logger.Error("digest unack failed", "error", err, "signalType", req.SignalType, "signalID", req.SignalID)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to un-acknowledge signal")
		return
	}
	s.jsonResponse(w, http.StatusOK, map[string]bool{"success": true})
}
```

Add `"encoding/json"` to imports. Check the generated `AcknowledgeSignalParams`/`GetUserIDByEmail` signatures in `internal/db/` and adjust field names/types (`UserID` will be `pgtype.UUID`).

**Step 4: Register routes**

```go
s.mux.HandleFunc("POST /api/digest/ack", s.handleAckSignal)
s.mux.HandleFunc("DELETE /api/digest/ack", s.handleUnackSignal)
```

**Step 5: Build, test, commit**

```bash
go build ./... && go test ./internal/api -run TestValidSignalType -v && go test ./internal/api
```

Expected: all PASS.

```bash
git add internal/api/digest_handlers.go internal/api/digest_handlers_test.go internal/api/server.go
git commit -m "feat(digest): ack/unack endpoints with attribution"
```

---

### Task 7: Frontend API types and client methods

**Files:**
- Modify: `web/src/api/types.ts`
- Modify: `web/src/api/client.ts`

**Step 1: Add types**

Append to `web/src/api/types.ts`:

```typescript
// Digest (homepage)
export type DigestSeverity = "critical" | "high" | "elevated";
export type DigestSignalType = "churn_interaction" | "escalation" | "support_ticket";

export interface DigestSignal {
  type: DigestSignalType;
  id: string;
  occurredAt: string;
  title: string;
  evidence?: string;
  severity: DigestSeverity;
  score?: number;
  link?: string;
  companyId: string;
  companyName: string;
  ackedBy?: string;
  ackedAt?: string;
}

export interface DigestAccount {
  companyId: string;
  companyName: string;
  worstSeverity: DigestSeverity;
  signals: DigestSignal[];
}

export interface DigestResponse {
  accounts: DigestAccount[];
  acknowledged: DigestSignal[];
  warnings?: string[];
}
```

**Step 2: Add client methods**

In `web/src/api/client.ts`, following the existing method style (match how `getCsmDashboard` builds query strings — read it first):

```typescript
getDigest(params: { interval?: string; minChurnScore?: number; viewId?: string }): Promise<DigestResponse> {
  const qs = new URLSearchParams();
  if (params.interval) qs.set("interval", params.interval);
  if (params.minChurnScore !== undefined) qs.set("min_churn_score", String(params.minChurnScore));
  if (params.viewId) qs.set("viewId", params.viewId);
  const suffix = qs.toString() ? `?${qs.toString()}` : "";
  return this.get<DigestResponse>(`/api/digest${suffix}`);
},

ackSignal(signalType: DigestSignalType, signalId: string): Promise<{ success: boolean }> {
  return this.post(`/api/digest/ack`, { signalType, signalId });
},

unackSignal(signalType: DigestSignalType, signalId: string): Promise<{ success: boolean }> {
  return this.delete(`/api/digest/ack`, { signalType, signalId });
},
```

If the ApiClient's `delete` helper doesn't accept a body, check its implementation and extend it the same way `post` handles bodies (or fall back to a generic `request` method if one exists).

**Step 3: Typecheck and commit**

```bash
cd web && npx tsc --noEmit && cd ..
git add web/src/api/types.ts web/src/api/client.ts
git commit -m "feat(digest): frontend types and client methods"
```

---

### Task 8: AccountSignalCard component (TDD)

**Files:**
- Create: `web/src/components/home/AccountSignalCard.tsx`
- Test: `web/src/components/home/AccountSignalCard.test.tsx`

**Step 1: Write the failing test**

`web/src/components/home/AccountSignalCard.test.tsx` (follow the `GlobalSearch.test.tsx` pattern — QueryClientProvider + MemoryRouter wrapper, `vi.mock` the api client):

```tsx
import { describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { AccountSignalCard } from "./AccountSignalCard";
import type { DigestAccount } from "@/api/types";

const account: DigestAccount = {
  companyId: "c1",
  companyName: "Acme Corp",
  worstSeverity: "critical",
  signals: [
    {
      type: "churn_interaction",
      id: "i1",
      occurredAt: new Date().toISOString(),
      title: "competitor_preference, formal_evaluation",
      evidence: "We're evaluating CompetitorX next quarter",
      severity: "critical",
      score: 0.85,
      companyId: "c1",
      companyName: "Acme Corp",
    },
    {
      type: "support_ticket",
      id: "42",
      occurredAt: new Date().toISOString(),
      title: "Prod gateway down",
      severity: "high",
      link: "https://example.zendesk.com/tickets/42",
      companyId: "c1",
      companyName: "Acme Corp",
    },
  ],
};

function renderCard(onAck = vi.fn(), onFalsePositive = vi.fn()) {
  render(
    <MemoryRouter>
      <AccountSignalCard account={account} onAck={onAck} onFalsePositive={onFalsePositive} />
    </MemoryRouter>,
  );
  return { onAck, onFalsePositive };
}

describe("AccountSignalCard", () => {
  it("renders company name and all signals", () => {
    renderCard();
    expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    expect(screen.getByText(/competitor_preference/)).toBeInTheDocument();
    expect(screen.getByText("Prod gateway down")).toBeInTheDocument();
  });

  it("fires onAck with signal identity", () => {
    const { onAck } = renderCard();
    const ackButtons = screen.getAllByRole("button", { name: /acknowledge/i });
    fireEvent.click(ackButtons[0]);
    expect(onAck).toHaveBeenCalledWith("churn_interaction", "i1");
  });

  it("shows false-positive action only on churn signals", () => {
    renderCard();
    expect(screen.getAllByRole("button", { name: /false positive/i })).toHaveLength(1);
  });
});
```

**Step 2: Run to verify it fails**

```bash
cd web && npx vitest run src/components/home/AccountSignalCard.test.tsx
```

Expected: FAIL — module not found.

**Step 3: Implement the component**

`web/src/components/home/AccountSignalCard.tsx`. Match the glass-card styling used by sibling components in `web/src/components/home/` (read `HighImpactAlerts.tsx` for severity color conventions before writing). Core structure:

```tsx
import { useNavigate } from "react-router-dom";
import type { DigestAccount, DigestSignal, DigestSignalType } from "@/api/types";
import { cn } from "@/lib/utils";
import { AlertTriangle, Flame, LifeBuoy, Check, ExternalLink } from "lucide-react";

interface Props {
  account: DigestAccount;
  onAck: (type: DigestSignalType, id: string) => void;
  onFalsePositive: (id: string) => void;
}

const severityStyles: Record<string, string> = {
  critical: "text-red-400 bg-red-500/10 ring-red-500/20",
  high: "text-amber-400 bg-amber-500/10 ring-amber-500/20",
  elevated: "text-yellow-300 bg-yellow-500/10 ring-yellow-500/20",
};

const typeIcons: Record<DigestSignalType, typeof Flame> = {
  churn_interaction: Flame,
  escalation: AlertTriangle,
  support_ticket: LifeBuoy,
};

function formatRelative(dateStr: string): string {
  const diffMs = Date.now() - new Date(dateStr).getTime();
  const hours = Math.floor(diffMs / 3600000);
  if (hours < 1) return "just now";
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}

export function AccountSignalCard({ account, onAck, onFalsePositive }: Props) {
  const navigate = useNavigate();

  const openSignal = (signal: DigestSignal) => {
    if (signal.type === "support_ticket" && signal.link) {
      window.open(signal.link, "_blank", "noopener");
    } else if (signal.type === "churn_interaction") {
      navigate(`/accounts/${signal.companyId}/sentiment`);
    } else {
      navigate(`/accounts/${signal.companyId}/overview`);
    }
  };

  return (
    <div className="glass-card rounded-xl overflow-hidden">
      <div className="flex items-center justify-between border-b border-border/50 px-5 py-3">
        <div className="flex items-center gap-2">
          <span className={cn("inline-flex h-2.5 w-2.5 rounded-full ring-1",
            severityStyles[account.worstSeverity])} />
          <h3 className="font-display font-semibold tracking-tight">{account.companyName}</h3>
        </div>
        <span className="text-xs text-muted-foreground">
          {account.signals.length} signal{account.signals.length !== 1 ? "s" : ""}
        </span>
      </div>
      <div className="divide-y divide-border/30">
        {account.signals.map((signal) => {
          const Icon = typeIcons[signal.type];
          return (
            <div key={`${signal.type}:${signal.id}`}
              className="group flex items-start gap-3 px-5 py-3 hover:bg-white/[0.02]">
              <div className={cn("mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-md ring-1",
                severityStyles[signal.severity])}>
                <Icon className="h-3.5 w-3.5" />
              </div>
              <div className="min-w-0 flex-1">
                <button onClick={() => openSignal(signal)}
                  className="text-left text-sm font-medium text-foreground/90 hover:text-foreground">
                  {signal.title}
                  {signal.type === "support_ticket" && signal.link && (
                    <ExternalLink className="ml-1 inline h-3 w-3 text-muted-foreground" />
                  )}
                </button>
                {signal.evidence && (
                  <p className="mt-0.5 text-xs text-muted-foreground line-clamp-2">"{signal.evidence}"</p>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <span className="text-xs text-muted-foreground whitespace-nowrap">
                  {formatRelative(signal.occurredAt)}
                </span>
                {signal.type === "churn_interaction" && (
                  <button onClick={() => onFalsePositive(signal.id)}
                    aria-label="False positive"
                    title="False positive"
                    className="rounded-md px-2 py-1 text-xs text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:bg-white/5">
                    False positive
                  </button>
                )}
                <button onClick={() => onAck(signal.type, signal.id)}
                  aria-label="Acknowledge"
                  title="Acknowledge"
                  className="rounded-md p-1.5 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:bg-emerald-500/10 hover:text-emerald-400">
                  <Check className="h-4 w-4" />
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
```

**Step 4: Run tests to verify they pass**

```bash
cd web && npx vitest run src/components/home/AccountSignalCard.test.tsx
```

Expected: 3 tests PASS. (If the hover-opacity classes hide buttons from the accessibility tree they won't — they don't; opacity classes don't remove elements. But if a test fails on button lookup, check `aria-label`s.)

**Step 5: Commit**

```bash
git add web/src/components/home/AccountSignalCard.tsx web/src/components/home/AccountSignalCard.test.tsx
git commit -m "feat(digest): AccountSignalCard component"
```

---

### Task 9: DigestSection component

**Files:**
- Create: `web/src/components/home/DigestSection.tsx`

**Step 1: Implement**

Owns its own query + mutations. Optimistic ack: remove the signal from cache immediately, roll back on error.

```tsx
import { useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { DigestResponse, DigestSignalType } from "@/api/types";
import { AccountSignalCard } from "./AccountSignalCard";
import { useDashboardFilters } from "@/hooks/useDashboardFilters";
import { ChevronDown, ChevronRight, Inbox, RotateCcw, Sparkles, TriangleAlert } from "lucide-react";
import { Loader2 } from "lucide-react";

const INTERVALS = [
  { value: "24h", label: "Last 24h" },
  { value: "48h", label: "Last 48h" },
  { value: "7d", label: "Last 7 days" },
  { value: "14d", label: "Last 14 days" },
];

const THRESHOLDS = [
  { value: 0.8, label: "Critical only" },
  { value: 0.6, label: "High+" },
  { value: 0.3, label: "Elevated+" },
];

export function DigestSection() {
  const { viewId } = useDashboardFilters();
  const [interval, setInterval] = useState("7d");
  const [minScore, setMinScore] = useState(0.6);
  const [showAcked, setShowAcked] = useState(false);
  const queryClient = useQueryClient();

  const queryKey = ["digest", { interval, minScore, viewId }];
  const { data, isLoading } = useQuery({
    queryKey,
    queryFn: () => api.getDigest({ interval, minChurnScore: minScore, viewId: viewId ?? undefined }),
    refetchInterval: 60000,
    placeholderData: keepPreviousData,
  });

  // Optimistic removal: take the signal out of its account card immediately.
  const ackMutation = useMutation({
    mutationFn: ({ type, id }: { type: DigestSignalType; id: string }) => api.ackSignal(type, id),
    onMutate: async ({ type, id }) => {
      await queryClient.cancelQueries({ queryKey });
      const previous = queryClient.getQueryData<DigestResponse>(queryKey);
      if (previous) {
        queryClient.setQueryData<DigestResponse>(queryKey, {
          ...previous,
          accounts: previous.accounts
            .map((a) => ({ ...a, signals: a.signals.filter((s) => !(s.type === type && s.id === id)) }))
            .filter((a) => a.signals.length > 0),
        });
      }
      return { previous };
    },
    onError: (_err, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(queryKey, context.previous);
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  const unackMutation = useMutation({
    mutationFn: ({ type, id }: { type: DigestSignalType; id: string }) => api.unackSignal(type, id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  const fpMutation = useMutation({
    mutationFn: (interactionId: string) => api.setChurnFalsePositive(interactionId, true),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  const unackedCount = data?.accounts.reduce((n, a) => n + a.signals.length, 0) ?? 0;

  return (
    <section className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/20 to-blue-500/10 ring-1 ring-violet-500/30">
            <Inbox className="h-4 w-4 text-violet-400" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-tight">What's new</h2>
            <p className="text-xs text-muted-foreground">
              {unackedCount} unacknowledged signal{unackedCount !== 1 ? "s" : ""}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <select value={minScore} onChange={(e) => setMinScore(Number(e.target.value))}
            className="rounded-md border border-border/50 bg-background px-2 py-1.5 text-xs">
            {THRESHOLDS.map((t) => (
              <option key={t.value} value={t.value}>{t.label}</option>
            ))}
          </select>
          <select value={interval} onChange={(e) => setInterval(e.target.value)}
            className="rounded-md border border-border/50 bg-background px-2 py-1.5 text-xs">
            {INTERVALS.map((i) => (
              <option key={i.value} value={i.value}>{i.label}</option>
            ))}
          </select>
        </div>
      </div>

      {/* Source warnings */}
      {data?.warnings && data.warnings.length > 0 && (
        <div className="flex items-center gap-2 rounded-lg bg-amber-500/10 px-3 py-2 text-xs text-amber-300 ring-1 ring-amber-500/20">
          <TriangleAlert className="h-3.5 w-3.5" />
          {data.warnings.join("; ")}
        </div>
      )}

      {/* Cards */}
      {isLoading && !data ? (
        <div className="flex justify-center py-10"><Loader2 className="h-5 w-5 animate-spin text-muted-foreground" /></div>
      ) : unackedCount === 0 ? (
        <div className="glass-card rounded-xl py-10 text-center">
          <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-emerald-500/10 ring-1 ring-emerald-500/20">
            <Sparkles className="h-5 w-5 text-emerald-400" />
          </div>
          <p className="text-sm text-muted-foreground">You're caught up</p>
          <p className="mt-1 text-xs text-muted-foreground/60">No unacknowledged signals in this window</p>
        </div>
      ) : (
        <div className="space-y-4">
          {data?.accounts.map((account) => (
            <AccountSignalCard key={account.companyId} account={account}
              onAck={(type, id) => ackMutation.mutate({ type, id })}
              onFalsePositive={(id) => fpMutation.mutate(id)} />
          ))}
        </div>
      )}

      {/* Acknowledged history */}
      {data && data.acknowledged.length > 0 && (
        <div>
          <button onClick={() => setShowAcked((v) => !v)}
            className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground">
            {showAcked ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
            Acknowledged ({data.acknowledged.length})
          </button>
          {showAcked && (
            <div className="mt-2 space-y-1">
              {data.acknowledged.map((s) => (
                <div key={`${s.type}:${s.id}`}
                  className="flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-xs text-muted-foreground hover:bg-white/[0.02]">
                  <span className="min-w-0 truncate">
                    <span className="font-medium text-foreground/70">{s.companyName}</span> — {s.title}
                  </span>
                  <span className="flex shrink-0 items-center gap-2">
                    acked by {s.ackedBy}{s.ackedAt ? `, ${new Date(s.ackedAt).toLocaleString()}` : ""}
                    <button onClick={() => unackMutation.mutate({ type: s.type, id: s.id })}
                      aria-label="Undo acknowledge" title="Undo"
                      className="rounded p-1 hover:bg-white/5 hover:text-foreground">
                      <RotateCcw className="h-3 w-3" />
                    </button>
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
```

Check the existing churn false-positive client method name in `web/src/api/client.ts` (the sentiment widget calls it — likely `setChurnFalsePositive(id, isFalsePositive)`) and match its real signature.

**Step 2: Typecheck and run existing tests**

```bash
cd web && npx tsc --noEmit && npx vitest run
```

Expected: clean typecheck, all tests pass.

**Step 3: Commit**

```bash
git add web/src/components/home/DigestSection.tsx
git commit -m "feat(digest): DigestSection with optimistic ack and acked history"
```

---

### Task 10: PortfolioHealthBanner compact variant

**Files:**
- Modify: `web/src/components/home/PortfolioHealthBanner.tsx`

**Step 1: Add a `compact` prop**

Read the component first. Add `compact?: boolean` to its props. When `compact`, render a single slim row instead of the full banner: total accounts, total ARR, and the three health counts (at-risk / needs-attention / healthy) as small color-coded chips, no large bar chart, `py-3` height. Keep the existing full rendering untouched when `compact` is absent. Reuse the existing number-formatting helpers in the file.

**Step 2: Verify**

```bash
cd web && npx tsc --noEmit
```

**Step 3: Commit**

```bash
git add web/src/components/home/PortfolioHealthBanner.tsx
git commit -m "feat(digest): compact variant of PortfolioHealthBanner"
```

---

### Task 11: Drop tasks from UpcomingSection

**Files:**
- Modify: `web/src/components/home/ActionRequiredSection.tsx`

**Step 1: Remove the tasks-due list**

In `ActionRequiredSection.tsx`:
- Delete the `actionItems.thisWeek.tasksDue.map(...)` block (lines ~119-148) and the `CheckSquare` import.
- Change `thisWeekCount` to `actionItems.thisWeek.renewalsInWindow` only (line ~68-69).
- Leave the renewals row, events section, and empty state as-is.

**Step 2: Verify and commit**

```bash
cd web && npx tsc --noEmit && npx vitest run
git add web/src/components/home/ActionRequiredSection.tsx
git commit -m "feat(digest): drop tasks list from Upcoming section"
```

---

### Task 12: Restructure home.tsx

**Files:**
- Modify: `web/src/pages/home.tsx`

**Step 1: Reorder the page**

New render order inside the non-empty-state branch:

```tsx
<>
  {/* What's new — the digest owns the page */}
  <DigestSection />

  {/* Compact portfolio strip */}
  <PortfolioHealthBanner summary={dashboard.portfolioSummary} compact />

  {/* Below the fold: condensed dashboard */}
  <div className="grid gap-6 lg:grid-cols-2">
    <UpcomingSection actionItems={dashboard.actionItems} />
    <RenewalsPipeline
      pipeline={dashboard.renewalsPipeline}
      sentimentPipeline={dashboard.sentimentRenewalsPipeline}
    />
  </div>

  {dashboard.healthMismatches && dashboard.healthMismatches.length > 0 && (
    <AssessmentDiscrepancies
      healthMismatches={dashboard.healthMismatches}
      allMismatches={dashboard.allMismatches}
    />
  )}

  <AtRiskAccountsTable accounts={dashboard.atRiskAccounts} />
</>
```

- Add `import { DigestSection } from '@/components/home/DigestSection'`.
- Remove the `HighImpactAlerts` import and usage (the digest supersedes it; the component file stays — it's not referenced elsewhere, but deleting it is not this task's job).
- Keep the dashboard query, loading/error/empty states, and decorative background untouched. Note the digest renders even when the dashboard query has data — they're independent queries.

**Step 2: Verify and commit**

```bash
cd web && npx tsc --noEmit && npx vitest run && npm run build
git add web/src/pages/home.tsx
git commit -m "feat(digest): digest-first homepage layout"
```

---

### Task 13: Full verification

**Step 1: Backend**

```bash
go build ./... && go test ./...
```

Expected: all pass.

**Step 2: Frontend**

```bash
cd web && npx tsc --noEmit && npx vitest run && npm run build
```

Expected: all pass, production build succeeds.

**Step 3: Manual smoke test**

```bash
make db-up && go build -o bin/api ./cmd/api && ./bin/api serve &
cd web && npm run dev
```

Open http://localhost:5174 and verify:
1. Homepage shows "What's new" digest at top (likely sparse with local seed data — empty state "You're caught up" is acceptable).
2. Interval/threshold selectors refetch.
3. If any signal exists: acknowledge removes it instantly; "Acknowledged (N)" section shows it with your name; undo restores it.
4. Compact portfolio strip renders; Upcoming shows no tasks; renewals/at-risk/discrepancies render below; no HighImpactAlerts section.
5. Sentiment-reporting page's churn widget still works unchanged.

**Step 4: Final review**

Use superpowers:requesting-code-review before merging. Then superpowers:finishing-a-development-branch.
