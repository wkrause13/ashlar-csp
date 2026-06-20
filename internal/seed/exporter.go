package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isValidUUID checks if a string is a valid UUID format.
func isValidUUID(s string) bool {
	return uuidRegex.MatchString(s)
}

// ExportConfig controls what and how to export.
type ExportConfig struct {
	AccountIDs []string // explicit account IDs to export (overrides Count)
	Count      int      // number of diverse accounts to select
	OutputPath string   // directory to write SQL files
}

// Manifest records metadata about an export run.
type Manifest struct {
	ExportedAt time.Time        `json:"exported_at"`
	AccountIDs []string         `json:"account_ids"`
	RowCounts  map[string]int64 `json:"row_counts"`
}

// tableExport defines how to export and anonymize a single table.
type tableExport struct {
	table       string
	query       string
	skipColumns map[string]bool               // columns to exclude (e.g. search_vector, embedding)
	anonymize   func(col string, val any) any // optional per-column anonymizer
}

// Exporter reads from a source database and produces anonymized SQL INSERT files.
type Exporter struct {
	pool   *pgxpool.Pool
	anon   *Anonymizer
	logger *slog.Logger
}

// NewExporter creates a new Exporter.
func NewExporter(pool *pgxpool.Pool, logger *slog.Logger) *Exporter {
	return &Exporter{
		pool:   pool,
		anon:   NewAnonymizer(),
		logger: logger,
	}
}

// Export is the main export pipeline: select accounts, export each table, write SQL files.
func (e *Exporter) Export(ctx context.Context, cfg ExportConfig) (*Manifest, error) {
	accountIDs := cfg.AccountIDs

	// Validate provided account IDs to prevent SQL injection
	for _, id := range accountIDs {
		if !isValidUUID(id) {
			return nil, fmt.Errorf("invalid account UUID: %q", id)
		}
	}

	if len(accountIDs) == 0 {
		count := cfg.Count
		if count <= 0 {
			count = 20
		}
		ids, err := e.selectAccounts(ctx, count)
		if err != nil {
			return nil, fmt.Errorf("selecting accounts: %w", err)
		}
		accountIDs = ids
	}

	if len(accountIDs) == 0 {
		return nil, fmt.Errorf("no accounts found to export")
	}

	e.logger.Info("exporting accounts", "count", len(accountIDs))

	if err := os.MkdirAll(cfg.OutputPath, 0o750); err != nil {
		return nil, fmt.Errorf("creating output directory: %w", err)
	}

	manifest := &Manifest{
		ExportedAt: time.Now().UTC(),
		AccountIDs: accountIDs,
		RowCounts:  make(map[string]int64),
	}

	// Accumulate all SQL for the combined seed.sql file
	var combined strings.Builder
	combined.WriteString("-- Customer360 Seed Data\n")
	combined.WriteString(fmt.Sprintf("-- Generated: %s\n", manifest.ExportedAt.Format(time.RFC3339)))
	combined.WriteString(fmt.Sprintf("-- Accounts: %d\n", len(accountIDs)))
	combined.WriteString("-- Person-level data has been anonymized.\n\n")

	exports := e.buildTableExports(accountIDs)
	for _, te := range exports {
		sql, count, err := e.queryTable(ctx, te)
		if err != nil {
			return nil, fmt.Errorf("exporting table %s: %w", te.table, err)
		}
		manifest.RowCounts[te.table] = count
		if count == 0 {
			e.logger.Info("skipping empty table", "table", te.table)
			continue
		}

		// Write per-table file
		filePath := filepath.Join(cfg.OutputPath, te.table+".sql")
		if err := os.WriteFile(filePath, []byte(sql), 0o644); err != nil {
			return nil, fmt.Errorf("writing %s: %w", filePath, err)
		}

		// Accumulate for combined seed.sql
		combined.WriteString(sql)
		combined.WriteString("\n")

		e.logger.Info("exported table", "table", te.table, "rows", count)
	}

	// Write combined seed.sql (used by loader and embed)
	seedPath := filepath.Join(cfg.OutputPath, "seed.sql")
	if err := os.WriteFile(seedPath, []byte(combined.String()), 0o644); err != nil {
		return nil, fmt.Errorf("writing combined seed.sql: %w", err)
	}

	// Write manifest
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshaling manifest: %w", err)
	}
	manifestPath := filepath.Join(cfg.OutputPath, "manifest.json")
	if err := os.WriteFile(manifestPath, manifestJSON, 0o644); err != nil {
		return nil, fmt.Errorf("writing manifest: %w", err)
	}

	return manifest, nil
}

