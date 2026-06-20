package triggers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
)

// TriggerEngine is the central orchestration component that ties together
// QueryBuilder (SQL generation), StateTracker (transition detection), and
// TriggerExecutor (action execution with retry). It serves as the single
// source of truth for trigger loading and evaluation.
type TriggerEngine struct {
	pool         *pgxpool.Pool
	queries      db.Querier
	executor     *TriggerExecutor
	stateTracker *StateTracker
	logger       *slog.Logger
}

// NewTriggerEngine creates a new TriggerEngine instance.
func NewTriggerEngine(
	pool *pgxpool.Pool,
	queries db.Querier,
	executor *TriggerExecutor,
	logger *slog.Logger,
) *TriggerEngine {
	return &TriggerEngine{
		pool:         pool,
		queries:      queries,
		executor:     executor,
		stateTracker: NewStateTracker(queries, logger),
		logger:       logger,
	}
}

// EvaluateTrigger is the main evaluation flow for a trigger:
// 1. Check rate limit (max_fires_per_hour)
// 2. Build SQL query from conditions using QueryBuilder
// 3. Execute query to find matching entities
// 4. For each matching entity, check StateTracker for transition
// 5. If should fire, execute trigger actions
// 6. Mark entity as matched in StateTracker
// 7. Reset entities that no longer match
func (e *TriggerEngine) EvaluateTrigger(ctx context.Context, trigger *Trigger) error {
	startTime := time.Now()
	e.logger.Info("evaluating trigger",
		"triggerID", trigger.ID,
		"name", trigger.Name,
		"entityType", trigger.EntityType,
	)

	// Step 1: Check rate limit
	if err := e.checkRateLimit(ctx, trigger); err != nil {
		e.logger.Warn("trigger rate limited",
			"triggerID", trigger.ID,
			"error", err,
		)
		return err
	}

	// Step 2: Build SQL query from conditions
	if len(trigger.Conditions) == 0 {
		e.logger.Warn("trigger has no conditions",
			"triggerID", trigger.ID,
		)
		return fmt.Errorf("trigger has no conditions")
	}

	rootCondition := e.findRootCondition(trigger.Conditions)
	if rootCondition == nil {
		return fmt.Errorf("no root condition found for trigger %s", trigger.ID)
	}

	queryBuilder := NewQueryBuilder(trigger.EntityType)
	query, params, err := queryBuilder.BuildQuery(rootCondition, trigger.ID.String())
	if err != nil {
		return fmt.Errorf("building query: %w", err)
	}

	e.logger.Debug("executing trigger query",
		"triggerID", trigger.ID,
		"query", query,
		"paramCount", len(params),
	)

	// Step 3: Execute query to find matching entities
	matchingEntities, err := e.executeEntityQuery(ctx, trigger.EntityType, query, params)
	if err != nil {
		return fmt.Errorf("executing entity query: %w", err)
	}

	e.logger.Debug("found matching entities",
		"triggerID", trigger.ID,
		"count", len(matchingEntities),
	)

	// Track matched entity IDs for state reset
	var matchedEntityIDs []uuid.UUID
	var executedCount int

	// Steps 4-6: Process each matching entity
	for _, entity := range matchingEntities {
		matchedEntityIDs = append(matchedEntityIDs, entity.ID)

		// Check if we should fire (state transition detection)
		shouldFire, err := e.stateTracker.ShouldFire(ctx, trigger.ID, entity.ID)
		if err != nil {
			e.logger.Error("failed to check state transition",
				"triggerID", trigger.ID,
				"entityID", entity.ID,
				"error", err,
			)
			continue
		}

		if shouldFire {
			// Execute trigger actions
			_, execErr := e.executor.Execute(ctx, trigger, entity, 0, nil)
			if execErr != nil {
				e.logger.Error("failed to execute trigger",
					"triggerID", trigger.ID,
					"entityID", entity.ID,
					"error", execErr,
				)
				// Continue with other entities even if one fails
			} else {
				executedCount++
			}
		}

		// Mark entity as matched (regardless of execution success)
		if err := e.stateTracker.MarkMatched(ctx, trigger.ID, entity.ID, true); err != nil {
			e.logger.Error("failed to mark entity as matched",
				"triggerID", trigger.ID,
				"entityID", entity.ID,
				"error", err,
			)
		}
	}

	// Step 7: Reset entities that no longer match
	if err := e.stateTracker.ResetUnmatched(ctx, trigger.ID, matchedEntityIDs); err != nil {
		e.logger.Error("failed to reset unmatched entities",
			"triggerID", trigger.ID,
			"error", err,
		)
	}

	// Update last evaluated timestamp
	if err := e.queries.UpdateTriggerLastEvaluated(ctx, uuidToPgtype(trigger.ID)); err != nil {
		e.logger.Error("failed to update trigger last evaluated",
			"triggerID", trigger.ID,
			"error", err,
		)
	}

	duration := time.Since(startTime)
	e.logger.Info("trigger evaluation completed",
		"triggerID", trigger.ID,
		"name", trigger.Name,
		"matchingEntities", len(matchingEntities),
		"executedCount", executedCount,
		"duration", duration,
	)

	return nil
}

