import { useMemo, useCallback } from "react";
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
import { ChevronUp, ChevronDown, ChevronsUpDown, Heart } from "lucide-react";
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

interface DataTableProps {
  data: Record<string, unknown>[];
  columns: ColumnConfig[];
  metadata: FieldMetadata[];
  sort: SortConfig[];
  onSort: (field: string) => void;
  isLoading?: boolean;
  isFetching?: boolean;
  entityType?: string;
  selectedIds?: Set<string>;
  onSelectionChange?: (selectedIds: Set<string>) => void;
  selectAllActive?: boolean;
}

export function DataTable({
  data,
  columns,
  metadata,
  sort,
  onSort,
  isLoading,
  isFetching,
  entityType,
  selectedIds = new Set(),
  onSelectionChange,
  selectAllActive = false,
}: DataTableProps) {
  const navigate = useNavigate();

  // Check if this entity type has a detail page
  const detailRoute = entityType ? ENTITY_DETAIL_ROUTES[entityType] : undefined;

  // Get IDs of current page rows
  const currentPageIds = useMemo(() => {
    return data.map((row) => String(row.id)).filter(Boolean);
  }, [data]);

  // Check if all rows on current page are selected
  const allCurrentPageSelected = useMemo(() => {
    if (selectAllActive) return true;
    if (currentPageIds.length === 0) return false;
    return currentPageIds.every((id) => selectedIds.has(id));
  }, [currentPageIds, selectedIds, selectAllActive]);

  // Check if some but not all rows on current page are selected
  const someCurrentPageSelected = useMemo(() => {
    if (selectAllActive) return false; // All are selected, not "some"
    if (currentPageIds.length === 0) return false;
    const selectedCount = currentPageIds.filter((id) =>
      selectedIds.has(id)
    ).length;
    return selectedCount > 0 && selectedCount < currentPageIds.length;
  }, [currentPageIds, selectedIds, selectAllActive]);

  const handleSelectAll = useCallback(
    (checked: boolean) => {
      if (!onSelectionChange) return;
      const newSelection = new Set(selectedIds);
      if (checked) {
        currentPageIds.forEach((id) => newSelection.add(id));
      } else {
        currentPageIds.forEach((id) => newSelection.delete(id));
      }
      onSelectionChange(newSelection);
    },
    [currentPageIds, selectedIds, onSelectionChange]
  );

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

  const handleRowClick = useCallback(
    (row: Record<string, unknown>) => {
      if (detailRoute && row.id) {
        navigate(`${detailRoute}/${row.id}`);
      }
    },
    [detailRoute, navigate]
  );
  // Build a map of field name to metadata for quick lookup
  const metadataMap = useMemo(() => {
    const map: Record<string, FieldMetadata> = {};
    for (const m of metadata) {
      map[m.name] = m;
    }
    return map;
  }, [metadata]);

  // Get visible columns in order
  const visibleColumns = useMemo(() => {
    return columns.filter((c) => c.visible);
  }, [columns]);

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
          // Check if it looks like currency (ARR fields)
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

  const selectionEnabled = !!onSelectionChange;

  return (
    <div className={`rounded-md border ${isFetching ? "opacity-70" : ""}`}>
      <Table>
        <TableHeader>
          <TableRow>
            {selectionEnabled && (
              <TableHead className="w-[40px]">
                <Checkbox
                  checked={
                    someCurrentPageSelected
                      ? "indeterminate"
                      : allCurrentPageSelected
                  }
                  onCheckedChange={(checked) =>
                    handleSelectAll(checked === true)
                  }
                  aria-label="Select all rows on this page"
                />
              </TableHead>
            )}
            {visibleColumns.map((col) => {
              const fieldMeta = metadataMap[col.field];
              const sortable = fieldMeta?.sortable ?? false;
              const sortDir = getSortDirection(col.field);

              return (
                <TableHead
                  key={col.field}
                  style={{ width: col.width ? `${col.width}px` : undefined }}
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
          {data.map((row, rowIndex) => {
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
  );
}
