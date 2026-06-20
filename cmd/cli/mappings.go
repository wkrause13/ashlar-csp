package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

func newMappingsCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mappings",
		Short: "Manage field sync direction mappings",
	}

	listCmd := &cobra.Command{
		Use:   "list [object]",
		Short: "List field mappings for an object",
		Args:  cobra.MaximumNArgs(1),
		Run:   runListMappings,
	}
	listCmd.Flags().String("direction", "", "Filter by direction")

	setCmd := &cobra.Command{
		Use:   "set <object> <field> <direction>",
		Short: "Set sync direction for a field",
		Args:  cobra.ExactArgs(3),
		Run:   runSetDirection,
	}

	summaryCmd := &cobra.Command{
		Use:   "summary [object]",
		Short: "Show summary of field mappings by direction",
		Args:  cobra.MaximumNArgs(1),
		Run:   runMappingsSummary,
	}

	describeCmd := &cobra.Command{
		Use:   "describe <object> <field> <description>",
		Short: "Set description for a field",
		Args:  cobra.ExactArgs(3),
		Run:   runDescribeField,
	}

	backfillTypesCmd := &cobra.Command{
		Use:   "backfill-types [object]",
		Short: "Backfill sf_field_type and local_field_type from Salesforce",
		Long: `Queries Salesforce Describe API and updates field_mappings with type information.
If no object is specified, all objects with mappings will be processed.
Only mappings with NULL types will be updated - existing types are preserved.`,
		Args: cobra.MaximumNArgs(1),
		Run:  runBackfillTypes,
	}
	backfillTypesCmd.Flags().Bool("dry-run", false, "Preview changes without applying")

	cmd.AddCommand(listCmd)
	cmd.AddCommand(setCmd)
	cmd.AddCommand(summaryCmd)
	cmd.AddCommand(describeCmd)
	cmd.AddCommand(backfillTypesCmd)
	return cmd
}