// LoadTrigger loads a trigger with its conditions and actions from the database.
// This is the single source of truth for trigger loading.
func (e *TriggerEngine) LoadTrigger(ctx context.Context, triggerID uuid.UUID) (*Trigger, error) {
	dbTrigger, err := e.queries.GetTriggerByID(ctx, uuidToPgtype(triggerID))
	if err != nil {
		return nil, fmt.Errorf("getting trigger: %w", err)
	}

	return e.dbToTrigger(ctx, dbTrigger)
}

// dbToTrigger converts a database trigger row to the domain Trigger model.
// This is the single source of truth for trigger conversion, consolidating
// duplicated code that was in both Scheduler and EventEvaluator.
func (e *TriggerEngine) dbToTrigger(ctx context.Context, t db.Trigger) (*Trigger, error) {
	trigger := &Trigger{
		ID:                      pgtypeToUUID(t.ID),
		Name:                    t.Name,
		Description:             pgtypeToString(t.Description),
		CreatedByUserID:         pgtypeToUUID(t.CreatedByUserID),
		Scope:                   Scope(t.Scope),
		EntityType:              EntityType(t.EntityType),
		ScheduleIntervalMinutes: int(t.ScheduleIntervalMinutes),
		MaxFiresPerHour:         int(t.MaxFiresPerHour),
		IsEnabled:               t.IsEnabled,
		Status:                  TriggerStatus(t.Status),
		StatusMessage:           pgtypeToString(t.StatusMessage),
	}

	if t.CreatedAt.Valid {
		trigger.CreatedAt = t.CreatedAt.Time
	}
	if t.UpdatedAt.Valid {
		trigger.UpdatedAt = t.UpdatedAt.Time
	}
	if t.LastEvaluatedAt.Valid {
		trigger.LastEvaluatedAt = &t.LastEvaluatedAt.Time
	}
	if t.LastFiredAt.Valid {
		trigger.LastFiredAt = &t.LastFiredAt.Time
	}

	// Load conditions
	conditions, err := e.queries.GetConditionsByTriggerID(ctx, uuidToPgtype(trigger.ID))
	if err != nil {
		return nil, fmt.Errorf("loading conditions: %w", err)
	}

	trigger.Conditions = e.buildConditionTree(conditions)

	// Load actions
	actions, err := e.queries.GetActionsByTriggerID(ctx, uuidToPgtype(trigger.ID))
	if err != nil {
		return nil, fmt.Errorf("loading actions: %w", err)
	}

	trigger.Actions = make([]Action, len(actions))
	for i, a := range actions {
		trigger.Actions[i] = Action{
			ID:             pgtypeToUUID(a.ID),
			TriggerID:      pgtypeToUUID(a.TriggerID),
			Position:       int(a.Position),
			Type:           ActionType(a.ActionType),
			Config:         a.Config,
			SlackWebhookID: pgtypeToUUIDPtr(a.SlackWebhookID),
		}
		if a.CreatedAt.Valid {
			trigger.Actions[i].CreatedAt = a.CreatedAt.Time
		}
		if a.UpdatedAt.Valid {
			trigger.Actions[i].UpdatedAt = a.UpdatedAt.Time
		}
	}

	return trigger, nil
}

