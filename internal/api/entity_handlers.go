package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// FilterCondition represents a single filter rule
type FilterCondition struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"`
}

// FilterGroup represents a group of filters with AND/OR logic
type FilterGroup struct {
	Logic      string        `json:"logic"` // "AND" or "OR"
	Conditions []interface{} `json:"conditions"`
}

// SortConfig represents a sort configuration
type SortConfig struct {
	Field     string `json:"field"`
	Direction string `json:"direction"` // "asc" or "desc"
}

// QueryRequest represents a request to query entities
type QueryRequest struct {
	Columns []string     `json:"columns"`
	Filters *FilterGroup `json:"filters"`
	Sort    []SortConfig `json:"sort"`
	Limit   int          `json:"limit"`
	Offset  int          `json:"offset"`
}

// QueryResponse represents the response from a query
type QueryResponse struct {
	Data  []map[string]interface{} `json:"data"`
	Total int64                    `json:"total"`
}

// handleQueryEntities handles POST /api/entities/{type}/query
//
//	@Summary		Query entities with filters
//	@Description	Queries entities of a specific type with advanced filtering, sorting, and pagination. Supports complex filter groups with AND/OR logic.
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			type	path		string			true	"Entity type (companies, end_users, opportunities, assets, tasks)"
//	@Param			request	body		QueryRequest	true	"Query parameters including columns, filters, sort, limit, and offset"
//	@Success		200		{object}	QueryResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid entity type or request body"
//	@Failure		401		{object}	docs.ErrorResponse	"Unauthorized"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/entities/{type}/query [post]
func (s *Server) handleQueryEntities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.PathValue("type")

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Set defaults
	if req.Limit <= 0 {
		req.Limit = 25
	} else if req.Limit > 10000 {
		// Cap at 10000 for exports, but allow higher than 100 for bulk operations
		req.Limit = 10000
	}
	if req.Offset < 0 {
		req.Offset = 0
	}

	// Build and execute query
	data, total, err := s.queryEntities(ctx, entityType, req)
	if err != nil {
		s.logger.Error("failed to query entities", "error", err, "entityType", entityType)
		s.errorResponse(w, http.StatusInternalServerError, "failed to query entities")
		return
	}

	s.jsonResponse(w, http.StatusOK, QueryResponse{
		Data:  data,
		Total: total,
	})
}