func runListMappings(cmd *cobra.Command, args []string) {
	ctx := context.Background()
	pool := getPool(ctx)
	defer pool.Close()

	queries := db.New(pool)
	directionFilter, _ := cmd.Flags().GetString("direction")

	if len(args) == 0 {
		objects, err := queries.ListObjectsWithMappings(ctx)
		if err != nil {
			logger.Error("failed to list objects", "error", err)
			os.Exit(1)
		}

		fmt.Println("Objects with field mappings:")
		fmt.Println(strings.Repeat("-", 40))
		for _, obj := range objects {
			counts, _ := queries.CountFieldsByDirection(ctx, obj)
			var countStrs []string
			for _, c := range counts {
				countStrs = append(countStrs, fmt.Sprintf("%s: %d", c.Direction, c.Count))
			}
			fmt.Printf("  %s (%s)\n", obj, strings.Join(countStrs, ", "))
		}
		return
	}

	objectName := args[0]

	var mappings []db.FieldMapping
	var err error
	if directionFilter != "" {
		mappings, err = queries.GetFieldMappingsByDirection(ctx, db.GetFieldMappingsByDirectionParams{
			ObjectName: objectName,
			Direction:  directionFilter,
		})
	} else {
		mappings, err = queries.GetFieldMappings(ctx, objectName)
	}

	if err != nil {
		logger.Error("failed to get field mappings", "error", err)
		os.Exit(1)
	}

	if len(mappings) == 0 {
		fmt.Printf("No field mappings found for %s\n", objectName)
		return
	}

	fmt.Printf("Field mappings for %s:\n", objectName)
	fmt.Println(strings.Repeat("-", 120))

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SF Field\tLocal Field\tDirection\tDescription")
	fmt.Fprintln(w, "--------\t-----------\t---------\t-----------")

	for _, m := range mappings {
		dirDisplay := formatDirection(m.Direction)
		desc := ""
		if m.Description.Valid {
			desc = m.Description.String
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", m.SfFieldName, m.LocalFieldName, dirDisplay, desc)
	}
	w.Flush()
}

func runSetDirection(cmd *cobra.Command, args []string) {
	ctx := context.Background()
	objectName := args[0]
	fieldName := args[1]
	direction := strings.ToLower(args[2])

	validDirections := map[string]bool{
		"receive":       true,
		"send":          true,
		"bidirectional": true,
		"none":          true,
	}
	if !validDirections[direction] {
		fmt.Printf("Invalid direction: %s\n", direction)
		fmt.Println("Valid directions: receive, send, bidirectional, none")
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := db.New(pool)

	mapping, err := queries.UpdateFieldDirection(ctx, db.UpdateFieldDirectionParams{
		ObjectName:  objectName,
		SfFieldName: fieldName,
		Direction:   direction,
	})
	if err != nil {
		logger.Error("failed to update field direction", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Updated %s.%s direction to: %s\n", objectName, fieldName, formatDirection(mapping.Direction))
}

func runMappingsSummary(cmd *cobra.Command, args []string) {
	ctx := context.Background()
	pool := getPool(ctx)
	defer pool.Close()

	queries := db.New(pool)

	var objects []string
	if len(args) > 0 {
		objects = []string{args[0]}
	} else {
		var err error
		objects, err = queries.ListObjectsWithMappings(ctx)
		if err != nil {
			logger.Error("failed to list objects", "error", err)
			os.Exit(1)
		}
	}

	fmt.Println("Field Mapping Summary:")
	fmt.Println(strings.Repeat("=", 60))

	for _, obj := range objects {
		counts, err := queries.CountFieldsByDirection(ctx, obj)
		if err != nil {
			continue
		}

		fmt.Printf("\n%s:\n", obj)
		fmt.Println(strings.Repeat("-", 40))

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		for _, c := range counts {
			fmt.Fprintf(w, "  %s\t%d fields\n", formatDirection(c.Direction), c.Count)
		}
		w.Flush()
	}
}

func runDescribeField(cmd *cobra.Command, args []string) {
	ctx := context.Background()
	objectName := args[0]
	fieldName := args[1]
	description := args[2]

	pool := getPool(ctx)
	defer pool.Close()

	queries := db.New(pool)

	mapping, err := queries.UpdateFieldDescription(ctx, db.UpdateFieldDescriptionParams{
		ObjectName:  objectName,
		SfFieldName: fieldName,
		Description: pgtype.Text{String: description, Valid: true},
	})
	if err != nil {
		logger.Error("failed to update field description", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Updated %s.%s description: %s\n", objectName, fieldName, mapping.Description.String)
}

func formatDirection(dir string) string {
	switch dir {
	case "receive":
		return "SF -> Local"
	case "send":
		return "Local -> SF"
	case "bidirectional":
		return "<-> Both"
	case "none":
		return "Not Syncing"
	default:
		return dir
	}
}

func runBackfillTypes(cmd *cobra.Command, args []string) {
	ctx := context.Background()
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	// Get Salesforce client
	sfClient, err := getSalesforceClient(ctx)
	if err != nil {
		logger.Error("failed to get Salesforce client", "error", err)
		os.Exit(1)
	}

	pool := getPool(ctx)
	defer pool.Close()

	queries := db.New(pool)

	// Determine which objects to process
	var objects []string
	if len(args) > 0 {
		objects = []string{args[0]}
	} else {
		objects, err = queries.ListObjectsWithMappings(ctx)
		if err != nil {
			logger.Error("failed to list objects", "error", err)
			os.Exit(1)
		}
	}

	if dryRun {
		fmt.Println("DRY RUN - no changes will be made")
		fmt.Println()
	}

	totalUpdated := 0
	totalSkipped := 0
	totalErrors := 0

	for _, objectName := range objects {
		fmt.Printf("Processing %s...\n", objectName)

		// Get all mappings for this object
		mappings, err := queries.GetFieldMappings(ctx, objectName)
		if err != nil {
			logger.Error("failed to get mappings", "object", objectName, "error", err)
			totalErrors++
			continue
		}

		// Describe object once from Salesforce
		descResp, err := sfClient.Describe(ctx, objectName)
		if err != nil {
			logger.Error("failed to describe object", "object", objectName, "error", err)
			totalErrors++
			continue
		}

		// Build lookup map for SF fields
		sfFieldMap := make(map[string]*salesforce.Field)
		for i := range descResp.Fields {
			sfFieldMap[descResp.Fields[i].Name] = &descResp.Fields[i]
		}

		// Process each mapping
		for _, mapping := range mappings {
			// Skip if already has both types
			if mapping.SfFieldType.Valid && mapping.LocalFieldType.Valid {
				totalSkipped++
				continue
			}

			// Find field in SF describe
			sfField, found := sfFieldMap[mapping.SfFieldName]
			if !found {
				logger.Warn("field not found in Salesforce",
					"object", objectName, "field", mapping.SfFieldName)
				totalErrors++
				continue
			}

			localType := salesforce.MapSFTypeToPostgres(sfField.Type)

			if dryRun {
				fmt.Printf("  Would update %s: sf_field_type=%s, local_field_type=%s\n",
					mapping.SfFieldName, sfField.Type, localType)
				totalUpdated++
				continue
			}

			// Update the mapping
			_, err := queries.UpsertFieldMapping(ctx, db.UpsertFieldMappingParams{
				CustomerID:     mapping.CustomerID,
				ObjectName:     mapping.ObjectName,
				SfFieldName:    mapping.SfFieldName,
				LocalFieldName: mapping.LocalFieldName,
				Direction:      mapping.Direction,
				SfFieldType:    pgtype.Text{String: sfField.Type, Valid: true},
				LocalFieldType: pgtype.Text{String: localType, Valid: true},
				IsRequired:     mapping.IsRequired,
				IsUpdateable:   pgtype.Bool{Bool: sfField.Updateable, Valid: true},
				IsCustom:       mapping.IsCustom,
				IsActive:       mapping.IsActive,
				IsSearchable:   mapping.IsSearchable,
				CreatedBy:      mapping.CreatedBy,
				UpdatedBy:      pgtype.Text{String: "backfill-types", Valid: true},
			})

			if err != nil {
				logger.Error("failed to update mapping",
					"object", objectName, "field", mapping.SfFieldName, "error", err)
				totalErrors++
				continue
			}

			fmt.Printf("  Updated %s: sf_field_type=%s, local_field_type=%s\n",
				mapping.SfFieldName, sfField.Type, localType)
			totalUpdated++
		}
	}

	fmt.Println()
	fmt.Printf("Backfill complete: %d updated, %d skipped, %d errors\n",
		totalUpdated, totalSkipped, totalErrors)
}
