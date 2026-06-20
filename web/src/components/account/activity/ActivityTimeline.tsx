import { useRef, useCallback, useEffect } from "react";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";
import type { ExtendedActivity, SortBy } from "@/api/types";
import { SCROLL_TRIGGER_OFFSET, MAX_RENDERED_BEFORE_VIRTUAL } from "./constants";
import { groupActivities } from "./groupActivities";
import { TimelineDateHeader } from "./TimelineDateHeader";
import { TimelineItem } from "./TimelineItem";

interface ActivityTimelineProps {
  activities: ExtendedActivity[];
  sortBy: SortBy;
  hasMore: boolean;
  isFetchingNextPage: boolean;
  onLoadMore: () => void;
  onActivityClick: (activity: ExtendedActivity) => void;
  totalCount: number;
  loadedCount: number;
  className?: string;
  /** When true, skip time-based grouping (for search results) */
  hasActiveSearch?: boolean;
  highlightId?: string | null;
}

export function ActivityTimeline({
  activities,
  sortBy,
  hasMore,
  isFetchingNextPage,
  onLoadMore,
  onActivityClick,
  totalCount,
  loadedCount,
  className,
  hasActiveSearch = false,
  highlightId,
}: ActivityTimelineProps) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const sentinelRef = useRef<HTMLDivElement>(null);

  // Group activities by time period (skip grouping when searching)
  const groups = groupActivities(activities, sortBy, { hasActiveSearch });

  // Intersection Observer for infinite scroll
  const observerCallback = useCallback(
    (entries: IntersectionObserverEntry[]) => {
      const [entry] = entries;
      if (entry.isIntersecting && hasMore && !isFetchingNextPage) {
        onLoadMore();
      }
    },
    [hasMore, isFetchingNextPage, onLoadMore]
  );

  useEffect(() => {
    const sentinel = sentinelRef.current;
    if (!sentinel) return;

    const observer = new IntersectionObserver(observerCallback, {
      rootMargin: `${SCROLL_TRIGGER_OFFSET}px`,
      threshold: 0,
    });

    observer.observe(sentinel);
    return () => observer.disconnect();
  }, [observerCallback]);

  // Scroll to and highlight specific activity
  useEffect(() => {
    if (!highlightId) return;

    const timer = setTimeout(() => {
      const el = document.querySelector(`[data-interaction-id="${highlightId}"]`);
      if (el) {
        el.scrollIntoView({ behavior: "smooth", block: "center" });
        el.classList.add("highlight-flash");
        setTimeout(() => el.classList.remove("highlight-flash"), 2000);
      }
    }, 100);

    return () => clearTimeout(timer);
  }, [highlightId, activities]);

  const isEmpty = activities.length === 0;
  const showLoadMore = totalCount > MAX_RENDERED_BEFORE_VIRTUAL && hasMore;

  return (
    <div ref={scrollRef} className={cn("relative", className)}>

      {/* Empty state */}
      {isEmpty && (
        <div className="flex flex-col items-center justify-center py-12 text-center">
          <p className="text-muted-foreground">No activities match these filters.</p>
          <button
            onClick={() => window.history.pushState({}, "", window.location.pathname)}
            className="mt-2 text-sm text-primary hover:text-primary/80"
          >
            Clear all filters
          </button>
        </div>
      )}

      {/* Activity groups */}
      {groups.map((group) => (
        <div key={group.key}>
          <TimelineDateHeader label={group.label} />

          <div className="relative">
            {group.items.map((activity) => (
              <TimelineItem
                key={activity.id}
                activity={activity}
                onClick={onActivityClick}
              />
            ))}
          </div>
        </div>
      ))}

      {/* Loading sentinel */}
      <div ref={sentinelRef} className="h-4" />

      {/* Loading indicator */}
      {isFetchingNextPage && (
        <div className="flex items-center justify-center py-4">
          <Loader2 className="w-5 h-5 animate-spin text-muted-foreground" />
        </div>
      )}

      {/* Load more button for large sets */}
      {showLoadMore && !isFetchingNextPage && (
        <div className="flex items-center justify-center py-4">
          <button
            onClick={onLoadMore}
            className="px-4 py-2 text-sm text-primary hover:text-primary/80 border border-primary/30 rounded-md hover:bg-accent transition-colors"
          >
            Load more ({totalCount - loadedCount} remaining)
          </button>
        </div>
      )}

      {/* End indicator */}
      {!hasMore && !isEmpty && (
        <div className="py-4 text-center text-sm text-muted-foreground">
          All activities loaded
        </div>
      )}
    </div>
  );
}
