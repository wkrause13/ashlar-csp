package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/agent/teamminer"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/openai"
)

func newMineTeamsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mine-teams",
		Short: "Refresh account_teams using a Fireworks-hosted model + MCP tools",
		Long: `mine-teams runs a tool-using agent (Kimi K2.6 by default) that:
  1. Connects to a customer360 MCP server.
  2. Loads each in-scope account's existing teams + top contacts.
  3. Mines call/email/calendar evidence for incremental updates.
  4. Adds, removes, promotes, archives, or creates teams accordingly.

Designed for unsupervised quarterly runs. The first quarters should use
--dry-run-writes so the model's intent can be reviewed without mutations.`,
		RunE: runMineTeams,
	}

	cmd.Flags().Float64("scope-arr-min", 0, "Minimum customer ARR (USD) for an account to be in scope")
	cmd.Flags().Int("stale-days", 90, "Only mine accounts whose last_reviewed_at is older than this (or null)")
	cmd.Flags().Int("max-accounts", 0, "Cap accounts processed per run (0 = unlimited)")
	cmd.Flags().Int("max-turns", 30, "Max chat turns per account before bailing")
	cmd.Flags().Int("max-tool-calls", 200, "Max tool calls per account (safety net)")
	cmd.Flags().Float64("temperature", 0.2, "Model temperature")
	cmd.Flags().String("model", "accounts/fireworks/models/kimi-k2p6", "Fireworks model ID")
	cmd.Flags().String("openai-base", "https://api.fireworks.ai/inference/v1", "OpenAI-compatible API base URL")
	cmd.Flags().String("fireworks-key", "", "API key (falls back to $FIREWORKS_API_KEY)")
	cmd.Flags().String("mcp-url", "http://localhost:8081/mcp", "MCP server endpoint")
	cmd.Flags().String("mcp-auth", "", "Bearer token for MCP server (falls back to $C360_API_KEY)")
	cmd.Flags().StringSlice("account-id", nil, "Restrict to specific company UUIDs (repeatable; bypasses scope-arr-min/stale-days)")
	cmd.Flags().Bool("dry-run-writes", false, "Intercept write tools and feed synthetic OK results to the model")
	return cmd
}