// selectAccounts picks diverse accounts spread across health statuses.
func (e *Exporter) selectAccounts(ctx context.Context, count int) ([]string, error) {
	query := buildAccountSelectionQuery(count)
	rows, err := e.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("querying accounts: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning account id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// buildAccountSelectionQuery generates SQL that selects accounts spread across
// health statuses, preferring accounts with the most interaction data.
func buildAccountSelectionQuery(count int) string {
	perStatus := count / 3
	remainder := count - (perStatus * 3)
	return fmt.Sprintf(`
WITH ranked AS (
    SELECT
        c.id,
        COALESCE(h.health_status, 'healthy') AS health_status,
        ROW_NUMBER() OVER (
            PARTITION BY COALESCE(h.health_status, 'healthy')
            ORDER BY (SELECT COUNT(*) FROM interactions i WHERE i.company_id = c.id) DESC
        ) AS rn
    FROM companies c
    LEFT JOIN account_health_status h ON c.id = h.company_id
    WHERE c.deleted_at IS NULL
)
SELECT id FROM ranked
WHERE (health_status = 'at_risk' AND rn <= %d)
   OR (health_status = 'needs_attention' AND rn <= %d)
   OR (health_status = 'healthy' AND rn <= %d)
LIMIT %d
`, perStatus, perStatus, perStatus+remainder, count)
}

// buildTableExports defines per-table export queries and anonymization rules.
func (e *Exporter) buildTableExports(accountIDs []string) []tableExport {
	idList := makeIDPlaceholders(accountIDs)
	anonName := func(_ string, val any) any {
		if s, ok := val.(string); ok {
			return e.anon.Name(s)
		}
		return val
	}
	anonEmail := func(_ string, val any) any {
		if s, ok := val.(string); ok {
			return e.anon.Email(s)
		}
		return val
	}
	anonText := func(_ string, val any) any {
		if s, ok := val.(string); ok {
			return e.anon.Text(s)
		}
		return val
	}
	anonJSON := func(_ any) any {
		return map[string]any{}
	}
	// preserveJSONKeys drops a JSON object down to a non-PII allowlist of keys.
	// Used where the payload is mostly sensitive but carries a discriminator the
	// app depends on (e.g. companies.raw->>'Type'). Anything not listed is
	// dropped, so it stays as safe as a full blank for everything else.
	preserveJSONKeys := func(val any, keys ...string) any {
		out := map[string]any{}
		if m, ok := val.(map[string]any); ok {
			for _, k := range keys {
				if v, exists := m[k]; exists {
					out[k] = v
				}
			}
		}
		return out
	}
	normalizeTextArray := func(val any) any {
		switch arr := val.(type) {
		case []string:
			return arr
		case []any:
			texts := make([]string, len(arr))
			for i, item := range arr {
				s, ok := item.(string)
				if !ok {
					return val
				}
				texts[i] = s
			}
			return texts
		default:
			return val
		}
	}

	companyAnon := func(col string, val any) any {
		switch col {
		case "raw":
			// Keep only the account Type discriminator (customer/prospect/...);
			// the rest of the Salesforce payload is PII-laden and dropped. The
			// app defines a customer as raw->>'Type' = 'customer' in ~12 query
			// files, so blanking raw entirely zeroes out every customer-scoped
			// view (portfolio totals, ARR, renewals, at-risk) in seed data.
			return preserveJSONKeys(val, "Type")
		case "owner_user_id":
			// Clear foreign key to users; users are not exported in seed data.
			return nil
		case "owner_name", "csm_owner", "cse_owner", "csa_owner":
			return anonName(col, val)
		case "owner_email":
			return anonEmail(col, val)
		case "cs_comments", "description", "legal_notes", "production_status_notes", "asset_notes":
			return anonText(col, val)
		}
		return val
	}

	return []tableExport{
		{
			table:     "companies",
			query:     fmt.Sprintf("SELECT * FROM companies WHERE id IN (%s)", idList),
			anonymize: companyAnon,
		},
		{
			table: "end_users",
			query: fmt.Sprintf("SELECT * FROM end_users WHERE company_id IN (%s)", idList),
			anonymize: func(col string, val any) any {
				switch col {
				case "first_name", "last_name":
					return anonName(col, val)
				case "email":
					return anonEmail(col, val)
				case "phone":
					return anonText(col, val)
				case "raw":
					return anonJSON(val)
				}
				return val
			},
		},
		{
			table: "interactions",
			query: fmt.Sprintf("SELECT * FROM interactions WHERE company_id IN (%s)", idList),
			anonymize: func(col string, val any) any {
				switch col {
				case "title", "preview":
					return anonText(col, val)
				}
				return val
			},
		},
		{
			table:       "interaction_chunks",
			query:       fmt.Sprintf("SELECT * FROM interaction_chunks WHERE company_id IN (%s)", idList),
			skipColumns: map[string]bool{"search_vector": true, "embedding": true},
			anonymize: func(col string, val any) any {
				switch col {
				case "content", "title":
					return anonText(col, val)
				case "speaker":
					return anonName(col, val)
				case "sentiment_quote", "external_sentiment_quote", "churn_evidence_quote":
					return anonText(col, val)
				case "topics", "churn_signals", "competitors_mentioned":
					return normalizeTextArray(val)
				}
				return val
			},
		},
		{
			table:       "zendesk_tickets",
			query:       fmt.Sprintf("SELECT * FROM zendesk_tickets WHERE company_id IN (%s)", idList),
			skipColumns: map[string]bool{"search_vector": true},
			anonymize: func(col string, val any) any {
				switch col {
				case "subject", "description":
					return anonText(col, val)
				case "requester_email":
					return anonEmail(col, val)
				case "requester_name", "assignee_name":
					return anonName(col, val)
				case "tags":
					return normalizeTextArray(val)
				}
				return val
			},
		},
		{
			table: "zendesk_ticket_comments",
			query: fmt.Sprintf(`SELECT ztc.* FROM zendesk_ticket_comments ztc
				JOIN zendesk_tickets zt ON ztc.ticket_id = zt.id
				WHERE zt.company_id IN (%s)`, idList),
			skipColumns: map[string]bool{"search_vector": true},
			anonymize: func(col string, val any) any {
				switch col {
				case "author_name":
					return anonName(col, val)
				case "author_email":
					return anonEmail(col, val)
				case "body", "html_body":
					return anonText(col, val)
				}
				return val
			},
		},
		{
			table: "opportunities",
			query: fmt.Sprintf("SELECT * FROM opportunities WHERE company_id IN (%s)", idList),
			anonymize: func(col string, val any) any {
				if col == "raw" {
					return anonJSON(val)
				}
				return val
			},
		},
		{
			table: "opportunity_line_items",
			query: fmt.Sprintf(`SELECT oli.* FROM opportunity_line_items oli
				JOIN opportunities o ON oli.opportunity_id = o.id
				WHERE o.company_id IN (%s)`, idList),
			anonymize: func(col string, val any) any {
				if col == "raw" {
					return anonJSON(val)
				}
				return val
			},
		},
		{
			table:       "gong_calls",
			query:       fmt.Sprintf("SELECT * FROM gong_calls WHERE company_id IN (%s)", idList),
			skipColumns: map[string]bool{"search_vector": true},
			anonymize: func(col string, val any) any {
				switch col {
				case "transcript":
					return anonJSON(val)
				case "brief", "ai_summary":
					return anonText(col, val)
				case "primary_user_email":
					return anonEmail(col, val)
				case "primary_user_name":
					return anonName(col, val)
				case "parties", "raw":
					return anonJSON(val)
				case "highlights":
					return normalizeTextArray(val)
				}
				return val
			},
		},
		{
			table: "gong_call_participants",
			query: fmt.Sprintf(`SELECT gcp.* FROM gong_call_participants gcp
				JOIN gong_calls gc ON gcp.gong_call_id = gc.id
				WHERE gc.company_id IN (%s)`, idList),
			anonymize: func(col string, val any) any {
				switch col {
				case "email":
					return anonEmail(col, val)
				case "name":
					return anonName(col, val)
				}
				return val
			},
		},
		{
			table: "github_issues",
			query: fmt.Sprintf("SELECT * FROM github_issues WHERE company_id IN (%s)", idList),
			anonymize: func(col string, val any) any {
				switch col {
				case "notes":
					return anonText(col, val)
				case "assignee_name":
					return anonName(col, val)
				case "raw":
					return anonJSON(val)
				case "tags":
					return normalizeTextArray(val)
				}
				return val
			},
		},
		{
			table: "tasks",
			query: fmt.Sprintf("SELECT * FROM tasks WHERE company_id IN (%s)", idList),
			anonymize: func(col string, val any) any {
				switch col {
				case "description":
					return anonText(col, val)
				case "raw":
					return anonJSON(val)
				case "tags":
					return normalizeTextArray(val)
				case "assignee_id":
					// Clear foreign key to users; users are not exported in seed data.
					return nil
				}
				return val
			},
		},
	}
}

// queryTable executes a table export query, applies anonymization, and returns INSERT SQL.
func (e *Exporter) queryTable(ctx context.Context, te tableExport) (string, int64, error) {
	rows, err := e.pool.Query(ctx, te.query)
	if err != nil {
		return "", 0, fmt.Errorf("querying %s: %w", te.table, err)
	}
	defer rows.Close()

	allColumns := fieldDescriptionsToNames(rows.FieldDescriptions())

	// Build filtered column list, excluding skipColumns (e.g. search_vector, embedding)
	var keepIdx []int
	var columns []string
	for i, col := range allColumns {
		if te.skipColumns != nil && te.skipColumns[col] {
			continue
		}
		keepIdx = append(keepIdx, i)
		columns = append(columns, col)
	}

	var allRows [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return "", 0, fmt.Errorf("scanning row in %s: %w", te.table, err)
		}
		// Filter to kept columns only
		filtered := make([]any, len(keepIdx))
		for j, idx := range keepIdx {
			filtered[j] = vals[idx]
		}
		if te.anonymize != nil {
			for j, col := range columns {
				filtered[j] = te.anonymize(col, filtered[j])
			}
		}
		allRows = append(allRows, filtered)
	}
	if err := rows.Err(); err != nil {
		return "", 0, fmt.Errorf("iterating %s: %w", te.table, err)
	}

	if len(allRows) == 0 {
		return "", 0, nil
	}

	sql := buildInsertSQL(te.table, columns, allRows)
	return sql, int64(len(allRows)), nil
}

// fieldDescriptionsToNames extracts column names from pgx field descriptions.
func fieldDescriptionsToNames(fds []pgconn.FieldDescription) []string {
	names := make([]string, len(fds))
	for i, fd := range fds {
		names[i] = fd.Name
	}
	return names
}

// buildInsertSQL generates INSERT ... ON CONFLICT DO NOTHING statements.
func buildInsertSQL(table string, columns []string, rows [][]any) string {
	if len(rows) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("-- Table: %s (%d rows)\n", table, len(rows)))

	for _, row := range rows {
		sb.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (", table, strings.Join(columns, ", ")))
		for i, val := range row {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(formatSQLValue(val))
		}
		sb.WriteString(") ON CONFLICT DO NOTHING;\n")
	}

	return sb.String()
}

// formatSQLValue converts a Go value to its SQL literal representation.
func formatSQLValue(v any) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case string:
		escaped := strings.ReplaceAll(val, "'", "''")
		return fmt.Sprintf("'%s'", escaped)
	case bool:
		if val {
			return "true"
		}
		return "false"
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%v", val)
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%v", val)
	case float32, float64:
		return fmt.Sprintf("%v", val)
	case time.Time:
		return fmt.Sprintf("'%s'", val.Format("2006-01-02 15:04:05.999999-07:00"))
	case map[string]any:
		jsonBytes, err := json.Marshal(val)
		if err != nil {
			return "'{}'::jsonb"
		}
		escaped := strings.ReplaceAll(string(jsonBytes), "'", "''")
		return fmt.Sprintf("'%s'::jsonb", escaped)
	case []any:
		jsonBytes, err := json.Marshal(val)
		if err != nil {
			return "'[]'::jsonb"
		}
		escaped := strings.ReplaceAll(string(jsonBytes), "'", "''")
		return fmt.Sprintf("'%s'::jsonb", escaped)
	case []string:
		if len(val) == 0 {
			return "ARRAY[]::text[]"
		}
		elements := make([]string, len(val))
		for i, s := range val {
			escaped := strings.ReplaceAll(s, "'", "''")
			elements[i] = fmt.Sprintf("'%s'", escaped)
		}
		return fmt.Sprintf("ARRAY[%s]::text[]", strings.Join(elements, ", "))
	case [16]byte:
		return fmt.Sprintf(
			"'%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x'",
			val[0], val[1], val[2], val[3],
			val[4], val[5],
			val[6], val[7],
			val[8], val[9],
			val[10], val[11], val[12], val[13], val[14], val[15],
		)
	case pgtype.Numeric:
		numericValue, err := val.Value()
		if err != nil || numericValue == nil {
			return "NULL"
		}
		s := fmt.Sprintf("%v", numericValue)
		if s == "NaN" || s == "Infinity" || s == "-Infinity" {
			return fmt.Sprintf("'%s'::numeric", s)
		}
		return s
	case []byte:
		return fmt.Sprintf("'\\x%x'", val)
	default:
		s := fmt.Sprintf("%v", val)
		escaped := strings.ReplaceAll(s, "'", "''")
		return fmt.Sprintf("'%s'", escaped)
	}
}

// makeIDPlaceholders generates a quoted, comma-separated UUID list for SQL IN clauses.
func makeIDPlaceholders(ids []string) string {
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = fmt.Sprintf("'%s'", id)
	}
	return strings.Join(quoted, ", ")
}