// queryEntities builds and executes a dynamic query
func (s *Server) queryEntities(ctx context.Context, entityType string, req QueryRequest) ([]map[string]interface{}, int64, error) {
	// Special handling for sentiment analytics filter
	var sentimentCompanyIDs []pgtype.UUID
	if entityType == "companies" && hasSentimentRiskFilter(req.Filters) {
		category, days := extractSentimentRiskParams(req.Filters)

		ids, err := s.queries.ListCompanyIDsBySentimentAnalytics(ctx, db.ListCompanyIDsBySentimentAnalyticsParams{
			Days:         days,
			RiskCategory: category,
		})
		if err != nil {
			return nil, 0, fmt.Errorf("failed to list companies by sentiment: %w", err)
		}
		sentimentCompanyIDs = ids
	}

	metadata := GetEntityMetadata(entityType)

	// Build maps for validation and special field detection
	validColumns := make(map[string]bool)
	specialFields := make(map[string]bool)
	for _, m := range metadata {
		validColumns[m.Name] = true
		if m.IsSpecial {
			specialFields[m.Name] = true
		}
	}

	// Build column list, excluding special fields that are filter-only (no DB representation)
	// Some special fields DO have a DB representation:
	// - Computed fields (e.g., "products") have a representation via JOINs
	// - Regular columns with special filter logic (e.g., "csm_owner") exist in the table
	columns := req.Columns
	if len(columns) == 0 {
		// Default to all fields except filter-only special fields
		columns = make([]string, 0, len(metadata))
		for _, m := range metadata {
			// Include if not special OR if it has a DB representation
			if !m.IsSpecial || hasDBRepresentation(entityType, m.Name) {
				columns = append(columns, m.Name)
			}
		}
	} else {
		// Filter out filter-only special fields (those without DB representation)
		filteredColumns := make([]string, 0, len(columns))
		for _, col := range columns {
			// Include if not special OR if it has a DB representation
			if !specialFields[col] || hasDBRepresentation(entityType, col) {
				filteredColumns = append(filteredColumns, col)
			}
		}
		columns = filteredColumns
	}

	// Validate columns against metadata
	for _, col := range columns {
		if !validColumns[col] {
			return nil, 0, fmt.Errorf("invalid column: %s", col)
		}
	}

	// Validate columns against security allowlist (prevents SQL injection)
	for _, col := range columns {
		// Skip computed fields - they don't directly access columns, they come from subqueries
		if IsComputedField(entityType, col) {
			continue
		}
		if !IsAllowedEntityColumn(entityType, col) {
			return nil, 0, fmt.Errorf("invalid column %q for entity %q", col, entityType)
		}
	}

	// Build WHERE clause
	whereClause, args := buildWhereClause(req.Filters, metadata, entityType)

	// Inject sentiment filter results
	if sentimentCompanyIDs != nil {
		if len(sentimentCompanyIDs) == 0 {
			return []map[string]interface{}{}, 0, nil
		}

		// Helper to format UUIDs for IN clause
		var ids []string
		for _, uuid := range sentimentCompanyIDs {
			ids = append(ids, fmt.Sprintf("'%x-%x-%x-%x-%x'", uuid.Bytes[0:4], uuid.Bytes[4:6], uuid.Bytes[6:8], uuid.Bytes[8:10], uuid.Bytes[10:16]))
		}

		sentimentClause := fmt.Sprintf("%s.id IN (%s)", GetTableName(entityType), strings.Join(ids, ","))

		if whereClause == "" {
			whereClause = sentimentClause
		} else {
			whereClause = fmt.Sprintf("(%s) AND %s", whereClause, sentimentClause)
		}
	}

	// Restrict the data explorer to customer accounts only. For non-company entity
	// types this also excludes rows whose company_id has no match in companies.
	customerScope := customerAccountTypeClause()
	if whereClause == "" {
		whereClause = customerScope
	} else {
		whereClause = fmt.Sprintf("(%s) AND %s", whereClause, customerScope)
	}

	// Build ORDER BY clause
	orderClause := buildOrderClause(req.Sort, validColumns, entityType)

	// Count query
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM %s", getSqlSource(entityType))
	if whereClause != "" {
		countQuery += " WHERE " + whereClause
	}

	var total int64
	err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count query failed: %w", err)
	}

	// Data query
	selectColumns := make([]string, len(columns))
	for i, col := range columns {
		selectColumns[i] = resolveColumn(entityType, col)
	}
	dataQuery := fmt.Sprintf("SELECT %s FROM %s", strings.Join(selectColumns, ", "), getSqlSource(entityType))
	if whereClause != "" {
		dataQuery += " WHERE " + whereClause
	}
	if orderClause != "" {
		dataQuery += " ORDER BY " + orderClause
	}
	dataQuery += fmt.Sprintf(" LIMIT %d OFFSET %d", req.Limit, req.Offset)

	rows, err := s.pool.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("data query failed: %w", err)
	}
	defer rows.Close()

	// Build result
	result := make([]map[string]interface{}, 0)
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get row values: %w", err)
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			row[col] = convertValue(values[i])
		}
		result = append(result, row)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("rows iteration failed: %w", err)
	}

	return result, total, nil
}

// customerAccountTypeClause returns a SQL predicate restricting results to
// companies whose Salesforce Account Type is "Customer". The companies table is
// always in scope: the companies entity queries it directly, and end_users,
// opportunities, assets, and tasks all join it via getSqlSource.
func customerAccountTypeClause() string {
	return "LOWER(TRIM(COALESCE(companies.raw->>'Type', ''))) = 'customer'"
}

// getSqlSource returns the FROM clause for an entity type, including necessary JOINs
func getSqlSource(entityType string) string {
	baseTable := GetTableName(entityType)

	// Start with computed field JOINs (must be first for companies to work correctly)
	sql := baseTable + BuildComputedFieldJoins(entityType, baseTable)

	// Add JOINs for related entities
	switch entityType {
	case "opportunities":
		sql = fmt.Sprintf("%s LEFT JOIN companies ON %s.company_id = companies.id", baseTable, baseTable)
	case "end_users":
		sql = fmt.Sprintf("%s LEFT JOIN companies ON %s.company_id = companies.id", baseTable, baseTable)
	case "assets":
		sql = fmt.Sprintf("%s LEFT JOIN companies ON %s.company_id = companies.id", baseTable, baseTable)
	case "tasks":
		sql = fmt.Sprintf("%s LEFT JOIN companies ON %s.company_id = companies.id", baseTable, baseTable)
	}

	return sql
}

