import { useState, useMemo, useCallback } from "react";
import type { ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Checkbox } from "@/components/ui/checkbox";
import { cn } from "@/lib/utils";
import {
  ChevronUp,
  ChevronDown,
  ChevronsUpDown,
  ChevronRight,
  Heart,
} from "lucide-react";
import type { ColumnConfig, SortConfig, FieldMetadata } from "./types";

// CSM Health Score labels and colors - matches account details page
const CSM_HEALTH_CONFIG: Record<number, { label: string; color: string; bgColor: string; borderColor: string }> = {
  1: { label: "Very Bad", color: "text-red-700 dark:text-red-400", bgColor: "bg-red-100 dark:bg-red-950/50", borderColor: "border-red-200 dark:border-red-800" },
  2: { label: "Bad", color: "text-orange-700 dark:text-orange-400", bgColor: "bg-orange-100 dark:bg-orange-950/50", borderColor: "border-orange-200 dark:border-orange-800" },
  3: { label: "Neutral", color: "text-yellow-700 dark:text-yellow-400", bgColor: "bg-yellow-100 dark:bg-yellow-950/50", borderColor: "border-yellow-200 dark:border-yellow-800" },
  4: { label: "Good", color: "text-green-600 dark:text-green-400", bgColor: "bg-green-100 dark:bg-green-950/50", borderColor: "border-green-200 dark:border-green-800" },
  5: { label: "Very Good", color: "text-emerald-700 dark:text-emerald-400", bgColor: "bg-emerald-100 dark:bg-emerald-950/50", borderColor: "border-emerald-200 dark:border-emerald-800" },
};

// Map entity types to their detail page routes
const ENTITY_DETAIL_ROUTES: Record<string, string> = {
  companies: "/accounts",
  opportunities: "/data/opportunities",
};

interface GroupedDataTableProps {
  data: Record<string, unknown>[];
  columns: ColumnConfig[];
  metadata: FieldMetadata[];
  sort: SortConfig[];
  onSort: (field: string) => void;
  groupBy: string;
  isLoading?: boolean;
  isFetching?: boolean;
  entityType?: string;
  selectedIds?: Set<string>;
  onSelectionChange?: (selectedIds: Set<string>) => void;
  selectAllActive?: boolean;
}

interface GroupData {
  value: string;
  displayValue: string;
  rows: Record<string, unknown>[];
}

