package seed

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxSeedBatchBytes bounds how much SQL is sent to the server in a single
// protocol message. The full seed (~1.15GB) cannot be executed in one Exec —
// it exceeds Postgres's ~1GB message limit — so it is streamed in batches split
// on real statement boundaries. Kept well under the limit to also cap memory.
const maxSeedBatchBytes = 4 << 20 // 4 MiB

const (
	generatedSeedFile = "seed.sql"
	fallbackSeedFile  = "seed.placeholder.sql"
	postLoadFile      = "post_load.sql"
)

//go:embed *.sql
var embeddedSeed embed.FS

// LoadSQLFile reads a seed SQL file from disk.
func LoadSQLFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading seed file: %w", err)
	}
	return string(data), nil
}

// LoadEmbeddedSQL reads embedded seed data baked into the binary.
// It prefers generated seed.sql when present and falls back to placeholder seed data.
func LoadEmbeddedSQL() (string, error) {
	data, err := embeddedSeed.ReadFile(generatedSeedFile)
	if err == nil {
		return string(data), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("reading embedded %s: %w", generatedSeedFile, err)
	}

	data, err = embeddedSeed.ReadFile(fallbackSeedFile)
	if err != nil {
		return "", fmt.Errorf("reading embedded %s: %w", fallbackSeedFile, err)
	}
	return string(data), nil
}

// LoadIntoDB executes seed SQL against the given database pool within a
// transaction. The SQL is streamed to the server in statement-bounded batches
// so dumps of any size load (a single Exec of the full ~1.15GB seed exceeds
// Postgres's message limit). FK/trigger enforcement is disabled for the load
// when the connecting role permits it, because the export is not FK-ordered.
func LoadIntoDB(ctx context.Context, pool *pgxpool.Pool, sql string, logger *slog.Logger) error {
	logger.Info("loading seed data into database", "bytes", len(sql))

	disableFK, err := canDisableFKEnforcement(ctx, pool)
	if err != nil {
		return fmt.Errorf("checking role privileges: %w", err)
	}
	if !disableFK {
		logger.Warn("connecting role cannot disable FK enforcement (not a superuser); " +
			"load may fail if the seed is not FK-ordered")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if disableFK {
		// The seed is not FK-ordered (e.g. interaction_chunks ships before
		// interactions) and references account_goals rows it does not export,
		// so enforce-as-you-go would fail. Disable it for this transaction only.
		if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
			return fmt.Errorf("disabling FK/trigger enforcement: %w", err)
		}
	}

	if err := execSeedInBatches(ctx, tx, sql, logger); err != nil {
		return fmt.Errorf("executing seed SQL: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	// Apply idempotent post-load fixups (e.g. backfill the customer Type
	// discriminator that older anonymized dumps blanked out of companies.raw).
	if err := applyPostLoadFixups(ctx, pool, logger); err != nil {
		return fmt.Errorf("applying post-load fixups: %w", err)
	}

	// Refresh materialized views that depend on seeded data
	logger.Info("refreshing materialized views")
	if _, err := pool.Exec(ctx, "REFRESH MATERIALIZED VIEW account_health_status"); err != nil {
		logger.Warn("failed to refresh account_health_status (may not exist yet)", "error", err)
	}

	logger.Info("seed data loaded successfully")
	return nil
}

// applyPostLoadFixups runs the embedded post_load.sql against the database.
// The statements are idempotent and no-op against a correctly-exported seed, so
// this is safe to run on every load. Missing post_load.sql is not an error.
func applyPostLoadFixups(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	data, err := embeddedSeed.ReadFile(postLoadFile)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("reading embedded %s: %w", postLoadFile, err)
	}

	logger.Info("applying post-load seed fixups")
	if _, err := pool.Exec(ctx, string(data)); err != nil {
		return fmt.Errorf("executing %s: %w", postLoadFile, err)
	}
	return nil
}

// canDisableFKEnforcement reports whether the connecting role may set
// session_replication_role (requires superuser). On managed databases the app
// role often cannot, so the caller falls back to FK-enforced loading.
func canDisableFKEnforcement(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var isSuper bool
	if err := pool.QueryRow(ctx, "SELECT current_setting('is_superuser') = 'on'").Scan(&isSuper); err != nil {
		return false, err
	}
	return isSuper, nil
}

// execSeedInBatches executes the seed SQL on tx in batches that never exceed
// maxSeedBatchBytes, cutting only on real statement boundaries so no statement
// is ever split mid-way. A single statement larger than the threshold is sent
// as its own batch.
func execSeedInBatches(ctx context.Context, tx pgx.Tx, sql string, logger *slog.Logger) error {
	start := 0
	batches := 0
	exec := func(stmts string) error {
		if strings.TrimSpace(stmts) == "" {
			return nil
		}
		if _, err := tx.Exec(ctx, stmts); err != nil {
			return fmt.Errorf("batch %d: %w", batches, err)
		}
		batches++
		return nil
	}

	var loopErr error
	forEachStatementEnd(sql, func(end int) bool {
		if end-start < maxSeedBatchBytes {
			return true // keep accumulating
		}
		if err := exec(sql[start:end]); err != nil {
			loopErr = err
			return false
		}
		start = end
		return true
	})
	if loopErr != nil {
		return loopErr
	}
	// Flush any statements after the final batch boundary.
	if err := exec(sql[start:]); err != nil {
		return err
	}

	logger.Info("seed executed in batches", "batches", batches)
	return nil
}

// forEachStatementEnd calls fn with the exclusive end index just past each
// top-level ';' — one that is not inside a single-quoted string literal or a
// '--' line comment. Iteration stops early if fn returns false.
//
// This understands exactly what buildInsertSQL emits: standard single-quoted
// string literals (with ” escapes), ::cast text, and '--' line comments. It
// does not handle dollar-quoting or E” backslash escapes, which the exporter
// never produces (PostgreSQL runs with standard_conforming_strings on).
func forEachStatementEnd(sql string, fn func(end int) bool) {
	inString := false
	n := len(sql)
	for i := 0; i < n; i++ {
		c := sql[i]
		if inString {
			if c == '\'' {
				if i+1 < n && sql[i+1] == '\'' {
					i++ // doubled '' is an escaped quote, stay in string
					continue
				}
				inString = false
			}
			continue
		}
		switch c {
		case '\'':
			inString = true
		case '-':
			if i+1 < n && sql[i+1] == '-' {
				// Skip the rest of the comment line.
				j := i + 2
				for j < n && sql[j] != '\n' {
					j++
				}
				i = j
			}
		case ';':
			if !fn(i + 1) {
				return
			}
		}
	}
}

// splitSQLStatements splits seed SQL into individual trimmed, non-empty
// statements using the same boundary rules as the batch executor.
func splitSQLStatements(sql string) []string {
	var out []string
	start := 0
	forEachStatementEnd(sql, func(end int) bool {
		if s := strings.TrimSpace(sql[start:end]); s != "" {
			out = append(out, s)
		}
		start = end
		return true
	})
	if s := strings.TrimSpace(sql[start:]); s != "" {
		out = append(out, s)
	}
	return out
}
