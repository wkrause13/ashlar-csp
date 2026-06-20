package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/salesforce"
)

func newSalesforceCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "salesforce",
		Short: "Salesforce utility commands",
	}

	describeCmd := &cobra.Command{
		Use:   "describe [SObject]",
		Short: "Describe a Salesforce SObject to see field API names",
		Args:  cobra.MaximumNArgs(1),
		Run:   runDescribe,
	}
	describeCmd.Flags().Bool("json", false, "Output raw JSON")
	describeCmd.Flags().String("filter", "", "Filter fields by label (case-insensitive)")

	listObjectsCmd := &cobra.Command{
		Use:   "list-objects",
		Short: "List all queryable Salesforce objects",
		Run:   runListObjects,
	}
	listObjectsCmd.Flags().Bool("custom", false, "Show only custom objects")

	cmd.AddCommand(describeCmd)
	cmd.AddCommand(listObjectsCmd)
	return cmd
}

func getSalesforceClient(ctx context.Context) (*salesforce.Client, error) {
	if cfg.UseSalesforceCLI() {
		client, err := salesforce.NewClientFromCLI(ctx, cfg.SFOrgAlias)
		if err != nil {
			return nil, fmt.Errorf("creating client from SF CLI: %w", err)
		}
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

	if err := client.Authenticate(ctx); err != nil {
		return nil, fmt.Errorf("Salesforce authentication failed: %w", err)
	}

	return client, nil
}

func runDescribe(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	sfClient, err := getSalesforceClient(ctx)
	if err != nil {
		logger.Error("failed to create Salesforce client", "error", err)
		os.Exit(1)
	}

	if len(args) == 0 {
		fmt.Println("Usage: c360 salesforce describe <SObject>")
		os.Exit(1)
	}

	sobjectName := args[0]
	desc, err := sfClient.Describe(ctx, sobjectName)
	if err != nil {
		logger.Error("describe failed", "error", err)
		os.Exit(1)
	}

	outputJSON, _ := cmd.Flags().GetBool("json")
	filter, _ := cmd.Flags().GetString("filter")

	if outputJSON {
		b, _ := json.MarshalIndent(desc, "", "  ")
		fmt.Println(string(b))
		return
	}

	fmt.Printf("Object: %s (%s)\n", desc.Name, desc.Label)
	fmt.Printf("Queryable: %v\n\n", desc.Queryable)
	fmt.Println("Fields:")
	fmt.Println(strings.Repeat("-", 100))

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "API Name\tLabel\tType\tNullable\tCustom")
	fmt.Fprintln(w, "--------\t-----\t----\t--------\t------")

	for _, field := range desc.Fields {
		if filter != "" && !strings.Contains(strings.ToLower(field.Label), strings.ToLower(filter)) {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%v\t%v\n",
			field.Name, field.Label, field.Type, field.Nillable, field.Custom)
	}
	w.Flush()
}

func runListObjects(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	sfClient, err := getSalesforceClient(ctx)
	if err != nil {
		logger.Error("failed to create Salesforce client", "error", err)
		os.Exit(1)
	}

	objects, err := sfClient.DescribeGlobal(ctx)
	if err != nil {
		logger.Error("describe global failed", "error", err)
		os.Exit(1)
	}

	customOnly, _ := cmd.Flags().GetBool("custom")

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "API Name\tLabel\tQueryable\tCustom")
	fmt.Fprintln(w, "--------\t-----\t---------\t------")

	for _, obj := range objects {
		if !obj.Queryable {
			continue
		}
		if customOnly && !obj.Custom {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%v\t%v\n", obj.Name, obj.Label, obj.Queryable, obj.Custom)
	}
	w.Flush()
}