export function GroupedDataTable({
  data,
  columns,
  metadata,
  sort,
  onSort,
  groupBy,
  isLoading,
  isFetching,
  entityType,
  selectedIds = new Set(),
  onSelectionChange,
  selectAllActive = false,
}: GroupedDataTableProps) {
  const navigate = useNavigate();
  const [expandedGroups, setExpandedGroups] = useState<Set<string>>(
    () => new Set()
  );

  // Check if this entity type has a detail page
  const detailRoute = entityType ? ENTITY_DETAIL_ROUTES[entityType] : undefined;

  // Build a map of field name to metadata for quick lookup
  const metadataMap = useMemo(() => {
    const map: Record<string, FieldMetadata> = {};
    for (const m of metadata) {
      map[m.name] = m;
    }
    return map;
  }, [metadata]);

  // Get the label for the groupBy field
  const groupByLabel = useMemo(() => {
    return metadataMap[groupBy]?.label ?? groupBy;
  }, [metadataMap, groupBy]);

  // Get visible columns in order (excluding the groupBy column)
  const visibleColumns = useMemo(() => {
    return columns.filter((c) => c.visible && c.field !== groupBy);
  }, [columns, groupBy]);

  // Check if the groupBy field is a multiselect type (comma-separated values)
  const isMultiselectGrouping = useMemo(() => {
    const fieldMeta = metadataMap[groupBy];
    return fieldMeta?.type === 'multiselect';
  }, [metadataMap, groupBy]);

  // Group the data by the groupBy field
  // For multiselect fields, split by comma and place each row in multiple groups
  const groups = useMemo(() => {
    const groupMap = new Map<string, Record<string, unknown>[]>();

    for (const row of data) {
      const rawValue = row[groupBy];
      
      // Handle null/undefined/empty values
      if (rawValue === null || rawValue === undefined || rawValue === "") {
        const key = "__unassigned__";
        if (!groupMap.has(key)) {
          groupMap.set(key, []);
        }
        groupMap.get(key)!.push(row);
        continue;
      }

      const stringValue = String(rawValue);

      // For multiselect fields, split by comma and add to each group
      if (isMultiselectGrouping && stringValue.includes(',')) {
        const values = stringValue.split(',').map(v => v.trim()).filter(v => v !== '');
        
        if (values.length === 0) {
          // All values were empty after trimming
          const key = "__unassigned__";
          if (!groupMap.has(key)) {
            groupMap.set(key, []);
          }
          groupMap.get(key)!.push(row);
        } else {
          // Add row to each individual value's group
          for (const val of values) {
            if (!groupMap.has(val)) {
              groupMap.set(val, []);
            }
            groupMap.get(val)!.push(row);
          }
        }
      } else {
        // Single value (or non-multiselect field) - use as-is
        const key = stringValue;
        if (!groupMap.has(key)) {
          groupMap.set(key, []);
        }
        groupMap.get(key)!.push(row);
      }
    }

    // Convert to array and sort (unassigned at end)
    const result: GroupData[] = [];
    const sortedKeys = Array.from(groupMap.keys()).sort((a, b) => {
      if (a === "__unassigned__") return 1;
      if (b === "__unassigned__") return -1;
      return a.localeCompare(b);
    });

    for (const key of sortedKeys) {
      result.push({
        value: key,
        displayValue: key === "__unassigned__" ? "Unassigned" : key,
        rows: groupMap.get(key)!,
      });
    }

    return result;
  }, [data, groupBy, isMultiselectGrouping]);

  // Initialize expanded groups (expand first 3 by default)
  useMemo(() => {
    if (expandedGroups.size === 0 && groups.length > 0) {
      const initial = new Set(groups.slice(0, 3).map((g) => g.value));
      setExpandedGroups(initial);
    }
  }, [groups]);

  // Toggle group expansion
  const toggleGroup = useCallback((groupValue: string) => {
    setExpandedGroups((prev) => {
      const next = new Set(prev);
      if (next.has(groupValue)) {
        next.delete(groupValue);
      } else {
        next.add(groupValue);
      }
      return next;
    });
  }, []);

  // Handle row click for navigation
  const handleRowClick = useCallback(
    (row: Record<string, unknown>) => {
      if (detailRoute && row.id) {
        navigate(`${detailRoute}/${row.id}`);
      }
    },
    [detailRoute, navigate]
  );

  // Handle selecting all rows in a group
  const handleSelectGroup = useCallback(
    (group: GroupData, checked: boolean) => {
      if (!onSelectionChange) return;
      const newSelection = new Set(selectedIds);
      for (const row of group.rows) {
        const id = String(row.id);
        if (checked) {
          newSelection.add(id);
        } else {
          newSelection.delete(id);
        }
      }
      onSelectionChange(newSelection);
    },
    [selectedIds, onSelectionChange]
  );

  // Handle selecting a single row
  const handleSelectRow = useCallback(
    (id: string, checked: boolean) => {
      if (!onSelectionChange) return;
      const newSelection = new Set(selectedIds);
      if (checked) {
        newSelection.add(id);
      } else {
        newSelection.delete(id);
      }
      onSelectionChange(newSelection);
    },
    [selectedIds, onSelectionChange]
  );

  // Check if all rows in a group are selected
  const isGroupFullySelected = useCallback(
    (group: GroupData) => {
      if (selectAllActive) return true;
      return group.rows.every((row) => selectedIds.has(String(row.id)));
    },
    [selectedIds, selectAllActive]
  );

  // Check if some rows in a group are selected
  const isGroupPartiallySelected = useCallback(
    (group: GroupData) => {
      if (selectAllActive) return false;
      const selectedCount = group.rows.filter((row) =>
        selectedIds.has(String(row.id))
      ).length;
      return selectedCount > 0 && selectedCount < group.rows.length;
    },
    [selectedIds, selectAllActive]
  );

  // Get current sort direction for a field
  const getSortDirection = (field: string): "asc" | "desc" | null => {
    const s = sort.find((s) => s.field === field);
    return s?.direction ?? null;
  };

  // Render health score badge
  const renderHealthScore = (value: unknown): ReactNode => {
    if (value === null || value === undefined) {
      return <span className="text-muted-foreground">-</span>;
    }

    const score = typeof value === "number" ? value : parseInt(String(value), 10);
    if (isNaN(score) || score < 1 || score > 5) {
      return <span className="text-muted-foreground">-</span>;
    }

    const config = CSM_HEALTH_CONFIG[score];
    return (
      <div
        className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs font-medium border ${config.bgColor} ${config.color} ${config.borderColor}`}
        title={config.label}
      >
        <Heart className="h-3 w-3" />
        <span>{score}</span>
      </div>
    );
  };

  // Format cell value based on field type
  const formatValue = (value: unknown, field: string): string => {
    if (value === null || value === undefined) {
      return "-";
    }

    const fieldMeta = metadataMap[field];
    if (!fieldMeta) {
      return String(value);
    }

    switch (fieldMeta.type) {
      case "boolean":
        return value ? "Yes" : "No";
      case "date":
        if (typeof value === "string") {
          const date = new Date(value);
          if (!isNaN(date.getTime())) {
            return date.toLocaleDateString();
          }
        }
        return String(value);
      case "number":
        if (typeof value === "number") {
          if (
            field.toLowerCase().includes("arr") ||
            field.toLowerCase().includes("value")
          ) {
            return new Intl.NumberFormat("en-US", {
              style: "currency",
              currency: "USD",
              minimumFractionDigits: 0,
              maximumFractionDigits: 0,
            }).format(value);
          }
          return new Intl.NumberFormat("en-US").format(value);
        }
        return String(value);
      default:
        return String(value);
    }
  };

  // Render cell content - handles special fields with custom rendering
  const renderCell = (value: unknown, field: string): ReactNode => {
    // Special rendering for health score fields
    if (field === "csm_health_score" || field === "csmHealthScore") {
      return renderHealthScore(value);
    }
    
    return formatValue(value, field);
  };

  const selectionEnabled = !!onSelectionChange;

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-64 text-muted-foreground">
        Loading...
      </div>
    );
  }

  if (data.length === 0) {
    return (
      <div className="flex items-center justify-center h-64 text-muted-foreground">
        No data found
      </div>
    );
  }

  return (
    <div className={`space-y-3 ${isFetching ? "opacity-70" : ""}`}>
      {/* Group summary */}
      <div className="px-4 py-2 text-sm text-muted-foreground">
        Grouped by <span className="font-medium text-foreground">{groupByLabel}</span>
        <span className="mx-2">·</span>
        {groups.length} groups
        <span className="mx-2">·</span>
        {data.length} total records
        {isMultiselectGrouping && (
          <span className="ml-2 text-xs text-muted-foreground/70">
            (records may appear in multiple groups)
          </span>
        )}
      </div>

      {/* Groups */}
      {groups.map((group) => {
        const isExpanded = expandedGroups.has(group.value);
        const isFullySelected = isGroupFullySelected(group);
        const isPartiallySelected = isGroupPartiallySelected(group);

        return (
          <div
            key={group.value}
            className="rounded-lg border border-border/50 bg-card/30 backdrop-blur-sm overflow-hidden"
          >
            {/* Group Header */}
            <button
              onClick={() => toggleGroup(group.value)}
              className={cn(
                "w-full flex items-center gap-3 px-4 py-3 text-left transition-colors",
                "hover:bg-secondary/50",
                isExpanded && "border-b border-border/30"
              )}
            >
              <ChevronRight
                className={cn(
                  "h-4 w-4 text-muted-foreground transition-transform duration-200",
                  isExpanded && "rotate-90"
                )}
              />

              {selectionEnabled && (
                <Checkbox
                  checked={
                    isPartiallySelected ? "indeterminate" : isFullySelected
                  }
                  onCheckedChange={(checked) =>
                    handleSelectGroup(group, checked === true)
                  }
                  onClick={(e) => e.stopPropagation()}
                  aria-label={`Select all in ${group.displayValue}`}
                />
              )}

              <span className="flex-1 font-medium text-foreground">
                {group.displayValue}
              </span>

              <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-violet-500/15 text-violet-400 tabular-nums">
                {group.rows.length} {group.rows.length === 1 ? "record" : "records"}
              </span>
            </button>

            {/* Group Content */}
            <div
              className={cn(
                "overflow-hidden transition-all duration-200",
                isExpanded ? "max-h-[2000px] opacity-100" : "max-h-0 opacity-0"
              )}
            >
              <Table>
                <TableHeader>
                  <TableRow>
                    {selectionEnabled && <TableHead className="w-[40px]" />}
                    {visibleColumns.map((col) => {
                      const fieldMeta = metadataMap[col.field];
                      const sortable = fieldMeta?.sortable ?? false;
                      const sortDir = getSortDirection(col.field);

                      return (
                        <TableHead
                          key={col.field}
                          style={{
                            width: col.width ? `${col.width}px` : undefined,
                          }}
                          className={sortable ? "cursor-pointer select-none" : ""}
                          onClick={() => sortable && onSort(col.field)}
                        >
                          <div className="flex items-center gap-1">
                            <span>{fieldMeta?.label ?? col.field}</span>
                            {sortable && (
                              <span className="text-muted-foreground">
                                {sortDir === "asc" ? (
                                  <ChevronUp className="h-4 w-4" />
                                ) : sortDir === "desc" ? (
                                  <ChevronDown className="h-4 w-4" />
                                ) : (
                                  <ChevronsUpDown className="h-4 w-4 opacity-50" />
                                )}
                              </span>
                            )}
                          </div>
                        </TableHead>
                      );
                    })}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {group.rows.map((row, rowIndex) => {
                    const rowId = String(row.id);
                    const isSelected = selectAllActive || selectedIds.has(rowId);

                    return (
                      <TableRow
                        key={rowId || rowIndex}
                        className={`${detailRoute ? "cursor-pointer" : ""} ${
                          isSelected ? "bg-muted/50" : "hover:bg-muted/50"
                        }`}
                        onClick={() => handleRowClick(row)}
                      >
                        {selectionEnabled && (
                          <TableCell className="w-[40px]">
                            <Checkbox
                              checked={isSelected}
                              onCheckedChange={(checked) =>
                                handleSelectRow(rowId, !!checked)
                              }
                              onClick={(e) => e.stopPropagation()}
                              aria-label={`Select row ${rowIndex + 1}`}
                            />
                          </TableCell>
                        )}
                        {visibleColumns.map((col) => (
                          <TableCell key={col.field}>
                            {renderCell(row[col.field], col.field)}
                          </TableCell>
                        ))}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </div>
          </div>
        );
      })}
    </div>
  );
}
