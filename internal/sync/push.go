package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// PushToSalesforce pushes local changes to Salesforce for objects with send or bidirectional fields
func (e *Engine) PushToSalesforce(ctx context.Context, objectName string) error {
	e.logger.Info("starting push to Salesforce", "object", objectName)

	// Acquire distributed lock to prevent concurrent sync/push operations
	// Uses same lock key as sync to ensure push and pull don't run concurrently
	release, err := e.lock.AcquireLock(ctx, "sf_"+objectName)
	if err != nil {
		e.logger.Warn("could not acquire sync lock for push", "object", objectName, "error", err)
		return fmt.Errorf("acquiring sync lock for push: %w", err)
	}
	defer release()

	switch objectName {
	case "Account":
		return e.pushAccounts(ctx)
	default:
		return fmt.Errorf("push not implemented for object: %s", objectName)
	}
}

// PushResult contains statistics about a push operation
type PushResult struct {
	Pushed    int64
	Conflicts int64
	Errors    int64
	Skipped   int64
}

// pushAccounts pushes local Account/Company changes to Salesforce
func (e *Engine) pushAccounts(ctx context.Context) error {
	// Get effective mappings from cache (assuming platform defaults for now)
	mappings, err := e.cache.LoadForObject(ctx, "Account", e.tenantID)
	if err != nil {
		return fmt.Errorf("getting effective mappings: %w", err)
	}

	// Get the last sync cursor to determine which fields are "new" (added after last sync)
	// For new bidirectional fields, we should NOT push until we've pulled from Salesforce first
	// This prevents overwriting Salesforce data with empty local values
	cursor, err := e.store.GetSyncCursor(ctx, "Account")
	var lastSyncTime time.Time
	if err == nil && cursor.LastModifiedCursor.Valid {
		lastSyncTime = cursor.LastModifiedCursor.Time
	}

	// Build a map of local field name -> SF field name for standard send fields
	// Exclude bidirectional fields that were added after the last sync (they need to pull first)
	localToSF := make(map[string]string)
	for _, f := range mappings {
		if f.IsCustom {
			continue
		}
		if f.Direction == "send" {
			// Send-only fields are always safe to push
			localToSF[f.LocalFieldName] = f.SfFieldName
		} else if f.Direction == "bidirectional" {
			// For bidirectional fields, only push if the mapping existed before the last sync
			// This ensures we pull from Salesforce first for new fields
			fieldAddedAt := f.CreatedAt.Time
			if f.UpdatedAt.Valid && f.UpdatedAt.Time.After(fieldAddedAt) {
				// If direction was changed to bidirectional, use updated_at
				fieldAddedAt = f.UpdatedAt.Time
			}

			if !lastSyncTime.IsZero() && fieldAddedAt.After(lastSyncTime) {
				e.logger.Debug("skipping push for new bidirectional field until first pull",
					"field", f.SfFieldName,
					"fieldAddedAt", fieldAddedAt.Format(time.RFC3339),
					"lastSync", lastSyncTime.Format(time.RFC3339))
				continue
			}
			localToSF[f.LocalFieldName] = f.SfFieldName
		}
	}

	// Get companies with local changes
	companies, err := e.store.GetCompaniesWithLocalChanges(ctx)
	if err != nil {
		return fmt.Errorf("getting companies with local changes: %w", err)
	}

	if len(companies) == 0 {
		e.logger.Info("no companies with local changes to push")
		return nil
	}

	e.logger.Info("found companies with local changes", "count", len(companies))

	// Create conflict detector
	conflictDetector := NewConflictDetector(e.logger)

	// Build a set of new bidirectional SF field names to exclude from custom field push
	newBidirectionalFields := make(map[string]bool)
	for _, f := range mappings {
		if f.Direction == "bidirectional" && f.IsCustom {
			fieldAddedAt := f.CreatedAt.Time
			if f.UpdatedAt.Valid && f.UpdatedAt.Time.After(fieldAddedAt) {
				fieldAddedAt = f.UpdatedAt.Time
			}
			if !lastSyncTime.IsZero() && fieldAddedAt.After(lastSyncTime) {
				newBidirectionalFields[f.SfFieldName] = true
			}
		}
	}

	result := &PushResult{}
	for _, company := range companies {
		// Build the update payload with standard send/bidirectional fields
		updates := e.buildAccountUpdatePayload(company, localToSF)

		// Add custom fields via ReverseResolver
		if company.CustomFields != nil {
			var customFields map[string]interface{}
			if err := json.Unmarshal(company.CustomFields, &customFields); err == nil {
				customUpdates := e.mappings.ReverseResolver(customFields, mappings)
				for k, v := range customUpdates {
					// Skip new bidirectional fields - they need to pull from SF first
					if newBidirectionalFields[k] {
						e.logger.Debug("skipping push for new bidirectional custom field until first pull",
							"field", k)
						continue
					}
					updates[k] = v
				}
			}
		}

		if len(updates) == 0 {
			// No sendable fields changed, clear the local_last_modified
			if err := e.store.ClearLocalLastModified(ctx, company.ID); err != nil {
				e.logger.Error("failed to clear local_last_modified", "company_id", company.ID, "error", err)
			}
			result.Skipped++
			continue
		}

		// CRITICAL FIX: Check for conflicts before pushing
		// ... (rest of loop)
		// Fetch current Salesforce record to check LastModifiedDate
		conflict, err := e.checkAccountConflict(ctx, company, conflictDetector)
		if err != nil {
			e.logger.Warn("failed to check conflict, skipping push for safety",
				"company_id", company.ID,
				"source_id", company.SourceID,
				"error", err)
			result.Errors++
			continue
		}

		if conflict.Resolution == RemoteWins {
			// Remote has newer changes - don't overwrite
			e.logger.Warn("conflict detected: remote is newer, skipping push",
				"company_id", company.ID,
				"source_id", company.SourceID,
				"localModified", conflict.LocalModified,
				"remoteModified", conflict.RemoteModified)
			result.Conflicts++

			// Clear local_last_modified to re-sync from Salesforce
			// This will cause the next pull to overwrite local changes
			if err := e.store.ClearLocalLastModified(ctx, company.ID); err != nil {
				e.logger.Error("failed to clear local_last_modified after conflict", "company_id", company.ID, "error", err)
			}
			continue
		}

		// Push to Salesforce
		if err := e.sfClient.UpdateRecord(ctx, "Account", company.SourceID, updates); err != nil {
			e.logger.Error("failed to push to Salesforce",
				"company_id", company.ID,
				"source_id", company.SourceID,
				"error", err,
			)
			result.Errors++
			continue
		}

		// Clear local_last_modified after successful push
		if err := e.store.ClearLocalLastModified(ctx, company.ID); err != nil {
			e.logger.Error("failed to clear local_last_modified after push", "company_id", company.ID, "error", err)
		}

		result.Pushed++
		e.logger.Info("pushed company to Salesforce",
			"company_id", company.ID,
			"source_id", company.SourceID,
			"fields", len(updates),
		)
	}

	e.logger.Info("push to Salesforce completed",
		"pushed", result.Pushed,
		"conflicts", result.Conflicts,
		"errors", result.Errors,
		"skipped", result.Skipped,
		"total", len(companies))
	return nil
}

