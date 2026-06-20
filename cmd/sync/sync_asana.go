package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/asana"
)

var githubIssues bool

func newAsanaSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "asana",
		Short: "Sync tasks from Asana",
		Run:   runAsanaSync,
	}
	cmd.Flags().BoolVar(&githubIssues, "github-issues", false, "Sync GitHub issues from Asana (uses ASANA_GITHUB_ISSUES_PROJECT_ID)")
	return cmd
}

func runAsanaSync(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	// Validate base Asana config (token and workspace are always required)
	if cfg.AsanaToken == "" {
		logger.Error("ASANA_TOKEN is required")
		fmt.Println("Please set ASANA_TOKEN environment variable")
		os.Exit(1)
	}
	if cfg.AsanaWorkspaceID == "" {
		logger.Error("ASANA_WORKSPACE_ID is required")
		fmt.Println("Please set ASANA_WORKSPACE_ID environment variable")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := getQueries(pool)

	if githubIssues {
		// Sync GitHub issues from Asana
		if cfg.AsanaGithubIssuesProjectID == "" {
			logger.Error("ASANA_GITHUB_ISSUES_PROJECT_ID is required for GitHub issues sync")
			fmt.Println("Please set ASANA_GITHUB_ISSUES_PROJECT_ID environment variable")
			os.Exit(1)
		}

		client := asana.NewClient(cfg.AsanaToken, cfg.AsanaWorkspaceID, cfg.AsanaGithubIssuesProjectID)
		syncer := asana.NewGithubIssuesSyncer(client, queries, logger)

		fmt.Printf("Syncing GitHub issues from Asana project %s...\n", cfg.AsanaGithubIssuesProjectID)

		result, err := syncer.Sync(ctx)
		if err != nil {
			logger.Error("GitHub issues sync failed", "error", err)
			os.Exit(1)
		}

		fmt.Printf("\nGitHub issues sync complete:\n")
		fmt.Printf("  Issues pulled:    %d\n", result.IssuesPulled)
		fmt.Printf("  Issues linked:    %d (matched to companies)\n", result.IssuesLinked)
		fmt.Printf("  Issues skipped:   %d (no customer value)\n", result.IssuesSkipped)
		fmt.Printf("  Errors:           %d\n", result.Errors)
		return
	}

	// Regular Asana task sync - validate project ID
	if cfg.AsanaProjectID == "" {
		logger.Error("ASANA_PROJECT_ID is required for regular Asana sync")
		fmt.Println("Please set ASANA_PROJECT_ID environment variable")
		os.Exit(1)
	}

	client := asana.NewClient(cfg.AsanaToken, cfg.AsanaWorkspaceID, cfg.AsanaProjectID)
	syncer := asana.NewSyncer(client, queries, logger)

	fmt.Printf("Syncing tasks with Asana project %s...\n", cfg.AsanaProjectID)

	result, err := syncer.Sync(ctx)
	if err != nil {
		logger.Error("Asana sync failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nAsana sync complete:\n")
	fmt.Printf("  Tasks pulled:    %d\n", result.TasksPulled)
	fmt.Printf("  Tasks linked:    %d (matched to companies)\n", result.TasksLinked)
	fmt.Printf("  Tasks pushed:    %d\n", result.TasksPushed)
	fmt.Printf("  Tasks created:   %d (new in Asana)\n", result.TasksCreated)
	fmt.Printf("  Tasks updated:   %d (updated in Asana)\n", result.TasksUpdated)
	fmt.Printf("  Errors:          %d\n", result.Errors)
}
