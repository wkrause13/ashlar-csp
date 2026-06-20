import { useCallback, useMemo } from "react";
import { AlertCircle } from "lucide-react";
import { cn } from "@/lib/utils";
import type { ExtendedActivity, ActivityFilters } from "@/api/types";
import { useActivityTimelineState } from "./useActivityTimelineState";
import { useInfiniteActivities } from "./useInfiniteActivities";
import { ActivityToolbar } from "./ActivityToolbar";
import { ActiveFilterChips } from "./ActiveFilterChips";
import { ActivityTimeline } from "./ActivityTimeline";

/**
 * Filter out future calendar events from the activity list.
 * Future events should appear in the "Planned / Next" widget, not the activity timeline.
 */
function filterOutFutureEvents(activities: ExtendedActivity[]): ExtendedActivity[] {
  const now = new Date();
  return activities.filter((activity) => {
    // Skip null/undefined activities
    if (!activity) {
      return false;
    }
    // Only filter calendar events
    if (activity.type !== "calendar_event") {
      return true;
    }
    // Keep calendar events that have already occurred
    const occurredAt = new Date(activity.occurredAt);
    return occurredAt <= now;
  });
}

interface ActivityWidgetProps {
  companyId: string;
  onActivityClick: (activity: ExtendedActivity) => void;
  className?: string;
  highlightId?: string | null;
}

export function ActivityWidget({ companyId, onActivityClick, className, highlightId }: ActivityWidgetProps) {
  const {
    filters,
    sortBy,
    setFilters,
    setSortBy,
    reset,
    apiParams,
  } = useActivityTimelineState();

  const {
    activitiesFlat: allActivities,
    totalCount,
    loadedCount,
    hasMore,
    isFetchingNextPage,
    fetchNextPage,
    isError,
    refetch,
  } = useInfiniteActivities({
    companyId,
    ...apiParams,
  });

  // Filter out future calendar events (they belong in "Planned / Next" widget)
  const activitiesFlat = useMemo(
    () => filterOutFutureEvents(allActivities),
    [allActivities]
  );

  const handleRemoveFilter = useCallback(
    (key: keyof ActivityFilters, value?: string) => {
      if (key === "types" && value) {
        setFilters({
          types: filters.types.filter((t) => t !== value),
        });
      } else if (key === "contactIds" && value) {
        setFilters({
          contactIds: filters.contactIds.filter((id) => id !== value),
        });
      } else if (key === "userIds" && value) {
        setFilters({
          userIds: filters.userIds.filter((id) => id !== value),
        });
      } else if (key === "datePreset") {
        setFilters({ datePreset: "all" });
      }
    },
    [filters, setFilters]
  );

  return (
    <div className={cn("flex flex-col h-full bg-card", className)}>
      {/* Header */}
      <div className="px-4 py-3 border-b">
        <h2 className="font-semibold text-foreground">Activity</h2>
        <p className="text-sm text-muted-foreground">Recent interactions and events</p>
      </div>

      {/* Toolbar */}
      <div className="px-4 py-2 border-b">
        <ActivityToolbar
          sortBy={sortBy}
          onSortChange={setSortBy}
          onFiltersChange={setFilters}
          filters={filters}
          loadedCount={loadedCount}
          totalCount={totalCount}
        />
      </div>

      {/* Active filter chips */}
      <ActiveFilterChips
        filters={filters}
        onRemove={handleRemoveFilter}
        onClearAll={reset}
      />

      {/* Error state */}
      {isError && (
        <div className="flex flex-col items-center justify-center py-8 text-center">
          <AlertCircle className="w-8 h-8 text-destructive mb-2" />
          <p className="text-muted-foreground mb-2">Failed to load activities</p>
          <button
            onClick={() => refetch()}
            className="px-3 py-1 text-sm text-primary hover:text-primary/80"
          >
            Try again
          </button>
        </div>
      )}

      {/* Timeline */}
      {!isError && (
        <ActivityTimeline
          activities={activitiesFlat}
          sortBy={sortBy}
          hasMore={hasMore}
          isFetchingNextPage={isFetchingNextPage}
          onLoadMore={fetchNextPage}
          onActivityClick={onActivityClick}
          totalCount={totalCount}
          loadedCount={loadedCount}
          className="flex-1 overflow-y-auto"
          hasActiveSearch={Boolean(filters.search)}
          highlightId={highlightId}
        />
      )}
    </div>
  );
}
