package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/db"
)

func buildActivityLogUnionSQL(idFilter string) string {
	return fmt.Sprintf(`
			SELECT
				a.id,
				'activity_log'::text as type,
				a.activity_date as occurred_at,
				CASE
					WHEN a.custom_field_values->>'system_type' = '%s' THEN a.activity_date
					ELSE a.updated_at
				END as last_activity_at,
				COALESCE(a.subject, at.name, 'Activity') as title,
				CASE
					WHEN COALESCE(at.system_type, a.custom_field_values->>'system_type') = '%s'
						THEN COALESCE(NULLIF(alt.short_summary, ''), a.content)
					ELSE a.content
				END as description,
				NULL::uuid as contact_id,
				NULL::text as contact_name,
				a.created_by_user_id as user_id,
				u.name as user_name,
				false as pinned,
				jsonb_build_object(
					'activity_type_id', a.activity_type_id,
					'activity_type_name', at.name,
					'activity_type_icon', at.icon,
					'activity_type_color', at.color,
					'subject', a.subject,
					'system_type', COALESCE(at.system_type, a.custom_field_values->>'system_type'),
					'edited_at', a.updated_at
				)::text as metadata
			FROM activity_logs a
			LEFT JOIN activity_types at ON a.activity_type_id = at.id
			LEFT JOIN activity_log_transcripts alt ON alt.activity_log_id = a.id
			LEFT JOIN users u ON a.created_by_user_id = u.id
			WHERE a.company_id = $1%s
		`, renewalUpdateSystemType, transcriptSystemType, idFilter)
}

// ActivityCursor represents the pagination cursor
type ActivityCursor struct {
	Timestamp   string `json:"ts"`
	ID          string `json:"id"`
	ContactName string `json:"cn,omitempty"` // For contact sorting
}

// encodeCursor encodes a cursor to base64
func encodeCursor(cursor ActivityCursor) string {
	if cursor.Timestamp == "" && cursor.ID == "" {
		return ""
	}
	data, _ := json.Marshal(cursor)
	return base64.StdEncoding.EncodeToString(data)
}

// decodeCursor decodes a base64 cursor
func decodeCursor(encoded string) (ActivityCursor, error) {
	if encoded == "" {
		return ActivityCursor{}, nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ActivityCursor{}, fmt.Errorf("invalid cursor: %w", err)
	}
	var cursor ActivityCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return ActivityCursor{}, fmt.Errorf("invalid cursor format: %w", err)
	}
	return cursor, nil
}

// SearchMode defines the type of search to perform
type SearchMode string

const (
	SearchModeHybrid   SearchMode = "hybrid"   // Combined FTS + vector (default)
	SearchModeExact    SearchMode = "exact"    // FTS only - keyword matching
	SearchModeSemantic SearchMode = "semantic" // Vector only - conceptual similarity
)

// SearchFilter contains source record IDs to filter activities by (from hybrid search)
type SearchFilter struct {
	// RecordsByType maps source_type to a set of source_record_ids
	// e.g., {"gmail_email": {"uuid1": true, "uuid2": true}, "gong_call": {"uuid3": true}}
	RecordsByType map[string]map[string]bool
	// Scores maps source_record_id to its search relevance score
	Scores map[string]float32
}

// performHybridSearch performs hybrid FTS+vector search and returns matching source record IDs
// It tries to use vector embeddings for semantic search, falling back to FTS-only if unavailable
func (s *Server) performHybridSearch(ctx context.Context, companyID pgtype.UUID, query string, typeFilters []string) (*SearchFilter, error) {
	// Try to get embedding client for hybrid search
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		s.logger.Warn("embedding client not available, using FTS only", "error", err)
		return s.performFTSSearch(ctx, companyID, query, typeFilters)
	}
	if embeddingClient == nil {
		s.logger.Debug("embedding client not configured, using FTS only")
		return s.performFTSSearch(ctx, companyID, query, typeFilters)
	}

	// Generate embedding for query
	embedCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	embResult, err := embeddingClient.Embed(embedCtx, query)
	if err != nil {
		s.logger.Warn("failed to embed query, falling back to FTS", "error", err)
		return s.performFTSSearch(ctx, companyID, query, typeFilters)
	}

	// Execute hybrid search
	embedding := pgvector.NewVector(embResult.Embedding)
	results, err := s.queries.HybridSearchChunks(ctx, db.HybridSearchChunksParams{
		WebsearchToTsquery: query,
		Embedding:          embedding,
		Column3:            companyID,
		Column4:            typeFilters,
		Column5:            pgtype.Timestamptz{}, // No time filter
		Limit:              100,                  // Get up to 100 matching records
	})
	if err != nil {
		return nil, fmt.Errorf("hybrid search failed: %w", err)
	}

	s.logger.Info("hybrid search completed", "query", query, "results", len(results))

	return buildSearchFilterFromResults(results), nil
}