// resolveColumn maps an API field name to a fully qualified SQL column name
func resolveColumn(entityType, field string) string {
	tableName := GetTableName(entityType)

	// Check for computed fields first
	if computedDef, ok := GetComputedFieldSQL(entityType, field); ok {
		// Check field type to determine how to handle NULL values
		metadata := GetEntityMetadata(entityType)
		for _, m := range metadata {
			if m.Name == field {
				// For numeric fields, use COALESCE with 0
				// For date/other fields, don't use COALESCE (let NULL be NULL)
				if m.Type == "number" {
					return fmt.Sprintf("COALESCE(%s.%s, 0)", computedDef.JoinAlias, field)
				}
				break
			}
		}
		// Default: just reference the column directly without COALESCE
		return fmt.Sprintf("%s.%s", computedDef.JoinAlias, field)
	}

	// Custom mappings for related entity fields
	if entityType == "opportunities" && field == "company_name" {
		return "companies.name"
	}
	if entityType == "end_users" && field == "company_name" {
		return "companies.name"
	}
	if entityType == "assets" && field == "company_name" {
		return "companies.name"
	}
	if entityType == "tasks" && field == "company_name" {
		return "companies.name"
	}

	// Default: prefix with table name to avoid ambiguity
	return fmt.Sprintf("%s.%s", tableName, field)
}

// filterOnlyFields are special fields that are used only for filtering and have no DB representation
// These should be excluded from SELECT queries
var filterOnlyFields = map[string]map[string]bool{
	"companies": {
		"sentiment_risk": true,
	},
}

// hasDBRepresentation checks if a special field has a database representation
// (either as a regular column or as a computed field via JOIN)
func hasDBRepresentation(entityType, fieldName string) bool {
	// Check if it's a computed field (has DB representation via JOIN)
	if IsComputedField(entityType, fieldName) {
		return true
	}

	// Check if it's a filter-only field (no DB representation)
	if fields, ok := filterOnlyFields[entityType]; ok {
		if fields[fieldName] {
			return false
		}
	}

	// Default: assume it has a DB representation (regular column)
	return true
}

// convertValue converts database values to JSON-friendly types
func convertValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}

	switch val := v.(type) {
	case [16]byte:
		// UUID - convert to string
		return fmt.Sprintf("%x-%x-%x-%x-%x", val[0:4], val[4:6], val[6:8], val[8:10], val[10:16])
	case []byte:
		// Could be JSON or other binary data
		var jsonVal interface{}
		if err := json.Unmarshal(val, &jsonVal); err == nil {
			return jsonVal
		}
		return string(val)
	default:
		return val
	}
}

// buildWhereClause builds a WHERE clause from a filter group
func buildWhereClause(filters *FilterGroup, metadata []FieldMetadata, entityType string) (string, []interface{}) {
	if filters == nil || len(filters.Conditions) == 0 {
		return "", nil
	}

	metadataMap := make(map[string]FieldMetadata)
	for _, m := range metadata {
		metadataMap[m.Name] = m
	}

	clause, args, _ := buildFilterGroup(filters, metadataMap, entityType, 1)
	return clause, args
}

// buildFilterGroup recursively builds a filter group
// buildFilterGroup recursively builds a filter group
func buildFilterGroup(group *FilterGroup, metadata map[string]FieldMetadata, entityType string, argIndex int) (string, []interface{}, int) {
	if group == nil || len(group.Conditions) == 0 {
		return "", nil, argIndex
	}

	logic := "AND"
	if strings.ToUpper(group.Logic) == "OR" {
		logic = "OR"
	}

	var clauses []string
	var args []interface{}

	for _, cond := range group.Conditions {
		condMap, ok := cond.(map[string]interface{})
		if !ok {
			continue
		}

		// Check if this is a nested group (has "logic" and "conditions")
		if _, hasLogic := condMap["logic"]; hasLogic {
			// Nested group
			nestedGroup := parseFilterGroup(condMap)
			if nestedGroup != nil {
				clause, nestedArgs, newIndex := buildFilterGroup(nestedGroup, metadata, entityType, argIndex)
				if clause != "" {
					clauses = append(clauses, "("+clause+")")
					args = append(args, nestedArgs...)
					argIndex = newIndex
				}
			}
		} else {
			// Single condition
			condition := parseFilterCondition(condMap)
			if condition != nil {
				clause, condArgs, newIndex := buildCondition(condition, metadata, entityType, argIndex)
				if clause != "" {
					clauses = append(clauses, clause)
					args = append(args, condArgs...)
					argIndex = newIndex
				}
			}
		}
	}

	if len(clauses) == 0 {
		return "", nil, argIndex
	}

	return strings.Join(clauses, " "+logic+" "), args, argIndex
}