// buildConditionTree builds a hierarchical condition tree from flat database rows.
// This is the single source of truth for tree building, consolidating duplicated
// code that was in both Scheduler and EventEvaluator.
func (e *TriggerEngine) buildConditionTree(conditions []db.TriggerCondition) []Condition {
	if len(conditions) == 0 {
		return nil
	}

	// Build lookup maps
	condMap := make(map[uuid.UUID]Condition)
	childMap := make(map[uuid.UUID][]uuid.UUID)

	var rootIDs []uuid.UUID

	for _, c := range conditions {
		id := pgtypeToUUID(c.ID)
		cond := Condition{
			ID:          id,
			TriggerID:   pgtypeToUUID(c.TriggerID),
			Position:    int(c.Position),
			Type:        ConditionType(c.ConditionType),
			Config:      c.Config,
			SQLFragment: pgtypeToString(c.SqlFragment),
			SQLParams:   c.SqlParams,
		}
		if c.CreatedAt.Valid {
			cond.CreatedAt = c.CreatedAt.Time
		}
		if c.UpdatedAt.Valid {
			cond.UpdatedAt = c.UpdatedAt.Time
		}

		condMap[id] = cond

		if c.ParentConditionID.Valid {
			parentID := pgtypeToUUID(c.ParentConditionID)
			cond.ParentConditionID = &parentID
			childMap[parentID] = append(childMap[parentID], id)
		} else {
			rootIDs = append(rootIDs, id)
		}
	}

	// Recursively build tree
	var buildChildren func(id uuid.UUID) Condition
	buildChildren = func(id uuid.UUID) Condition {
		cond := condMap[id]
		if childIDs, ok := childMap[id]; ok {
			cond.Children = make([]Condition, len(childIDs))
			for i, childID := range childIDs {
				cond.Children[i] = buildChildren(childID)
			}
		}
		return cond
	}

	result := make([]Condition, len(rootIDs))
	for i, rootID := range rootIDs {
		result[i] = buildChildren(rootID)
	}

	return result
}

// checkRateLimit verifies the trigger hasn't exceeded its max_fires_per_hour limit.
func (e *TriggerEngine) checkRateLimit(ctx context.Context, trigger *Trigger) error {
	if trigger.MaxFiresPerHour <= 0 {
		// No rate limit configured
		return nil
	}

	count, err := e.queries.CountRecentExecutions(ctx, uuidToPgtype(trigger.ID))
	if err != nil {
		return fmt.Errorf("counting recent executions: %w", err)
	}

	if int(count) >= trigger.MaxFiresPerHour {
		return fmt.Errorf("rate limit exceeded: %d/%d fires in the last hour",
			count, trigger.MaxFiresPerHour)
	}

	return nil
}

// findRootCondition finds the root condition (no parent) from the condition list.
func (e *TriggerEngine) findRootCondition(conditions []Condition) *Condition {
	for i := range conditions {
		if conditions[i].ParentConditionID == nil {
			return &conditions[i]
		}
	}

	// If no explicit root, return the first condition
	if len(conditions) > 0 {
		return &conditions[0]
	}

	return nil
}

