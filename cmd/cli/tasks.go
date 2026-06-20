package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/asana"
	"github.com/solo-io/customer360/internal/db"
)

func newTasksCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tasks",
		Short: "Task management commands",
	}

	cmd.AddCommand(newDeleteAllTasksCmd())
	return cmd
}

func newDeleteAllTasksCmd() *cobra.Command {
	var skipAsana bool
	var force bool

	cmd := &cobra.Command{
		Use:   "delete-all",
		Short: "Delete all tasks from database and Asana",
		Long: `Deletes all tasks from the local database and optionally from Asana.
This is a destructive operation and cannot be undone.`,
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
			if err != nil {
				logger.Error("failed to connect to database", "error", err)
				os.Exit(1)
			}
			defer pool.Close()

			queries := db.New(pool)

			// Get all tasks
			tasks, err := queries.ListAllTasks(ctx)
			if err != nil {
				logger.Error("failed to list tasks", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Found %d tasks to delete\n", len(tasks))

			if len(tasks) == 0 {
				fmt.Println("No tasks to delete")
				return
			}

			// Require confirmation unless --force is set
			if !force {
				fmt.Print("Are you sure you want to delete ALL tasks? This cannot be undone. (yes/no): ")
				reader := bufio.NewReader(os.Stdin)
				input, _ := reader.ReadString('\n')
				input = strings.TrimSpace(strings.ToLower(input))
				if input != "yes" {
					fmt.Println("Canceled")
					return
				}
			}

			// Delete from Asana first (if not skipped)
			if !skipAsana && cfg.AsanaToken != "" {
				fmt.Println("Deleting tasks from Asana...")

				client := asana.NewClient(cfg.AsanaToken, cfg.AsanaWorkspaceID, cfg.AsanaProjectID)

				deleted := 0
				failed := 0
				for _, task := range tasks {
					if task.AsanaGid.Valid && task.AsanaGid.String != "" {
						err := client.DeleteTask(ctx, task.AsanaGid.String)
						if err != nil {
							logger.Warn("failed to delete task from Asana",
								"asana_gid", task.AsanaGid.String,
								"error", err)
							failed++
						} else {
							deleted++
							if deleted%10 == 0 {
								fmt.Printf("  Deleted %d tasks from Asana...\n", deleted)
							}
						}
						// Rate limit: 150 requests per minute
						time.Sleep(500 * time.Millisecond)
					}
				}
				fmt.Printf("Deleted %d tasks from Asana (%d failed)\n", deleted, failed)
			} else if skipAsana {
				fmt.Println("Skipping Asana deletion (--skip-asana flag set)")
			} else {
				fmt.Println("Skipping Asana deletion (ASANA_TOKEN not set)")
			}

			// Delete from database
			fmt.Println("Deleting tasks from database...")
			result, err := pool.Exec(ctx, "DELETE FROM tasks")
			if err != nil {
				logger.Error("failed to delete tasks from database", "error", err)
				os.Exit(1)
			}

			fmt.Printf("Deleted %d tasks from database\n", result.RowsAffected())
			fmt.Println("Done!")
		},
	}

	cmd.Flags().BoolVar(&skipAsana, "skip-asana", false, "Skip deleting tasks from Asana")
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	return cmd
}