// checkAccountConflict checks if pushing to Salesforce would cause a conflict
func (e *Engine) checkAccountConflict(ctx context.Context, company db.Company, detector *ConflictDetector) (ConflictInfo, error) {
	// Query Salesforce for the current LastModifiedDate
	soql := fmt.Sprintf("SELECT Id, LastModifiedDate FROM Account WHERE Id = '%s'", company.SourceID)
	resp, err := e.sfClient.Query(ctx, soql)
	if err != nil {
		return ConflictInfo{Resolution: ManualResolution}, fmt.Errorf("querying Salesforce: %w", err)
	}

	if len(resp.Records) == 0 {
		// Record doesn't exist in Salesforce - this is an error condition
		return ConflictInfo{Resolution: ManualResolution}, fmt.Errorf("record not found in Salesforce")
	}

	// Parse the LastModifiedDate from Salesforce
	record := resp.Records[0]
	lmStr, ok := record["LastModifiedDate"].(string)
	if !ok || lmStr == "" {
		return ConflictInfo{Resolution: ManualResolution}, fmt.Errorf("missing LastModifiedDate in Salesforce response")
	}

	// Salesforce returns dates in format "2006-01-02T15:04:05.000+0000"
	// Try multiple formats for compatibility
	var remoteModified time.Time
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05.000Z",
	} {
		remoteModified, err = time.Parse(layout, lmStr)
		if err == nil {
			break
		}
	}
	if err != nil {
		return ConflictInfo{Resolution: ManualResolution}, fmt.Errorf("parsing LastModifiedDate: %w", err)
	}

	// Get our stored sf_last_modified timestamp (when we last synced from SF)
	sfLastModified := time.Time{}
	if company.SfLastModified.Valid {
		sfLastModified = company.SfLastModified.Time
	}

	// Detect conflict: if SF has been modified after our last sync from SF
	// AND we have local changes, there's a potential conflict
	hasLocalChanges := company.LocalLastModified.Valid

	// Use the sf_last_modified as our baseline - if SF is newer than this, someone else changed it
	return detector.DetectCompanyConflict(ctx, sfLastModified, remoteModified, hasLocalChanges), nil
}

