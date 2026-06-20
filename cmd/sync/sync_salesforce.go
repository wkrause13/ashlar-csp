package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/salesforce"
	"github.com/solo-io/customer360/internal/sync"
)

func newSalesforceSyncCmd() *cobra.Command {
	var syncAll bool
	var objects []string

	cmd := &cobra.Command{
		Use:   "salesforce",
		Short: "Sync data from Salesforce",
		Run: func(cmd *cobra.Command, args []string) {
			runSalesforceSync(cmd, syncAll, objects)
		},
	}
	cmd.Flags().BoolVar(&syncAll, "all", false, "Sync all objects")
	cmd.Flags().StringSliceVar(&objects, "objects", nil, "Specific objects to sync")
	return cmd
}

func runSalesforceSync(cmd *cobra.Command, syncAll bool, objects []string) {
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
	logger.Info("starting sync", "tenant", tenantID)

	engine := sync.NewEngine(sfClient, pool, logger, tenantID)

	if syncAll {
		if err := engine.SyncAll(ctx); err != nil {
			logger.Error("sync failed", "error", err)
			os.Exit(1)
		}
	} else if len(objects) > 0 {
		for _, obj := range objects {
			if err := engine.SyncObject(ctx, obj); err != nil {
				logger.Error("sync failed", "object", obj, "error", err)
			}
		}
	} else {
		if err := engine.SyncObject(ctx, "Account"); err != nil {
			logger.Error("sync failed", "error", err)
			os.Exit(1)
		}
	}

	logger.Info("sync completed successfully")
}

func getSalesforceClient(ctx context.Context) (*salesforce.Client, error) {
	if cfg.UseSalesforceCLI() {
		logger.Info("using Salesforce CLI credentials", "org", cfg.SFOrgAlias)
		client, err := salesforce.NewClientFromCLI(ctx, cfg.SFOrgAlias)
		if err != nil {
			return nil, fmt.Errorf("creating client from SF CLI: %w", err)
		}
		logger.Info("authenticated via Salesforce CLI", "instance", client.GetInstanceURL())
		return client, nil
	}

	if err := cfg.ValidateSalesforce(); err != nil {
		return nil, fmt.Errorf("Salesforce config invalid: %w", err)
	}

	client := salesforce.NewClient(
		cfg.SFLoginURL,
		cfg.SFClientID,
		cfg.SFClientSecret,
		cfg.SFUsername,
		cfg.SFPassword,
		cfg.SFSecurityToken,
		cfg.SFAPIVersion,
	)

	logger.Info("authenticating to Salesforce via OAuth...")
	if err := client.Authenticate(ctx); err != nil {
		return nil, fmt.Errorf("Salesforce authentication failed: %w", err)
	}
	logger.Info("authenticated to Salesforce", "instance", client.GetInstanceURL())

	return client, nil
}
