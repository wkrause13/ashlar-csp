// Re-export types from the main types file for convenience
export type {
  EntityType,
  FilterCondition,
  FilterGroup,
  ColumnConfig,
  SortConfig,
  ViewConfig,
  View,
  CreateViewRequest,
  UpdateViewRequest,
  QueryParams,
  QueryResult,
  FieldMetadata,
  FieldType,
} from '@/api/types'

export { isFilterGroup, OPERATOR_LABELS, ENTITY_LABELS } from '@/api/types'

import type { FilterCondition, FilterGroup, ColumnConfig, SortConfig } from '@/api/types'

// Additional component-specific types

export interface DataTableState {
  columns: ColumnConfig[]
  filters: FilterGroup
  sort: SortConfig[]
  pageSize: number
  page: number
}

// Generate a unique ID for filter conditions/groups
let idCounter = 0
export function generateFilterId(): string {
  return `filter-${Date.now()}-${++idCounter}`
}

// Default empty filter group
export const EMPTY_FILTER_GROUP: FilterGroup = {
  id: 'root',
  logic: 'AND',
  conditions: [],
}

// Create a new empty filter condition
export function createEmptyCondition(field: string, initialOperator: string = 'eq'): FilterCondition {
  return {
    id: generateFilterId(),
    field,
    operator: initialOperator,
    value: '',
  }
}

// Create a new empty filter group
export function createEmptyGroup(): FilterGroup {
  return {
    id: generateFilterId(),
    logic: 'AND',
    conditions: [],
  }
}