// performFTSSearch performs FTS-only search (exact keyword matching)
func (s *Server) performFTSSearch(ctx context.Context, companyID pgtype.UUID, query string, typeFilters []string) (*SearchFilter, error) {
	// Use FTSSearchSourceRecords which directly returns source_record_ids
	results, err := s.queries.FTSSearchSourceRecords(ctx, db.FTSSearchSourceRecordsParams{
		WebsearchToTsquery: query,
		CompanyID:          companyID,
		Column3:            typeFilters,
		Limit:              100,
	})
	if err != nil {
		return nil, fmt.Errorf("FTS search failed: %w", err)
	}

	s.logger.Info("FTS search completed", "query", query, "results", len(results))

	return buildSearchFilterFromFTSSourceRecords(results), nil
}

// buildSearchFilterFromFTSSourceRecords builds a SearchFilter from FTS source record results
func buildSearchFilterFromFTSSourceRecords(results []db.FTSSearchSourceRecordsRow) *SearchFilter {
	filter := &SearchFilter{
		RecordsByType: make(map[string]map[string]bool),
		Scores:        make(map[string]float32),
	}

	for _, r := range results {
		if !r.SourceRecordID.Valid {
			continue
		}
		sourceType := r.SourceType
		recordID := uuidToString(r.SourceRecordID)

		if filter.RecordsByType[sourceType] == nil {
			filter.RecordsByType[sourceType] = make(map[string]bool)
		}
		filter.RecordsByType[sourceType][recordID] = true

		// Convert rank to float32 (it comes as interface{} from sql)
		var score float32
		switch v := r.Rank.(type) {
		case float64:
			score = float32(v)
		case float32:
			score = v
		}
		if score > filter.Scores[recordID] {
			filter.Scores[recordID] = score
		}
	}

	return filter
}

// performSemanticSearch performs pure vector similarity search (no keyword matching)
func (s *Server) performSemanticSearch(ctx context.Context, companyID pgtype.UUID, query string, typeFilters []string) (*SearchFilter, error) {
	// Get embedding client for semantic search
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		return nil, fmt.Errorf("semantic search requires embeddings but client unavailable: %w", err)
	}
	if embeddingClient == nil {
		return nil, fmt.Errorf("semantic search requires embeddings but client not configured")
	}

	// Generate embedding for query
	embedCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	embResult, err := embeddingClient.Embed(embedCtx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query for semantic search: %w", err)
	}

	// Execute vector-only search
	embedding := pgvector.NewVector(embResult.Embedding)
	results, err := s.queries.VectorSearchChunks(ctx, db.VectorSearchChunksParams{
		Embedding: embedding,
		Column2:   companyID,
		Column3:   typeFilters,
		Column4:   pgtype.Timestamptz{}, // No time filter
		Limit:     100,
	})
	if err != nil {
		return nil, fmt.Errorf("semantic search failed: %w", err)
	}

	s.logger.Info("semantic search completed", "query", query, "results", len(results))

	return buildSearchFilterFromVectorResults(results), nil
}

// performSearch routes to the appropriate search function based on mode
func (s *Server) performSearch(ctx context.Context, companyID pgtype.UUID, query string, typeFilters []string, mode SearchMode) (*SearchFilter, error) {
	switch mode {
	case SearchModeExact:
		return s.performFTSSearch(ctx, companyID, query, typeFilters)
	case SearchModeSemantic:
		return s.performSemanticSearch(ctx, companyID, query, typeFilters)
	case SearchModeHybrid:
		fallthrough
	default:
		return s.performHybridSearch(ctx, companyID, query, typeFilters)
	}
}

