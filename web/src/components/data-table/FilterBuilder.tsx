import { useCallback, memo, useRef } from "react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Plus, FolderPlus, X } from "lucide-react";
import { FilterRule } from "./FilterRule";
import type { FilterGroup, FilterCondition, FieldMetadata } from "./types";
import { isFilterGroup, createEmptyCondition, createEmptyGroup } from "./types";

interface FilterBuilderProps {
  filters: FilterGroup;
  metadata: FieldMetadata[];
  onChange: (filters: FilterGroup) => void;
  isRoot?: boolean;
}

export function FilterBuilder({
  filters,
  metadata,
  onChange,
  isRoot = true,
}: FilterBuilderProps) {
  // Use refs to always have access to current values without recreating callbacks
  const filtersRef = useRef(filters);
  const onChangeRef = useRef(onChange);
  // eslint-disable-next-line react-hooks/refs
  filtersRef.current = filters;
  // eslint-disable-next-line react-hooks/refs
  onChangeRef.current = onChange;

  // Toggle between AND and OR
  const toggleLogic = useCallback(() => {
    const f = filtersRef.current;
    onChangeRef.current({
      ...f,
      logic: f.logic === "AND" ? "OR" : "AND",
    });
  }, []);

  // Helper to determine default operator
  const getDefaultOperator = useCallback(
    (field: string): string => {
      const fieldMeta = metadata.find((m) => m.name === field);
      if (!fieldMeta) return "eq";

      // Prefer "contains" if available
      if (fieldMeta.operators.includes("contains")) {
        return "contains";
      }
      // Fallback to first available operator
      return fieldMeta.operators[0] ?? "eq";
    },
    [metadata]
  );

  // Add a new rule
  const addRule = useCallback(() => {
    const f = filtersRef.current;
    const firstField = metadata.find((m) => m.filterable)?.name ?? "name";
    const defaultOp = getDefaultOperator(firstField);

    onChangeRef.current({
      ...f,
      conditions: [
        ...f.conditions,
        createEmptyCondition(firstField, defaultOp),
      ],
    });
  }, [metadata, getDefaultOperator]);

  // Add a new group
  const addGroup = useCallback(() => {
    const f = filtersRef.current;
    onChangeRef.current({
      ...f,
      conditions: [...f.conditions, createEmptyGroup()],
    });
  }, []);

  // Clear all filters
  const clearAll = useCallback(() => {
    const f = filtersRef.current;
    onChangeRef.current({
      id: f.id,
      logic: "AND",
      conditions: [],
    });
  }, []);

  // Create stable handler factories that use refs internally
  const updateCondition = useCallback(
    (id: string, updated: FilterCondition | FilterGroup) => {
      const f = filtersRef.current;
      onChangeRef.current({
        ...f,
        conditions: f.conditions.map((c) => (c.id === id ? updated : c)),
      });
    },
    []
  );

  const removeCondition = useCallback((id: string) => {
    const f = filtersRef.current;
    onChangeRef.current({
      ...f,
      conditions: f.conditions.filter((c) => c.id !== id),
    });
  }, []);

  const hasFilters = filters.conditions.length > 0;

  return (
    <div
      className={`space-y-2 ${
        !isRoot ? "ml-6 pl-4 border-l-2 border-muted" : ""
      }`}
    >
      {/* Header with logic toggle */}
      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          onClick={toggleLogic}
          className="font-mono"
        >
          {filters.logic === "AND" ? "ALL" : "ANY"}
        </Button>
        <span className="text-sm text-muted-foreground">
          {filters.logic === "AND"
            ? "Match all of the following rules"
            : "Match any of the following rules"}
        </span>
        {isRoot && hasFilters && (
          <Button
            variant="ghost"
            size="sm"
            onClick={clearAll}
            className="ml-auto text-muted-foreground"
          >
            Clear all
          </Button>
        )}
      </div>

      {/* Conditions */}
      <div className="space-y-2">
        {filters.conditions.map((condition) => (
          <FilterConditionRow
            key={condition.id}
            condition={condition}
            metadata={metadata}
            onUpdate={updateCondition}
            onRemove={removeCondition}
          />
        ))}
      </div>

      {/* Add buttons */}
      <div className="flex items-center gap-2 pt-2">
        <Button variant="outline" size="sm" onClick={addRule}>
          <Plus className="h-4 w-4 mr-1" />
          Add Rule
        </Button>
        <Button variant="outline" size="sm" onClick={addGroup}>
          <FolderPlus className="h-4 w-4 mr-1" />
          Add Group
        </Button>
      </div>

      {/* Summary badge for root */}
      {isRoot && hasFilters && (
        <div className="pt-2">
          <Badge variant="secondary">
            {countRules(filters)} filter{countRules(filters) !== 1 ? "s" : ""}{" "}
            active
          </Badge>
        </div>
      )}
    </div>
  );
}

// Separate component for each condition row to enable proper memoization
interface FilterConditionRowProps {
  condition: FilterCondition | FilterGroup;
  metadata: FieldMetadata[];
  onUpdate: (id: string, condition: FilterCondition | FilterGroup) => void;
  onRemove: (id: string) => void;
}

const FilterConditionRow = memo(function FilterConditionRow({
  condition,
  metadata,
  onUpdate,
  onRemove,
}: FilterConditionRowProps) {
  // Create stable bound handlers using useCallback with condition.id
  const handleUpdate = useCallback(
    (updated: FilterCondition | FilterGroup) => {
      onUpdate(condition.id, updated);
    },
    [condition.id, onUpdate]
  );

  const handleRemove = useCallback(() => {
    onRemove(condition.id);
  }, [condition.id, onRemove]);

  if (isFilterGroup(condition)) {
    return (
      <div className="relative">
        <Button
          variant="ghost"
          size="icon"
          className="absolute -left-8 top-0"
          onClick={handleRemove}
        >
          <X className="h-4 w-4" />
        </Button>
        <FilterBuilder
          filters={condition}
          metadata={metadata}
          onChange={handleUpdate}
          isRoot={false}
        />
      </div>
    );
  }

  return (
    <FilterRule
      condition={condition}
      metadata={metadata}
      onChange={handleUpdate}
      onRemove={handleRemove}
    />
  );
});

// Count total rules recursively
function countRules(group: FilterGroup): number {
  let count = 0;
  for (const cond of group.conditions) {
    if (isFilterGroup(cond)) {
      count += countRules(cond);
    } else {
      count++;
    }
  }
  return count;
}