// parseFilterGroup parses a map into a FilterGroup
func parseFilterGroup(m map[string]interface{}) *FilterGroup {
	group := &FilterGroup{}

	if logic, ok := m["logic"].(string); ok {
		group.Logic = logic
	}

	if conditions, ok := m["conditions"].([]interface{}); ok {
		group.Conditions = conditions
	}

	return group
}

// parseFilterCondition parses a map into a FilterCondition
func parseFilterCondition(m map[string]interface{}) *FilterCondition {
	cond := &FilterCondition{}

	if field, ok := m["field"].(string); ok {
		cond.Field = field
	}
	if operator, ok := m["operator"].(string); ok {
		cond.Operator = operator
	}
	cond.Value = m["value"]

	if cond.Field == "" || cond.Operator == "" {
		return nil
	}

	return cond
}

// buildCondition builds a single condition SQL clause
func buildCondition(cond *FilterCondition, metadata map[string]FieldMetadata, entityType string, argIndex int) (string, []interface{}, int) {
	fieldMeta, ok := metadata[cond.Field]
	if !ok {
		return "", nil, argIndex
	}

	// Handle special "products" multiselect filter that queries assets.family_name
	if fieldMeta.IsSpecial && cond.Field == "products" {
		return buildProductsMultiselectFilter(cond, entityType, argIndex)
	}

	// Handle special owner multiselect filters (csm_owner, cse_owner, csa_owner, owner_name)
	ownerFields := map[string]bool{"csm_owner": true, "cse_owner": true, "csa_owner": true, "owner_name": true}
	if fieldMeta.IsSpecial && ownerFields[cond.Field] {
		return buildOwnerMultiselectFilter(cond, entityType, argIndex)
	}

	// Skip sentiment_risk - it's handled separately via ListCompanyIDsBySentimentAnalytics
	if fieldMeta.IsSpecial && cond.Field == "sentiment_risk" {
		return "", nil, argIndex
	}

	field := resolveColumn(entityType, cond.Field)
	op := cond.Operator
	value := cond.Value

	// Skip conditions with empty values for operators that require a value
	// (except is_empty and is_not_empty which don't use the value)
	if op != "is_empty" && op != "is_not_empty" {
		if value == nil {
			return "", nil, argIndex
		}
		// Check for empty string values
		if strVal, ok := value.(string); ok && strVal == "" {
			return "", nil, argIndex
		}
	}

	var clause string
	var args []interface{}

	switch op {
	case "eq":
		clause = fmt.Sprintf("%s = $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "neq":
		clause = fmt.Sprintf("%s != $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "gt":
		clause = fmt.Sprintf("%s > $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "gte":
		clause = fmt.Sprintf("%s >= $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "lt":
		clause = fmt.Sprintf("%s < $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "lte":
		clause = fmt.Sprintf("%s <= $%d", field, argIndex)
		args = append(args, value)
		argIndex++

	case "contains":
		if fieldMeta.Type == "array" {
			// For comma-separated fields, use LIKE with wildcards
			clause = fmt.Sprintf("%s ILIKE $%d", field, argIndex)
			args = append(args, "%"+fmt.Sprintf("%v", value)+"%")
		} else {
			clause = fmt.Sprintf("%s ILIKE $%d", field, argIndex)
			args = append(args, "%"+fmt.Sprintf("%v", value)+"%")
		}
		argIndex++

	case "not_contains":
		if fieldMeta.Type == "array" {
			clause = fmt.Sprintf("(%s IS NULL OR %s NOT ILIKE $%d)", field, field, argIndex)
			args = append(args, "%"+fmt.Sprintf("%v", value)+"%")
		} else {
			clause = fmt.Sprintf("(%s IS NULL OR %s NOT ILIKE $%d)", field, field, argIndex)
			args = append(args, "%"+fmt.Sprintf("%v", value)+"%")
		}
		argIndex++

	case "starts_with":
		clause = fmt.Sprintf("%s ILIKE $%d", field, argIndex)
		args = append(args, fmt.Sprintf("%v", value)+"%")
		argIndex++

	case "ends_with":
		clause = fmt.Sprintf("%s ILIKE $%d", field, argIndex)
		args = append(args, "%"+fmt.Sprintf("%v", value))
		argIndex++

	case "is_empty":
		// UUID fields can only be NULL, not empty string
		if fieldMeta.Type == "uuid" {
			clause = fmt.Sprintf("%s IS NULL", field)
		} else {
			clause = fmt.Sprintf("(%s IS NULL OR %s = '')", field, field)
		}

	case "is_not_empty":
		// UUID fields can only be NULL, not empty string
		if fieldMeta.Type == "uuid" {
			clause = fmt.Sprintf("%s IS NOT NULL", field)
		} else {
			clause = fmt.Sprintf("(%s IS NOT NULL AND %s != '')", field, field)
		}

	default:
		return "", nil, argIndex
	}

	return clause, args, argIndex
}

// buildProductsMultiselectFilter builds a filter for the "products" multiselect field
// that filters entities based on multiple family_name values from associated assets
func buildProductsMultiselectFilter(cond *FilterCondition, entityType string, argIndex int) (string, []interface{}, int) {
	op := cond.Operator
	value := cond.Value

	// Skip if no value provided
	if value == nil {
		return "", nil, argIndex
	}

	// Value should be an array of strings
	var selectedProducts []string
	switch v := value.(type) {
	case []interface{}:
		for _, item := range v {
			if str, ok := item.(string); ok && str != "" {
				selectedProducts = append(selectedProducts, str)
			}
		}
	case []string:
		for _, str := range v {
			if str != "" {
				selectedProducts = append(selectedProducts, str)
			}
		}
	default:
		return "", nil, argIndex
	}

	if len(selectedProducts) == 0 {
		return "", nil, argIndex
	}

	tableName := GetTableName(entityType)
	var clause string
	var args []interface{}

	// Build the company join condition
	var companyJoin string
	if entityType == "companies" {
		companyJoin = fmt.Sprintf("assets.company_id = %s.id", tableName)
	} else if entityType == "assets" {
		// For assets entity, filter directly on family_name
		var placeholders []string
		for _, product := range selectedProducts {
			placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
			args = append(args, product)
			argIndex++
		}
		inClause := strings.Join(placeholders, ", ")

		switch op {
		case "any_of":
			clause = fmt.Sprintf("%s.family_name IN (%s)", tableName, inClause)
		case "all_of":
			// For assets, all_of doesn't make sense (a single asset has one family_name)
			// Treat it as any_of
			clause = fmt.Sprintf("%s.family_name IN (%s)", tableName, inClause)
		case "none_of":
			clause = fmt.Sprintf("(%s.family_name IS NULL OR %s.family_name NOT IN (%s))", tableName, tableName, inClause)
		}
		return clause, args, argIndex
	} else {
		// For end_users, opportunities, tasks - join via company_id
		companyJoin = fmt.Sprintf("assets.company_id = %s.company_id", tableName)
	}

	// Build placeholders for the IN clause
	var placeholders []string
	for _, product := range selectedProducts {
		placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
		args = append(args, product)
		argIndex++
	}
	inClause := strings.Join(placeholders, ", ")

	switch op {
	case "any_of":
		// Company has at least one of the selected products
		clause = fmt.Sprintf("EXISTS (SELECT 1 FROM assets WHERE %s AND assets.family_name IN (%s))", companyJoin, inClause)
	case "all_of":
		// Company has ALL of the selected products
		// Use a subquery that counts distinct matching products and compares to the expected count
		clause = fmt.Sprintf("(SELECT COUNT(DISTINCT assets.family_name) FROM assets WHERE %s AND assets.family_name IN (%s)) = %d",
			companyJoin, inClause, len(selectedProducts))
	case "none_of":
		// Company has NONE of the selected products
		clause = fmt.Sprintf("NOT EXISTS (SELECT 1 FROM assets WHERE %s AND assets.family_name IN (%s))", companyJoin, inClause)
	default:
		return "", nil, argIndex
	}

	return clause, args, argIndex
}

// buildOwnerMultiselectFilter builds a filter for owner multiselect fields (csm_owner, cse_owner, csa_owner, owner_name)
func buildOwnerMultiselectFilter(cond *FilterCondition, entityType string, argIndex int) (string, []interface{}, int) {
	op := cond.Operator
	value := cond.Value
	fieldName := cond.Field

	// Skip if no value provided
	if value == nil {
		return "", nil, argIndex
	}

	// Value should be an array of strings
	var selectedOwners []string
	switch v := value.(type) {
	case []interface{}:
		for _, item := range v {
			if str, ok := item.(string); ok && str != "" {
				selectedOwners = append(selectedOwners, str)
			}
		}
	case []string:
		for _, str := range v {
			if str != "" {
				selectedOwners = append(selectedOwners, str)
			}
		}
	default:
		return "", nil, argIndex
	}

	if len(selectedOwners) == 0 {
		return "", nil, argIndex
	}

	tableName := GetTableName(entityType)
	var clause string
	var args []interface{}

	// Build placeholders for the IN clause
	var placeholders []string
	for _, owner := range selectedOwners {
		placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
		args = append(args, owner)
		argIndex++
	}
	inClause := strings.Join(placeholders, ", ")

	// Owner fields are direct columns on companies
	if entityType == "companies" {
		switch op {
		case "any_of":
			clause = fmt.Sprintf("%s.%s IN (%s)", tableName, fieldName, inClause)
		case "all_of":
			// For a single value field, all_of is the same as any_of
			clause = fmt.Sprintf("%s.%s IN (%s)", tableName, fieldName, inClause)
		case "none_of":
			clause = fmt.Sprintf("(%s.%s IS NULL OR %s.%s NOT IN (%s))", tableName, fieldName, tableName, fieldName, inClause)
		default:
			return "", nil, argIndex
		}
	} else {
		// For other entities, join via company_id to get the owner field
		switch op {
		case "any_of":
			clause = fmt.Sprintf("EXISTS (SELECT 1 FROM companies c WHERE c.id = %s.company_id AND c.%s IN (%s))", tableName, fieldName, inClause)
		case "all_of":
			clause = fmt.Sprintf("EXISTS (SELECT 1 FROM companies c WHERE c.id = %s.company_id AND c.%s IN (%s))", tableName, fieldName, inClause)
		case "none_of":
			clause = fmt.Sprintf("NOT EXISTS (SELECT 1 FROM companies c WHERE c.id = %s.company_id AND c.%s IN (%s))", tableName, fieldName, inClause)
		default:
			return "", nil, argIndex
		}
	}

	return clause, args, argIndex
}

// buildOrderClause builds an ORDER BY clause
func buildOrderClause(sort []SortConfig, validColumns map[string]bool, entityType string) string {
	if len(sort) == 0 {
		return ""
	}

	var parts []string
	for _, s := range sort {
		if !validColumns[s.Field] {
			continue
		}

		dir := "ASC"
		if strings.ToUpper(s.Direction) == "DESC" {
			dir = "DESC"
		}

		parts = append(parts, resolveColumn(entityType, s.Field)+" "+dir)
	}

	return strings.Join(parts, ", ")
}

// handleSimpleEntityList provides a simple GET endpoint for listing entities
//
//	@Summary		List entities
//	@Description	Lists entities of a specific type with basic pagination. For advanced filtering, use the query endpoint instead.
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			type	path		string	true	"Entity type (companies, end_users, opportunities, assets, tasks)"
//	@Param			limit	query		int		false	"Maximum number of entities to return (default 25, max 100)"
//	@Param			offset	query		int		false	"Number of entities to skip (default 0)"
//	@Success		200		{object}	QueryResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid entity type"
//	@Failure		401		{object}	docs.ErrorResponse	"Unauthorized"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/entities/{type} [get]
func (s *Server) handleSimpleEntityList(w http.ResponseWriter, r *http.Request) {
	entityType := r.PathValue("type")

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	// Parse query params
	limit := 25
	offset := 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	req := QueryRequest{
		Limit:  limit,
		Offset: offset,
	}

	// Use a detached context with timeout so the DB query completes even if the client
	// disconnects (e.g. territory page navigates away), avoiding "context canceled" errors.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	data, total, err := s.queryEntities(ctx, entityType, req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			s.logger.Debug("list entities canceled", "entityType", entityType)
			return
		}
		s.logger.Error("failed to list entities", "error", err, "entityType", entityType)
		s.errorResponse(w, http.StatusInternalServerError, "failed to list entities")
		return
	}

	s.jsonResponse(w, http.StatusOK, QueryResponse{
		Data:  data,
		Total: total,
	})
}

// handleGetEntity handles GET /api/entities/{type}/{id}
//
//	@Summary		Get entity by ID
//	@Description	Retrieves a single entity of a specific type by its unique identifier
//	@Tags			entities
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			type	path		string	true	"Entity type (companies, end_users, opportunities, assets, tasks)"
//	@Param			id		path		string	true	"Entity UUID"
//	@Success		200		{object}	map[string]interface{}	"Entity data as key-value pairs"
//	@Failure		400		{object}	docs.ErrorResponse		"Invalid entity type or ID"
//	@Failure		401		{object}	docs.ErrorResponse		"Unauthorized"
//	@Failure		404		{object}	docs.ErrorResponse		"Entity not found"
//	@Failure		500		{object}	docs.ErrorResponse		"Server error"
//	@Router			/entities/{type}/{id} [get]
func (s *Server) handleGetEntity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.PathValue("type")
	id := r.PathValue("id")

	if !ValidEntityType(entityType) {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity type")
		return
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid entity ID")
		return
	}

	// Reuse generic query logic but filter by ID
	req := QueryRequest{
		Limit: 1,
		Filters: &FilterGroup{
			Logic: "AND",
			Conditions: []interface{}{
				map[string]interface{}{
					"field":    "id",
					"operator": "eq",
					"value":    uuidToString(uuid),
				},
			},
		},
	}

	data, _, err := s.queryEntities(ctx, entityType, req)
	if err != nil {
		s.logger.Error("failed to get entity", "error", err, "entityType", entityType, "id", id)
		s.errorResponse(w, http.StatusInternalServerError, "failed to get entity")
		return
	}

	if len(data) == 0 {
		s.errorResponse(w, http.StatusNotFound, "entity not found")
		return
	}

	// Return the single entity object, not an array
	s.jsonResponse(w, http.StatusOK, data[0])
}

// hasSentimentRiskFilter checks if the filter group contains a sentiment risk filter
func hasSentimentRiskFilter(filters *FilterGroup) bool {
	if filters == nil {
		return false
	}
	for _, cond := range filters.Conditions {
		if condMap, ok := cond.(map[string]interface{}); ok {
			if field, ok := condMap["field"].(string); ok && field == "sentiment_risk" {
				return true
			}
			// Recursive check for nested groups
			if _, hasLogic := condMap["logic"]; hasLogic {
				nestedGroup := parseFilterGroup(condMap)
				if hasSentimentRiskFilter(nestedGroup) {
					return true
				}
			}
		}
	}
	return false
}

// extractSentimentRiskParams extracts parameters for the sentiment risk filter
// Returns (riskCategory, days)
func extractSentimentRiskParams(filters *FilterGroup) (string, int32) {
	if filters == nil {
		return "", 90
	}

	for _, cond := range filters.Conditions {
		if condMap, ok := cond.(map[string]interface{}); ok {
			if field, ok := condMap["field"].(string); ok && field == "sentiment_risk" {
				category, _ := condMap["value"].(string)
				days := int32(90) // Default

				// Try to extract time range if present in the condition map (custom property)
				if tr, ok := condMap["timeRange"]; ok {
					switch v := tr.(type) {
					case float64:
						days = int32(v)
					case int:
						days = int32(v)
					case string:
						if d, err := strconv.Atoi(v); err == nil {
							days = int32(d)
						}
					}
				}
				return category, days
			}

			// Recursive check
			if _, hasLogic := condMap["logic"]; hasLogic {
				nestedGroup := parseFilterGroup(condMap)
				if cat, d := extractSentimentRiskParams(nestedGroup); cat != "" {
					return cat, d
				}
			}
		}
	}
	return "", 90
}