// executeEntityQuery executes the generated SQL query and returns matching entities.
func (e *TriggerEngine) executeEntityQuery(ctx context.Context, entityType EntityType, query string, params []interface{}) ([]Entity, error) {
	rows, err := e.pool.Query(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("executing query: %w", err)
	}
	defer rows.Close()

	var entities []Entity

	switch entityType {
	case EntityTypeCompany:
		entities, err = e.scanCompanyEntities(rows)
	case EntityTypeOpportunity:
		entities, err = e.scanOpportunityEntities(rows)
	case EntityTypeInteraction:
		entities, err = e.scanInteractionEntities(rows)
	default:
		return nil, fmt.Errorf("unsupported entity type: %s", entityType)
	}

	if err != nil {
		return nil, err
	}

	return entities, nil
}

// scanCompanyEntities scans rows into company entities.
func (e *TriggerEngine) scanCompanyEntities(rows pgx.Rows) ([]Entity, error) {
	var entities []Entity

	for rows.Next() {
		var c db.Company
		err := rows.Scan(
			&c.ID,
			&c.Source,
			&c.SourceID,
			&c.SfLastModified,
			&c.Raw,
			&c.Name,
			&c.Website,
			&c.Description,
			&c.IcpFireLabel,
			&c.IcpIntentLabel,
			&c.IcpRecency,
			&c.IcpEngagementLabel,
			&c.PropensityType,
			&c.Churn,
			&c.BusinessUseCases,
			&c.ApiServicesCount,
			&c.AvgThroughputRps,
			&c.PeakThroughputRps,
			&c.ClusterPoolSizeCores,
			&c.CloudProviders,
			&c.ObservabilitySolutions,
			&c.ProdLicensesPurchased,
			&c.ProdLicensesUtilized,
			&c.ArchitectureNotesProfileLink,
			&c.CsComments,
			&c.CsTop30,
			&c.NextCsMeetingDate,
			&c.SyncCadence,
			&c.CseOwner,
			&c.Region,
			&c.BillingState,
			&c.ImplementationOwnerRole,
			&c.CorpSlackChannels,
			&c.PublicSlackChannels,
			&c.ProductsInProduction,
			&c.CsaOwner,
			&c.CsmOwnerExternalID,
			&c.OwnerEmail,
			&c.FeaturesUtilized,
			&c.SuccessPlanUrl,
			&c.LogoUsage,
			&c.ReferenceAssetsStatus,
			&c.AssetNotes,
			&c.SpiffPt1StatusDate,
			&c.SpiffPt2StatusDate,
			&c.LastReferenceStatusChange,
			&c.ProductionStatusNotes,
			&c.ProductionStatus,
			&c.LifecyclePhase,
			&c.TerritoryName,
			&c.OwnerBusinessArea,
			&c.AccountRating,
			&c.LegalNotes,
			&c.LegalNotesLastUpdated,
			&c.CompanyDomains,
			&c.TerritoryRegion,
			&c.GeoAreaPuddle,
			&c.CreatedAt,
			&c.UpdatedAt,
			&c.LocalLastModified,
			&c.OwnerName,
			&c.OwnerUserID,
			&c.CsmOwner,
			&c.DeletedAt,
			&c.SfIsDeleted,
			&c.CsmHealthScore,
			&c.CustomFields,
			&c.CsmRenewalNotes,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning company row: %w", err)
		}

		entity := e.companyToEntity(c)
		entities = append(entities, entity)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating company rows: %w", err)
	}

	return entities, nil
}

// scanOpportunityEntities scans rows into opportunity entities.
func (e *TriggerEngine) scanOpportunityEntities(rows pgx.Rows) ([]Entity, error) {
	var entities []Entity

	for rows.Next() {
		var o db.Opportunity
		err := rows.Scan(
			&o.ID,
			&o.Source,
			&o.SourceID,
			&o.SfLastModified,
			&o.Raw,
			&o.CompanyID,
			&o.CompanySourceID,
			&o.Name,
			&o.StageName,
			&o.Arr,
			&o.TermStartDate,
			&o.TermEndDate,
			&o.CloseDate,
			&o.TermMonths,
			&o.OwnerSourceID,
			&o.IncrementalValue,
			&o.CreatedAt,
			&o.UpdatedAt,
			&o.DeletedAt,
			&o.SfIsDeleted,
			&o.CustomFields,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning opportunity row: %w", err)
		}

		entity := e.opportunityToEntity(o)
		entities = append(entities, entity)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating opportunity rows: %w", err)
	}

	return entities, nil
}

