package main

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/sync"
)

func newSalesforcePushCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "salesforce",
		Short: "Push local changes to Salesforce",
		Run: func(cmd *cobra.Command, args []string) {
			runSalesforcePush(cmd)
		},
	}
	return cmd
}

func runSalesforcePush(cmd *cobra.Command) {
	ctx := context.Background()

	pool := getPool(ctx)
	defer pool.Close()

	sfClient, err := getSalesforceClient(ctx)
	if err != nil {
		logger.Error("failed to create Salesforce client", "error", err)
		os.Exit(1)
	}

	tenantID := os.Getenv("TENANT_ID")
	if tenantID == "" {
		tenantID = sync.DefaultTenantID
	}
	logger.Info("starting push", "tenant", tenantID)

	engine := sync.NewEngine(sfClient, pool, logger, tenantID)

	if err := engine.PushToSalesforce(ctx, "Account"); err != nil {
		logger.Error("push failed", "error", err)
		os.Exit(1)
	}

	logger.Info("push completed successfully")
}
