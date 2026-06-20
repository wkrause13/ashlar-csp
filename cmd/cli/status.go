package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
)

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show sync status and cursors",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			rows, err := pool.Query(ctx, "SELECT object_name, last_modified_cursor, last_sync_at, records_synced, status, error_message FROM sync_cursors ORDER BY object_name")
			if err != nil {
				logger.Error("failed to query sync cursors", "error", err)
				os.Exit(1)
			}
			defer rows.Close()

			fmt.Println("Sync Status:")
			fmt.Println(strings.Repeat("-", 80))

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "Object\tStatus\tLast Modified Cursor\tLast Sync\tRecords Synced\tError")
			fmt.Fprintln(w, "------\t------\t--------------------\t---------\t--------------\t-----")

			for rows.Next() {
				var objectName string
				var lastModifiedCursor, lastSyncAt interface{}
				var recordsSynced int64
				var status string
				var errorMessage *string
				if err := rows.Scan(&objectName, &lastModifiedCursor, &lastSyncAt, &recordsSynced, &status, &errorMessage); err != nil {
					continue
				}
				var errorStr string
				if errorMessage != nil {
					errorStr = *errorMessage
				}
				fmt.Fprintf(w, "%s\t%s\t%v\t%v\t%d\t%s\n", objectName, status, lastModifiedCursor, lastSyncAt, recordsSynced, errorStr)
			}
			w.Flush()

			fmt.Println("\nRecord Counts:")
			fmt.Println(strings.Repeat("-", 40))

			tables := []string{"companies", "end_users", "opportunities", "assets", "tasks"}
			for _, table := range tables {
				var count int64
				err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&count)
				if err != nil {
					continue
				}
				fmt.Printf("%s: %d\n", table, count)
			}
		},
	}
}

func newResetCursorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reset-cursor [object]",
		Short: "Reset sync cursor for an object (or all if not specified)",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			pool := getPool(ctx)
			defer pool.Close()

			if len(args) == 0 {
				_, err := pool.Exec(ctx, "UPDATE sync_cursors SET last_modified_cursor = '1970-01-01T00:00:00Z', records_synced = 0")
				if err != nil {
					logger.Error("failed to reset cursors", "error", err)
					os.Exit(1)
				}
				fmt.Println("All sync cursors reset")
			} else {
				objectName := args[0]
				_, err := pool.Exec(ctx, "UPDATE sync_cursors SET last_modified_cursor = '1970-01-01T00:00:00Z', records_synced = 0 WHERE object_name = $1", objectName)
				if err != nil {
					logger.Error("failed to reset cursor", "error", err)
					os.Exit(1)
				}
				fmt.Printf("Sync cursor reset for %s\n", objectName)
			}
		},
	}
}

func getPool(ctx context.Context) *pgxpool.Pool {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	return pool
}
