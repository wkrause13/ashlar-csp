package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// ViewConfig represents the filter configuration stored in a saved view
// Uses FilterGroup and SortConfig types from entity_handlers.go
type ViewConfig struct {
	Filters FilterGroup  `json:"filters"`
	Sort    []SortConfig `json:"sort,omitempty"`
}

// resolveViewToCompanyIDs takes a view config and returns the matching company IDs.
// filterApplied indicates whether the view config requested any filtering.
// Delegates to viewCompanyResolver for testability (see server.go).
func (s *Server) resolveViewToCompanyIDs(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error) {
	if s.viewCompanyResolver != nil {
		return s.viewCompanyResolver(ctx, config)
	}
	return s.defaultResolveViewToCompanyIDs(ctx, config)
}

// defaultResolveViewToCompanyIDs uses the generic entity filter engine (buildWhereClause)
// to resolve any saved company view to matching company IDs. This supports all filterable
// company fields, not just a hardcoded subset.
func (s *Server) defaultResolveViewToCompanyIDs(ctx context.Context, config json.RawMessage) ([]pgtype.UUID, bool, error) {
	var vc ViewConfig
	if err := json.Unmarshal(config, &vc); err != nil {
		return nil, false, fmt.Errorf("failed to parse view config: %w", err)
	}

	// If no conditions defined, return nil (unfiltered)
	if len(vc.Filters.Conditions) == 0 {
		return nil, false, nil
	}

	entityType := "companies"
	metadata := GetEntityMetadata(entityType)

	// Build WHERE clause using the same logic as the data explorer
	whereClause, args := buildWhereClause(&vc.Filters, metadata, entityType)
	if whereClause == "" {
		return nil, false, nil
	}

	// Handle sentiment_risk special filter (pre-resolved to company IDs like queryEntities does)
	if hasSentimentRiskFilter(&vc.Filters) {
		category, days := extractSentimentRiskParams(&vc.Filters)
		sentimentIDs, err := s.queries.ListCompanyIDsBySentimentAnalytics(ctx, db.ListCompanyIDsBySentimentAnalyticsParams{
			RiskCategory: category,
			Days:         days,
		})
		if err != nil {
			return nil, true, fmt.Errorf("failed to list companies by sentiment: %w", err)
		}
		if len(sentimentIDs) == 0 {
			return []pgtype.UUID{}, true, nil
		}

		var ids []string
		for _, uuid := range sentimentIDs {
			ids = append(ids, fmt.Sprintf("'%x-%x-%x-%x-%x'", uuid.Bytes[0:4], uuid.Bytes[4:6], uuid.Bytes[6:8], uuid.Bytes[8:10], uuid.Bytes[10:16]))
		}
		sentimentClause := fmt.Sprintf("%s.id IN (%s)", GetTableName(entityType), strings.Join(ids, ","))
		whereClause = fmt.Sprintf("(%s) AND %s", whereClause, sentimentClause)
	}

	// Query company IDs using the dynamic WHERE clause
	tableName := GetTableName(entityType)
	query := fmt.Sprintf("SELECT %s.id FROM %s WHERE %s", tableName, getSqlSource(entityType), whereClause)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, true, fmt.Errorf("failed to query companies by view filter: %w", err)
	}
	defer rows.Close()

	var companyIDs []pgtype.UUID
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, true, fmt.Errorf("failed to scan company ID: %w", err)
		}
		companyIDs = append(companyIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, true, fmt.Errorf("rows iteration failed: %w", err)
	}

	return companyIDs, true, nil
}
