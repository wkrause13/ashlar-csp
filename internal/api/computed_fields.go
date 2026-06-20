package api

import "fmt"

// ComputedFieldDefinition defines a field computed via SQL subquery
type ComputedFieldDefinition struct {
	Name        string // Field name in API
	SubquerySQL string // SQL subquery that returns id and computed value
	JoinAlias   string // Alias for the subquery in JOIN
	JoinType    string // "LEFT JOIN" or "INNER JOIN"
	JoinColumn  string // Column to join on (defaults to "id" if empty)
}

// computedFieldRegistry maps entity type -> field name -> definition
var computedFieldRegistry = map[string]map[string]ComputedFieldDefinition{
	"companies": {
		"arr": {
			Name:       "arr",
			JoinAlias:  "company_arr",
			JoinType:   "LEFT JOIN",
			JoinColumn: "company_id",
			SubquerySQL: `SELECT company_id, COALESCE(SUM(arr), 0)::numeric AS arr
				FROM opportunities
				WHERE stage_name = 'Closed Won'
				  AND company_id IS NOT NULL
				  AND term_start_date <= CURRENT_DATE
				  AND term_end_date >= CURRENT_DATE
				GROUP BY company_id`,
		},
		"next_renewal_date": {
			Name:       "next_renewal_date",
			JoinAlias:  "company_renewal",
			JoinType:   "LEFT JOIN",
			JoinColumn: "company_id",
			SubquerySQL: `SELECT company_id, MIN(term_end_date) AS next_renewal_date
				FROM opportunities
				WHERE stage_name = 'Closed Won'
				  AND company_id IS NOT NULL
				  AND term_end_date >= CURRENT_DATE
				GROUP BY company_id`,
		},
		"health_status": {
			Name:       "health_status",
			JoinAlias:  "company_health",
			JoinType:   "LEFT JOIN",
			JoinColumn: "company_id",
			SubquerySQL: `SELECT company_id, health_status
				FROM account_health_status`,
		},
		"products": {
			Name:       "products",
			JoinAlias:  "company_products",
			JoinType:   "LEFT JOIN",
			JoinColumn: "company_id",
			SubquerySQL: `SELECT company_id, STRING_AGG(DISTINCT family_name, ', ' ORDER BY family_name) AS products
				FROM assets
				WHERE company_id IS NOT NULL
				  AND family_name IS NOT NULL
				  AND family_name != ''
				GROUP BY company_id`,
		},
	},
}

// GetComputedFields returns all computed fields for an entity type
func GetComputedFields(entityType string) []ComputedFieldDefinition {
	fields := computedFieldRegistry[entityType]
	result := make([]ComputedFieldDefinition, 0, len(fields))
	for _, def := range fields {
		result = append(result, def)
	}
	return result
}

// IsComputedField checks if a field is computed
func IsComputedField(entityType, fieldName string) bool {
	fields := computedFieldRegistry[entityType]
	_, ok := fields[fieldName]
	return ok
}

// GetComputedFieldSQL returns the definition for a computed field
func GetComputedFieldSQL(entityType, fieldName string) (ComputedFieldDefinition, bool) {
	fields := computedFieldRegistry[entityType]
	def, ok := fields[fieldName]
	return def, ok
}

// BuildComputedFieldJoins returns the SQL JOIN clauses for computed fields
func BuildComputedFieldJoins(entityType, baseTable string) string {
	computedFields := GetComputedFields(entityType)
	if len(computedFields) == 0 {
		return ""
	}

	var joins string
	for _, cf := range computedFields {
		joinColumn := cf.JoinColumn
		if joinColumn == "" {
			joinColumn = "id"
		}
		joins += fmt.Sprintf(" %s (%s) AS %s ON %s.id = %s.%s",
			cf.JoinType, cf.SubquerySQL, cf.JoinAlias, baseTable, cf.JoinAlias, joinColumn)
	}
	return joins
}