func runMineTeams(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	model, _ := cmd.Flags().GetString("model")
	openaiBase, _ := cmd.Flags().GetString("openai-base")
	fwKey, _ := cmd.Flags().GetString("fireworks-key")
	mcpURL, _ := cmd.Flags().GetString("mcp-url")
	mcpAuth, _ := cmd.Flags().GetString("mcp-auth")
	scopeARRMin, _ := cmd.Flags().GetFloat64("scope-arr-min")
	staleDays, _ := cmd.Flags().GetInt("stale-days")
	maxAccounts, _ := cmd.Flags().GetInt("max-accounts")
	maxTurns, _ := cmd.Flags().GetInt("max-turns")
	maxToolCalls, _ := cmd.Flags().GetInt("max-tool-calls")
	temperature, _ := cmd.Flags().GetFloat64("temperature")
	accountIDs, _ := cmd.Flags().GetStringSlice("account-id")
	dryRunWrites, _ := cmd.Flags().GetBool("dry-run-writes")

	if fwKey == "" {
		fwKey = os.Getenv("FIREWORKS_API_KEY")
	}
	if fwKey == "" {
		return errors.New("fireworks api key required: pass --fireworks-key or set FIREWORKS_API_KEY")
	}
	if mcpAuth == "" {
		mcpAuth = os.Getenv("C360_API_KEY")
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connecting to db: %w", err)
	}
	defer pool.Close()
	queries := db.New(pool)

	accounts, err := selectAccounts(ctx, queries, accountIDs, scopeARRMin, staleDays)
	if err != nil {
		return fmt.Errorf("selecting accounts: %w", err)
	}
	if maxAccounts > 0 && len(accounts) > maxAccounts {
		accounts = accounts[:maxAccounts]
	}
	logger.Info("mine-teams: scope resolved",
		"accounts", len(accounts), "dry_run_writes", dryRunWrites, "model", model)
	if len(accounts) == 0 {
		return nil
	}

	// Wire MCP client (Streamable HTTP).
	mcpHTTP := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &bearerInjector{base: http.DefaultTransport, token: mcpAuth},
	}
	transport := &mcpsdk.StreamableClientTransport{
		Endpoint:   mcpURL,
		HTTPClient: mcpHTTP,
	}
	mcpClient := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "team-miner", Version: "1.0.0"}, nil)
	session, err := mcpClient.Connect(ctx, transport, nil)
	if err != nil {
		return fmt.Errorf("mcp connect: %w", err)
	}
	defer session.Close()

	oai := openai.NewClient(openaiBase, fwKey)
	agent := teamminer.NewAgent(oai, session, teamminer.Config{
		Model:             model,
		MaxTurnsPerAccnt:  maxTurns,
		MaxToolCallsTotal: maxToolCalls,
		Temperature:       temperature,
		DryRunWrites:      dryRunWrites,
	}, logger)
	if err := agent.Init(ctx); err != nil {
		return fmt.Errorf("agent init: %w", err)
	}

	var totalLive, totalDry, totalErrs int
	var totalPrompt, totalCompletion int

	for _, acct := range accounts {
		res := agent.Run(ctx, teamminer.AccountInput{
			CompanyID:    acct.id,
			AccountName:  acct.name,
			LastReviewed: acct.lastReviewed,
		})
		totalLive += res.WriteCallsLive
		totalDry += res.WriteCallsDry
		totalPrompt += res.PromptTokens
		totalCompletion += res.CompletionToks

		switch {
		case res.Err != nil:
			totalErrs++
			fmt.Printf("ERR  %-40s turns=%d tools=%d error=%v\n",
				trunc(acct.name, 40), res.Turns, res.ToolCalls, res.Err)
		case res.HitTurnCap:
			fmt.Printf("CAP  %-40s turns=%d tools=%d (hit max-turns)\n",
				trunc(acct.name, 40), res.Turns, res.ToolCalls)
		default:
			fmt.Printf("OK   %-40s turns=%d tools=%d writes_live=%d writes_dry=%d\n     summary: %s\n",
				trunc(acct.name, 40), res.Turns, res.ToolCalls, res.WriteCallsLive, res.WriteCallsDry,
				trunc(strings.ReplaceAll(res.FinalSummary, "\n", " "), 200))
		}

		// Mark reviewed only when something completed without errors AND we
		// actually allowed writes through. Dry-run runs deliberately skip
		// the timestamp so the next run still picks the account up.
		if res.Err == nil && !res.HitTurnCap && !dryRunWrites {
			if err := queries.MarkTeamReviewedByCompany(ctx, db.MarkTeamReviewedByCompanyParams{
				CompanyID:       mustUUID(acct.id),
				UpdatedByUserID: pgtype.UUID{}, // service-account marker
			}); err != nil {
				logger.Warn("MarkTeamReviewedByCompany failed", "company_id", acct.id, "error", err)
			}
		}
	}

	logger.Info("mine-teams: done",
		"accounts", len(accounts),
		"errors", totalErrs,
		"writes_live", totalLive,
		"writes_dry", totalDry,
		"prompt_tokens", totalPrompt,
		"completion_tokens", totalCompletion)
	return nil
}

type accountRow struct {
	id           string
	name         string
	lastReviewed *time.Time
}

func selectAccounts(ctx context.Context, q *db.Queries, ids []string, arrMin float64, staleDays int) ([]accountRow, error) {
	rows, err := q.SelectMineableAccounts(ctx, db.SelectMineableAccountsParams{
		MinArr:    numericFromFloat(arrMin),
		StaleDays: pgtype.Int4{Int32: int32(staleDays), Valid: true},
		Ids:       toUUIDs(ids),
	})
	if err != nil {
		return nil, err
	}
	out := make([]accountRow, 0, len(rows))
	for _, r := range rows {
		ar := accountRow{id: formatUUID(r.ID), name: stringOrEmpty(r.Name)}
		if r.LastReviewedAt.Valid {
			t := r.LastReviewedAt.Time
			ar.lastReviewed = &t
		}
		out = append(out, ar)
	}
	return out, nil
}

func toUUIDs(ss []string) []pgtype.UUID {
	out := make([]pgtype.UUID, 0, len(ss))
	for _, s := range ss {
		var u pgtype.UUID
		if err := u.Scan(strings.TrimSpace(s)); err == nil {
			out = append(out, u)
		}
	}
	return out
}

func mustUUID(s string) pgtype.UUID {
	var u pgtype.UUID
	_ = u.Scan(s)
	return u
}

// bearerInjector wraps an http.RoundTripper and adds an Authorization header
// to every outgoing request when the token is non-empty.
type bearerInjector struct {
	base  http.RoundTripper
	token string
}

func (b *bearerInjector) RoundTrip(req *http.Request) (*http.Response, error) {
	if b.token != "" && req.Header.Get("Authorization") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+b.token)
	}
	return b.base.RoundTrip(req)
}