// scanInteractionEntities scans rows into interaction entities.
func (e *TriggerEngine) scanInteractionEntities(rows pgx.Rows) ([]Entity, error) {
	var entities []Entity

	for rows.Next() {
		var i db.Interaction
		err := rows.Scan(
			&i.ID,
			&i.CompanyID,
			&i.SourceType,
			&i.SourceRecordID,
			&i.ConversationKey,
			&i.OccurredAt,
			&i.Title,
			&i.Preview,
			&i.Metadata,
			&i.CreatedAt,
			&i.UpdatedAt,
			&i.IsPinned,
			&i.Sentiment,
			&i.SentimentSource,
			&i.SentimentConfidence,
			&i.ExternalSentiment,
			&i.ExternalSentimentSource,
			&i.ExternalCoverage,
			&i.ExternalSentimentP10,
			&i.ExternalSentimentMin,
			&i.SentimentDisagreement,
			&i.SentimentDisagreementReason,
			&i.TicketSeverityMax,
			&i.TicketAffectMax,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning interaction row: %w", err)
		}

		entity := e.interactionToEntity(i)
		entities = append(entities, entity)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating interaction rows: %w", err)
	}

	return entities, nil
}

// companyToEntity converts a database company to an Entity.
func (e *TriggerEngine) companyToEntity(c db.Company) Entity {
	data := make(map[string]interface{})

	// Convert company fields to map
	data["id"] = pgtypeToUUID(c.ID).String()
	data["name"] = pgtypeToString(c.Name)
	data["lifecycle_phase"] = pgtypeToString(c.LifecyclePhase)
	data["production_status"] = pgtypeToString(c.ProductionStatus)
	data["csm_owner"] = pgtypeToString(c.CsmOwner)
	data["territory_region"] = pgtypeToString(c.TerritoryRegion)
	data["account_rating"] = pgtypeToString(c.AccountRating)

	// Handle nullable numbers
	if c.CsmHealthScore.Valid {
		data["csm_health_score"] = c.CsmHealthScore.Int32
	}

	// Handle dates
	if c.CreatedAt.Valid {
		data["created_at"] = c.CreatedAt.Time
	}
	if c.UpdatedAt.Valid {
		data["updated_at"] = c.UpdatedAt.Time
	}

	// Add custom fields if present
	if len(c.CustomFields) > 0 {
		var customFields map[string]interface{}
		if err := json.Unmarshal(c.CustomFields, &customFields); err == nil {
			for k, v := range customFields {
				data[k] = v
			}
		}
	}

	return Entity{
		ID:   pgtypeToUUID(c.ID),
		Type: EntityTypeCompany,
		Data: data,
	}
}