// buildAccountUpdatePayload creates the Salesforce update payload for a company
func (e *Engine) buildAccountUpdatePayload(company db.Company, localToSF map[string]string) map[string]interface{} {
	updates := make(map[string]interface{})

	// Map each local field to its Salesforce counterpart
	fieldValues := map[string]interface{}{
		"name":                            textToInterface(company.Name),
		"website":                         textToInterface(company.Website),
		"description":                     textToInterface(company.Description),
		"icp_fire_label":                  textToInterface(company.IcpFireLabel),
		"icp_intent_label":                textToInterface(company.IcpIntentLabel),
		"icp_engagement_label":            textToInterface(company.IcpEngagementLabel),
		"propensity_type":                 textToInterface(company.PropensityType),
		"business_use_cases":              textToInterface(company.BusinessUseCases),
		"cluster_pool_size_cores":         textToInterface(company.ClusterPoolSizeCores),
		"cloud_providers":                 textToInterface(company.CloudProviders),
		"observability_solutions":         textToInterface(company.ObservabilitySolutions),
		"architecture_notes_profile_link": textToInterface(company.ArchitectureNotesProfileLink),
		"cs_comments":                     textToInterface(company.CsComments),
		"sync_cadence":                    textToInterface(company.SyncCadence),
		"cse_owner":                       textToInterface(company.CseOwner),
		"region":                          textToInterface(company.Region),
		"billing_state":                   textToInterface(company.BillingState),
		"implementation_owner_role":       textToInterface(company.ImplementationOwnerRole),
		"corp_slack_channels":             textToInterface(company.CorpSlackChannels),
		"public_slack_channels":           textToInterface(company.PublicSlackChannels),
		"products_in_production":          textToInterface(company.ProductsInProduction),
		"csa_owner":                       textToInterface(company.CsaOwner),
		"csm_owner_external_id":           textToInterface(company.CsmOwnerExternalID),
		"owner_email":                     textToInterface(company.OwnerEmail),
		"features_utilized":               textToInterface(company.FeaturesUtilized),
		"success_plan_url":                textToInterface(company.SuccessPlanUrl),
		"logo_usage":                      textToInterface(company.LogoUsage),
		"reference_assets_status":         textToInterface(company.ReferenceAssetsStatus),
		"asset_notes":                     textToInterface(company.AssetNotes),
		"production_status_notes":         textToInterface(company.ProductionStatusNotes),
		"production_status":               textToInterface(company.ProductionStatus),
		"lifecycle_phase":                 textToInterface(company.LifecyclePhase),
		"territory_name":                  textToInterface(company.TerritoryName),
		"account_rating":                  textToInterface(company.AccountRating),
		"legal_notes":                     textToInterface(company.LegalNotes),
		"company_domains":                 textToInterface(company.CompanyDomains),
		"territory_region":                textToInterface(company.TerritoryRegion),
		"geo_area_puddle":                 textToInterface(company.GeoAreaPuddle),
	}

	// Only include fields that are configured for send/bidirectional
	for localField, sfField := range localToSF {
		if val, ok := fieldValues[localField]; ok {
			updates[sfField] = val
		}
	}

	return updates
}

// textToInterface converts a pgtype.Text to an interface{} for JSON marshaling
func textToInterface(t pgtype.Text) interface{} {
	if !t.Valid {
		return nil
	}
	return t.String
}