// buildSearchFilterFromVectorResults builds a SearchFilter from vector search results
func buildSearchFilterFromVectorResults(results []db.VectorSearchChunksRow) *SearchFilter {
	filter := &SearchFilter{
		RecordsByType: make(map[string]map[string]bool),
		Scores:        make(map[string]float32),
	}

	for _, r := range results {
		if !r.SourceRecordID.Valid {
			continue
		}
		sourceType := r.SourceType
		recordID := uuidToString(r.SourceRecordID)

		if filter.RecordsByType[sourceType] == nil {
			filter.RecordsByType[sourceType] = make(map[string]bool)
		}
		filter.RecordsByType[sourceType][recordID] = true
		// Keep highest score for each record
		if r.Score > filter.Scores[recordID] {
			filter.Scores[recordID] = r.Score
		}
	}

	return filter
}

// buildSearchFilterFromResults builds a SearchFilter from hybrid search results
func buildSearchFilterFromResults(results []db.HybridSearchChunksRow) *SearchFilter {
	filter := &SearchFilter{
		RecordsByType: make(map[string]map[string]bool),
		Scores:        make(map[string]float32),
	}

	for _, r := range results {
		if !r.SourceRecordID.Valid {
			continue
		}
		sourceType := r.SourceType
		recordID := uuidToString(r.SourceRecordID)

		if filter.RecordsByType[sourceType] == nil {
			filter.RecordsByType[sourceType] = make(map[string]bool)
		}
		filter.RecordsByType[sourceType][recordID] = true
		// Keep highest score for each record
		if r.Score > filter.Scores[recordID] {
			filter.Scores[recordID] = r.Score
		}
	}

	return filter
}

// queryActivities fetches activities with filters, sorting, and cursor pagination
// This queries directly from source tables (zendesk_tickets, gmail_emails, gong_calls, etc.)
// rather than the interactions table, which is reserved for AI/sentiment analysis.
func (s *Server) queryActivities(
	ctx context.Context,
	companyID pgtype.UUID,
	types []string,
	contactIDs []string,
	userIDs []string,
	dateFrom string,
	dateTo string,
	sortBy string,
	cursorStr string,
	limit int,
) ([]ActivityResponse, string, int, error) {
	return s.queryActivitiesWithSearch(ctx, companyID, types, contactIDs, userIDs, dateFrom, dateTo, sortBy, cursorStr, limit, nil)
}