// opportunityToEntity converts a database opportunity to an Entity.
func (e *TriggerEngine) opportunityToEntity(o db.Opportunity) Entity {
	data := make(map[string]interface{})

	// Convert opportunity fields to map
	data["id"] = pgtypeToUUID(o.ID).String()
	data["name"] = pgtypeToString(o.Name)
	data["stage_name"] = pgtypeToString(o.StageName)
	data["company_id"] = pgtypeToUUID(o.CompanyID).String()
	data["owner_source_id"] = pgtypeToString(o.OwnerSourceID)

	// Handle numeric fields
	data["arr"] = pgtypeNumericToFloat(o.Arr)
	data["term_months"] = pgtypeNumericToFloat(o.TermMonths)
	data["incremental_value"] = pgtypeNumericToFloat(o.IncrementalValue)

	// Handle dates
	if t, ok := pgtypeDateToTime(o.TermStartDate); ok {
		data["term_start_date"] = t
	}
	if t, ok := pgtypeDateToTime(o.TermEndDate); ok {
		data["term_end_date"] = t
	}
	if t, ok := pgtypeDateToTime(o.CloseDate); ok {
		data["close_date"] = t
	}

	// Handle timestamps
	if t, ok := pgtypeTimestamptzToTime(o.CreatedAt); ok {
		data["created_at"] = t
	}
	if t, ok := pgtypeTimestamptzToTime(o.UpdatedAt); ok {
		data["updated_at"] = t
	}

	// Add custom fields if present
	if len(o.CustomFields) > 0 {
		var customFields map[string]interface{}
		if err := json.Unmarshal(o.CustomFields, &customFields); err == nil {
			for k, v := range customFields {
				data[k] = v
			}
		}
	}

	companyID := pgtypeToUUID(o.CompanyID)
	return Entity{
		ID:        pgtypeToUUID(o.ID),
		Type:      EntityTypeOpportunity,
		Data:      data,
		CompanyID: &companyID,
	}
}

// interactionToEntity converts a database interaction to an Entity.
func (e *TriggerEngine) interactionToEntity(i db.Interaction) Entity {
	data := make(map[string]interface{})

	// Convert interaction fields to map
	data["id"] = pgtypeToUUID(i.ID).String()
	data["company_id"] = pgtypeToUUID(i.CompanyID).String()
	data["source_type"] = i.SourceType
	data["title"] = pgtypeToString(i.Title)
	data["preview"] = pgtypeToString(i.Preview)
	data["is_pinned"] = i.IsPinned

	// Handle sentiment fields
	if i.Sentiment.Valid {
		data["sentiment"] = i.Sentiment.Float32
	}
	if i.ExternalSentiment.Valid {
		data["external_sentiment"] = i.ExternalSentiment.Float32
	}
	// Note: severity and affect are populated from interaction_chunks in slack.go
	// when rendering templates, not from the interactions table

	// Handle timestamps
	if t, ok := pgtypeTimestamptzToTime(i.OccurredAt); ok {
		data["occurred_at"] = t
	}
	if t, ok := pgtypeTimestamptzToTime(i.CreatedAt); ok {
		data["created_at"] = t
	}
	if t, ok := pgtypeTimestamptzToTime(i.UpdatedAt); ok {
		data["updated_at"] = t
	}

	companyID := pgtypeToUUID(i.CompanyID)
	return Entity{
		ID:        pgtypeToUUID(i.ID),
		Type:      EntityTypeInteraction,
		Data:      data,
		CompanyID: &companyID,
	}
}

// ListTriggersReadyForEvaluation returns all triggers that are due for evaluation.
func (e *TriggerEngine) ListTriggersReadyForEvaluation(ctx context.Context) ([]*Trigger, error) {
	dbTriggers, err := e.queries.ListTriggersReadyForEvaluation(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing triggers ready for evaluation: %w", err)
	}

	triggers := make([]*Trigger, 0, len(dbTriggers))
	for _, dbTrigger := range dbTriggers {
		trigger, err := e.dbToTrigger(ctx, dbTrigger)
		if err != nil {
			e.logger.Error("failed to convert trigger",
				"triggerID", dbTrigger.ID,
				"error", err,
			)
			continue
		}
		triggers = append(triggers, trigger)
	}

	return triggers, nil
}

