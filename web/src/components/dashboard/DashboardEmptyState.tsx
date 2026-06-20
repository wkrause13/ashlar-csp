import { FilterX } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/**
 * Props for the DashboardEmptyState component.
 * Used when filters return no matching accounts.
 */
export interface DashboardEmptyStateProps {
  /** Human-readable description of active filters (e.g., "At Risk Accounts • Last 30 days") */
  filterDescription: string;
  /** Callback when user clicks "Clear filters" button */
  onClearFilters: () => void;
  /** Optional additional CSS classes */
  className?: string;
}

/**
 * DashboardEmptyState - Displays a user-friendly empty state when filters return no results.
 *
 * This component shows:
 * - A prominent icon (FilterX) indicating no filter matches
 * - "No results found" heading
 * - The active filter criteria that produced zero results
 * - A "Clear filters" button to reset and view unfiltered data
 *
 * Accessibility:
 * - Uses role="status" and aria-live="polite" for screen reader announcements
 * - Clear, descriptive text explaining why dashboard is empty
 * - Button is keyboard accessible
 *
 * @example
 * ```tsx
 * <DashboardEmptyState
 *   filterDescription="At Risk Accounts • Last 30 days"
 *   onClearFilters={() => clearAllFilters()}
 * />
 * ```
 */
export function DashboardEmptyState({
  filterDescription,
  onClearFilters,
  className,
}: DashboardEmptyStateProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center py-16 px-4 text-center",
        className
      )}
      role="status"
      aria-live="polite"
    >
      {/* Icon */}
      <div className="h-16 w-16 rounded-full bg-muted flex items-center justify-center mb-6">
        <FilterX className="h-8 w-8 text-muted-foreground" aria-hidden="true" />
      </div>

      {/* Heading */}
      <h2 className="text-xl font-semibold text-foreground mb-2">
        No results found
      </h2>

      {/* Description with filter criteria */}
      <p className="text-sm text-muted-foreground max-w-md mb-6">
        Your current filters returned no accounts:
      </p>
      <p className="text-sm font-medium text-foreground mb-8">
        {filterDescription}
      </p>

      {/* Clear filters button */}
      <Button
        variant="default"
        onClick={onClearFilters}
        className="gap-2"
      >
        <FilterX className="h-4 w-4" aria-hidden="true" />
        Clear filters
      </Button>
    </div>
  );
}