// queryActivitiesWithSearch is like queryActivities but supports filtering by search results
func (s *Server) queryActivitiesWithSearch(
	ctx context.Context,
	companyID pgtype.UUID,
	types []string,
	contactIDs []string,
	userIDs []string,
	dateFrom string,
	dateTo string,
	sortBy string,
	cursorStr string,
	limit int,
	searchFilter *SearchFilter,
) ([]ActivityResponse, string, int, error) {
	// Decode cursor
	var cursor ActivityCursor
	var err error
	if cursorStr != "" {
		cursor, err = decodeCursor(cursorStr)
		if err != nil {
			return nil, "", 0, fmt.Errorf("invalid cursor: %w", err)
		}
	}

	// Build type filter set for efficient lookup
	typeFilter := make(map[string]bool)
	for _, t := range types {
		typeFilter[t] = true
	}
	hasTypeFilter := len(typeFilter) > 0
	hasSearchFilter := searchFilter != nil && len(searchFilter.RecordsByType) > 0

	// Build UNION query from multiple source tables
	// Each source contributes activities with a consistent schema
	var unionParts []string
	args := []any{companyID}
	argIdx := 2

	// Helper to check if a type should be included
	// When search filter is active, only include types that have matching records
	includeType := func(typeName string) bool {
		if hasTypeFilter && !typeFilter[typeName] {
			return false
		}
		if hasSearchFilter {
			// For search, only include if we have matching records for this type
			_, hasRecords := searchFilter.RecordsByType[typeName]
			return hasRecords
		}
		return true
	}

	// Helper to build ID filter clause for search
	buildIDFilter := func(typeName, idColumn string) string {
		if !hasSearchFilter {
			return ""
		}
		recordIDs, ok := searchFilter.RecordsByType[typeName]
		if !ok || len(recordIDs) == 0 {
			return ""
		}
		// Build IN clause with the record IDs
		ids := make([]string, 0, len(recordIDs))
		for id := range recordIDs {
			ids = append(ids, fmt.Sprintf("'%s'", id))
		}
		return fmt.Sprintf(" AND %s IN (%s)", idColumn, strings.Join(ids, ","))
	}

	// Zendesk tickets - note: interactions use zendesk_comment, which links to tickets via ticket_id
	// We need to handle this mapping: search returns comment IDs, we need ticket IDs
	if includeType("zendesk_ticket") || (hasSearchFilter && searchFilter.RecordsByType["zendesk_comment"] != nil) {
		idFilter := ""
		if hasSearchFilter && searchFilter.RecordsByType["zendesk_comment"] != nil {
			// For zendesk, search returns comment IDs, we filter tickets that have matching comments
			commentIDs := searchFilter.RecordsByType["zendesk_comment"]
			ids := make([]string, 0, len(commentIDs))
			for id := range commentIDs {
				ids = append(ids, fmt.Sprintf("'%s'", id))
			}
			idFilter = fmt.Sprintf(" AND EXISTS (SELECT 1 FROM zendesk_ticket_comments c WHERE c.ticket_id = t.id AND c.id IN (%s))", strings.Join(ids, ","))
		}
		unionParts = append(unionParts, fmt.Sprintf(`
			SELECT
				t.id,
				'zendesk_ticket'::text as type,
				t.zendesk_created_at as occurred_at,
				COALESCE((SELECT MAX(zendesk_created_at) FROM zendesk_ticket_comments WHERE ticket_id = t.id), t.zendesk_created_at) as last_activity_at,
				COALESCE(t.subject, 'Support Ticket') as title,
				t.description as description,
				NULL::uuid as contact_id,
				t.requester_name as contact_name,
				NULL::uuid as user_id,
				t.assignee_name as user_name,
				false as pinned,
				jsonb_build_object(
					'ticket_id', t.ticket_id,
					'status', t.status,
					'priority', t.priority,
					'url', t.url,
					'tags', t.tags
				)::text as metadata
			FROM zendesk_tickets t
			WHERE t.company_id = $1%s
		`, idFilter))
	}

	// Gmail emails
	if includeType("gmail_email") {
		idFilter := buildIDFilter("gmail_email", "e.id")
		unionParts = append(unionParts, fmt.Sprintf(`
			SELECT
				id,
				'gmail_email'::text as type,
				occurred_at,
				last_activity_at,
				title,
				description,
				contact_id,
				contact_name,
				user_id,
				user_name,
				pinned,
				metadata
			FROM (
				SELECT
					e.id,
					MIN(e.received_at) OVER (PARTITION BY e.thread_id) as occurred_at,
					MAX(e.received_at) OVER (PARTITION BY e.thread_id) as last_activity_at,
					ROW_NUMBER() OVER (PARTITION BY e.thread_id ORDER BY e.received_at DESC) as rank,
					COALESCE(e.subject, 'Email') as title,
					e.snippet as description,
					NULL::uuid as contact_id,
					e.from_address as contact_name,
					NULL::uuid as user_id,
					NULL::text as user_name,
					false as pinned,
					jsonb_build_object(
						'message_id', e.message_id,
						'thread_id', e.thread_id,
						'from', e.from_address,
						'to', e.to_addresses
					)::text as metadata
				FROM gmail_emails e
				WHERE e.company_id = $1%s
			) t
			WHERE rank = 1
		`, idFilter))
	}

	// Gong calls
	if includeType("gong_call") {
		idFilter := buildIDFilter("gong_call", "c.id")
		unionParts = append(unionParts, fmt.Sprintf(`
			SELECT
				c.id,
				'gong_call'::text as type,
				c.started_at as occurred_at,
				c.started_at as last_activity_at,
				COALESCE(c.title, 'Call') as title,
				c.brief as description,
				NULL::uuid as contact_id,
				c.primary_user_name as contact_name,
				NULL::uuid as user_id,
				c.primary_user_name as user_name,
				false as pinned,
				jsonb_build_object(
					'gong_call_id', c.gong_call_id,
					'duration_seconds', c.duration_seconds,
					'direction', c.direction,
					'url', c.url
				)::text as metadata
			FROM gong_calls c
			WHERE c.company_id = $1%s
		`, idFilter))
	}

	// Activity logs (manual entries)
	if includeType("activity_log") {
		idFilter := buildIDFilter("activity_log", "a.id")
		unionParts = append(unionParts, buildActivityLogUnionSQL(idFilter))
	}

	// Calendar events
	// For future recurring events, only return the next instance per series
	// For past events, return all instances
	if includeType("calendar_event") {
		idFilter := buildIDFilter("calendar_event", "e.id")
		unionParts = append(unionParts, fmt.Sprintf(`
			SELECT
				id,
				'calendar_event'::text as type,
				occurred_at,
				last_activity_at,
				title,
				description,
				NULL::uuid as contact_id,
				NULL::text as contact_name,
				NULL::uuid as user_id,
				user_name,
				false as pinned,
				metadata
			FROM (
				-- Past events: return all instances
				SELECT
					e.id,
					e.start_time as occurred_at,
					e.start_time as last_activity_at,
					COALESCE(e.title, 'Meeting') as title,
					e.description as description,
					e.organizer_email as user_name,
					jsonb_build_object(
						'event_id', e.event_id,
						'location', e.location,
						'status', e.status,
						'html_link', e.html_link,
						'recurring_event_id', e.recurring_event_id,
						'recurrence', COALESCE(master.recurrence, e.recurrence)
					)::text as metadata
				FROM google_calendar_events e
				LEFT JOIN google_calendar_events master
					ON master.event_id = e.recurring_event_id
					AND master.company_id = e.company_id
				WHERE e.company_id = $1
					AND e.start_time <= NOW()
					AND e.status != 'cancelled'%s

				UNION ALL

				-- Future events: only next instance per recurring series
				SELECT
					id,
					occurred_at,
					last_activity_at,
					title,
					description,
					user_name,
					metadata
				FROM (
					SELECT DISTINCT ON (COALESCE(e.recurring_event_id, e.event_id))
						e.id,
						e.start_time as occurred_at,
						e.start_time as last_activity_at,
						COALESCE(e.title, 'Meeting') as title,
						e.description as description,
						e.organizer_email as user_name,
						jsonb_build_object(
							'event_id', e.event_id,
							'location', e.location,
							'status', e.status,
							'html_link', e.html_link,
							'recurring_event_id', e.recurring_event_id,
							'recurrence', COALESCE(master.recurrence, e.recurrence)
						)::text as metadata
					FROM google_calendar_events e
					LEFT JOIN google_calendar_events master
						ON master.event_id = e.recurring_event_id
						AND master.company_id = e.company_id
					WHERE e.company_id = $1
						AND e.start_time > NOW()
						AND e.status != 'cancelled'%s
					ORDER BY COALESCE(e.recurring_event_id, e.event_id), e.start_time ASC
				) future_deduped
			) calendar_combined
		`, idFilter, idFilter))
	}

	// GitHub issues (stored from Asana) - no interaction mapping, skip in search mode
	if includeType("github_issue") && !hasSearchFilter {
		unionParts = append(unionParts, `
			SELECT
				i.id,
				'github_issue'::text as type,
				COALESCE(i.asana_created_at, i.created_at) as occurred_at,
				COALESCE(i.last_comment_at, i.asana_created_at, i.created_at) as last_activity_at,
				COALESCE(i.name, 'Issue') as title,
				i.notes as description,
				NULL::uuid as contact_id,
				i.assignee_name as contact_name,
				NULL::uuid as user_id,
				i.assignee_name as user_name,
				false as pinned,
				jsonb_build_object(
					'asana_gid', i.asana_gid,
					'completed', i.completed,
					'due_on', i.due_on,
					'tags', i.tags,
					'custom_fields', i.custom_fields
				)::text as metadata
			FROM github_issues i
			WHERE i.company_id = $1
		`)
	}

	// If no types match, return empty
	if len(unionParts) == 0 {
		return []ActivityResponse{}, "", 0, nil
	}

	// Build the full query with UNION ALL
	baseQuery := fmt.Sprintf(`
		WITH all_activities AS (
			%s
		),
		filtered_activities AS (
			SELECT * FROM all_activities WHERE 1=1
	`, strings.Join(unionParts, " UNION ALL "))

	// Add date range filter
	if dateFrom != "" {
		baseQuery += fmt.Sprintf(" AND occurred_at >= $%d", argIdx)
		args = append(args, dateFrom)
		argIdx++
	}
	if dateTo != "" {
		baseQuery += fmt.Sprintf(" AND occurred_at <= $%d", argIdx)
		args = append(args, dateTo)
		argIdx++
	}

	baseQuery += `),
		counted AS (
			SELECT COUNT(*) as total_count FROM filtered_activities
		)
		SELECT fa.*, c.total_count
		FROM filtered_activities fa, counted c
	`

	// Add cursor pagination WHERE clause
	// We use either last_activity_at or occurred_at for pagination depending on sortBy
	switch sortBy {
	case "updated", "newest":
		if cursorStr != "" {
			baseQuery += fmt.Sprintf(" WHERE (fa.last_activity_at < $%d OR (fa.last_activity_at = $%d AND fa.id < $%d))", argIdx, argIdx, argIdx+1)
			args = append(args, cursor.Timestamp, cursor.ID)
			argIdx += 2
		}
	case "created":
		if cursorStr != "" {
			baseQuery += fmt.Sprintf(" WHERE (fa.occurred_at < $%d OR (fa.occurred_at = $%d AND fa.id < $%d))", argIdx, argIdx, argIdx+1)
			args = append(args, cursor.Timestamp, cursor.ID)
			argIdx += 2
		}
	case "relevant", "contact":
		if cursorStr != "" {
			baseQuery += fmt.Sprintf(" WHERE (fa.last_activity_at < $%d OR (fa.last_activity_at = $%d AND fa.id < $%d))", argIdx, argIdx, argIdx+1)
			args = append(args, cursor.Timestamp, cursor.ID)
			argIdx += 2
		}
	}

	// Add ORDER BY clause
	switch sortBy {
	case "updated", "newest":
		baseQuery += " ORDER BY fa.last_activity_at DESC, fa.id DESC"
	case "created":
		baseQuery += " ORDER BY fa.occurred_at DESC, fa.id DESC"
	case "relevant":
		typePriorityCase := "CASE fa.type "
		for activityType, priority := range typePriority {
			typePriorityCase += fmt.Sprintf("WHEN '%s' THEN %d ", activityType, priority)
		}
		typePriorityCase += "ELSE 999 END"
		baseQuery += fmt.Sprintf(" ORDER BY fa.pinned DESC, %s ASC, fa.last_activity_at DESC, fa.id DESC", typePriorityCase)
	case "contact":
		baseQuery += " ORDER BY COALESCE(fa.contact_name, ''), fa.last_activity_at DESC, fa.id DESC"
	default:
		baseQuery += " ORDER BY fa.last_activity_at DESC, fa.id DESC"
	}

	// Add limit
	baseQuery += fmt.Sprintf(" LIMIT $%d", argIdx)
	args = append(args, limit+1)

	// Execute query
	rows, err := s.pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, "", 0, fmt.Errorf("query activities: %w", err)
	}
	defer rows.Close()

	// Scan results
	var activities []ActivityResponse
	var lastCursor ActivityCursor
	var totalCount int

	for rows.Next() {
		var id pgtype.UUID
		var activityType string
		var occurredAt, lastActivityAt pgtype.Timestamptz
		var title string
		var description pgtype.Text
		var contactID pgtype.UUID
		var contactName pgtype.Text
		var userID pgtype.UUID
		var userName pgtype.Text
		var pinned bool
		var metadataJSON pgtype.Text

		err := rows.Scan(
			&id, &activityType, &occurredAt, &lastActivityAt, &title,
			&description, &contactID, &contactName,
			&userID, &userName, &pinned,
			&metadataJSON, &totalCount,
		)
		if err != nil {
			return nil, "", 0, fmt.Errorf("scan activity: %w", err)
		}

		// Parse metadata
		var metadata map[string]interface{}
		if metadataJSON.Valid {
			json.Unmarshal([]byte(metadataJSON.String), &metadata)
		}

		// Map sort timestamp for cursor
		var sortTS time.Time
		if sortBy == "created" {
			sortTS = occurredAt.Time
		} else {
			sortTS = lastActivityAt.Time
		}

		// Build ActivityResponse
		activity := ActivityResponse{
			ID:             id.String(),
			Type:           activityType,
			Timestamp:      sortTS,
			OccurredAt:     occurredAt.Time,
			LastActivityAt: lastActivityAt.Time,
			Title:          title,
			Description:    nullableStringPtr(description),
			ContactID:      nullableUUIDPtr(contactID),
			ContactName:    nullableStringPtr(contactName),
			UserID:         nullableUUIDPtr(userID),
			UserName:       nullableStringPtr(userName),
			Pinned:         pinned,
			Metadata:       metadata,
		}

		// For calendar events, populate recurrence fields
		if activityType == "calendar_event" && metadata != nil {
			// Check if this is a recurring event
			if recurringEventID, ok := metadata["recurring_event_id"].(string); ok && recurringEventID != "" {
				isRecurring := true
				activity.IsRecurring = &isRecurring
				activity.RecurringEventID = &recurringEventID

				// Parse recurrence rules to get cadence
				var cadence string
				if recurrence, ok := metadata["recurrence"].([]interface{}); ok && len(recurrence) > 0 {
					var rrules []string
					for _, r := range recurrence {
						if rstr, ok := r.(string); ok {
							rrules = append(rrules, rstr)
						}
					}
					cadence = ParseRecurrenceArray(rrules)
				}
				// Fallback to "Recurring" if we couldn't determine the cadence
				// (this happens when master event with RRULE is not synced)
				if cadence == "" {
					cadence = "Recurring"
				}
				activity.RecurrenceCadence = &cadence
			}
			// Remove internal fields from metadata sent to client
			delete(metadata, "recurring_event_id")
			delete(metadata, "recurrence")
		}

		activities = append(activities, activity)

		lastCursor = ActivityCursor{
			Timestamp:   sortTS.Format(time.RFC3339),
			ID:          id.String(),
			ContactName: nullableString(contactName),
		}
	}

	if err := rows.Err(); err != nil {
		return nil, "", 0, fmt.Errorf("iterate rows: %w", err)
	}

	// When search is active with relevance sorting, sort by search relevance scores
	if sortBy == "relevant" && hasSearchFilter && len(searchFilter.Scores) > 0 {
		sort.Slice(activities, func(i, j int) bool {
			scoreI := searchFilter.Scores[activities[i].ID]
			scoreJ := searchFilter.Scores[activities[j].ID]
			// Higher scores first
			return scoreI > scoreJ
		})
	}

	// Determine if there are more results
	var nextCursor string
	if len(activities) > limit {
		activities = activities[:limit]
		// Update lastCursor based on the last item after sorting
		if len(activities) > 0 {
			last := activities[len(activities)-1]
			var sortTS time.Time
			if sortBy == "created" {
				sortTS = last.OccurredAt
			} else {
				sortTS = last.LastActivityAt
			}
			lastCursor = ActivityCursor{
				Timestamp:   sortTS.Format(time.RFC3339),
				ID:          last.ID,
				ContactName: stringOrEmpty(last.ContactName),
			}
		}
		nextCursor = encodeCursor(lastCursor)
	}

	return activities, nextCursor, totalCount, nil
}

// stringOrEmpty returns the string value or empty string if nil
func stringOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// nullableString converts pgtype.Text to string
func nullableString(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

// nullableStringPtr converts pgtype.Text to *string
func nullableStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// nullableUUIDPtr converts pgtype.UUID to *string
func nullableUUIDPtr(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	str := u.String()
	return &str
}