// EvaluateAllReadyTriggers evaluates all triggers that are due for evaluation.
func (e *TriggerEngine) EvaluateAllReadyTriggers(ctx context.Context) error {
	triggers, err := e.ListTriggersReadyForEvaluation(ctx)
	if err != nil {
		return err
	}

	e.logger.Info("evaluating ready triggers", "count", len(triggers))

	var errCount int
	for _, trigger := range triggers {
		if err := e.EvaluateTrigger(ctx, trigger); err != nil {
			e.logger.Error("trigger evaluation failed",
				"triggerID", trigger.ID,
				"name", trigger.Name,
				"error", err,
			)
			errCount++
		}
	}

	if errCount > 0 {
		return fmt.Errorf("%d/%d trigger evaluations failed", errCount, len(triggers))
	}

	return nil
}

// InitializeState pre-populates trigger entity state for all entities that
// currently match the trigger's conditions. This should be called when a
// trigger is created to prevent firing for entities already in the target state.
// Returns the count of entities that were pre-matched.
//
// Note: For interaction triggers, we skip initialization. Interactions are immutable
// (sentiment set once by AI worker), so we only want to fire on NEW interactions
// created after the trigger. The time-window filter in BuildQuery handles this.
func (e *TriggerEngine) InitializeState(ctx context.Context, trigger *Trigger) (int, error) {
	// Skip for interaction triggers - they should only fire on new interactions
	// created after the trigger, not on existing historical data
	if trigger.EntityType == EntityTypeInteraction {
		e.logger.Debug("skipping state initialization for interaction trigger",
			"triggerID", trigger.ID,
			"reason", "interactions are immutable; only new interactions should fire",
		)
		return 0, nil
	}

	// Find root condition
	root := e.findRootCondition(trigger.Conditions)
	if root == nil {
		return 0, nil // No conditions means nothing to initialize
	}

	// Build SQL query from conditions
	queryBuilder := NewQueryBuilder(trigger.EntityType)
	query, params, err := queryBuilder.BuildQuery(root, trigger.ID.String())
	if err != nil {
		return 0, fmt.Errorf("building query: %w", err)
	}

	e.logger.Debug("initializing trigger state",
		"triggerID", trigger.ID,
		"entityType", trigger.EntityType,
	)

	// Execute query to find matching entities
	entities, err := e.executeEntityQuery(ctx, trigger.EntityType, query, params)
	if err != nil {
		return 0, fmt.Errorf("executing query: %w", err)
	}

	// Mark all matching entities as already matched (so they won't fire initially)
	for _, entity := range entities {
		if err := e.stateTracker.MarkMatched(ctx, trigger.ID, entity.ID, true); err != nil {
			e.logger.Error("failed to initialize entity state",
				"triggerID", trigger.ID,
				"entityID", entity.ID,
				"error", err,
			)
			// Continue with other entities
		}
	}

	e.logger.Info("initialized trigger state",
		"triggerID", trigger.ID,
		"preMatchedCount", len(entities),
	)

	return len(entities), nil
}

// TestTrigger performs a dry-run test to find entities that would match
// the trigger's conditions without executing actions or updating state.
func (e *TriggerEngine) TestTrigger(ctx context.Context, trigger *Trigger) ([]Entity, error) {
	// Find root condition
	root := e.findRootCondition(trigger.Conditions)
	if root == nil {
		return nil, nil // No conditions means no matches for testing purposes
	}

	// Build SQL query from conditions using a local QueryBuilder
	queryBuilder := NewQueryBuilder(trigger.EntityType)
	query, params, err := queryBuilder.BuildQuery(root, trigger.ID.String())
	if err != nil {
		return nil, fmt.Errorf("building query: %w", err)
	}

	// Limit results for testing to prevent overload
	query += " LIMIT 100"

	e.logger.Debug("test trigger query",
		"triggerID", trigger.ID,
		"entityType", trigger.EntityType,
		"query", query,
		"paramCount", len(params),
	)

	// Execute query to find matching entities
	entities, err := e.executeEntityQuery(ctx, trigger.EntityType, query, params)
	if err != nil {
		return nil, fmt.Errorf("executing test query: %w", err)
	}

	return entities, nil
}
